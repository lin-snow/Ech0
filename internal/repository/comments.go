package repository

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"time"

	"github.com/google/uuid"

	"github.com/lin-snow/ech0/internal/db/sqlcgen"
	"github.com/lin-snow/ech0/internal/entity"
	"github.com/lin-snow/ech0/internal/features/comment"
	"github.com/lin-snow/ech0/internal/pagination"
)

// Comments owns the comment rows. Threads are read whole and assembled by the
// service: an Echo is a personal timeline, so a thread is small enough that
// one ordered scan beats recursive SQL.
type Comments struct{ kernel }

func (r *Comments) Create(ctx context.Context, c entity.Comment) error {
	return wrap(r.q.CreateComment(ctx, sqlcgen.CreateCommentParams{
		ID:            c.ID.String(),
		EchoID:        c.EchoID.String(),
		ParentID:      commentID(c.ParentID),
		AuthorID:      commentUserID(c.AuthorID),
		AuthorName:    c.AuthorName,
		AuthorEmail:   c.AuthorEmail,
		AuthorWebsite: c.AuthorWebsite,
		Content:       c.Content,
		Status:        string(c.Status),
		Source:        string(c.Source),
		Pinned:        int64(boolValue(c.Pinned)),
		IpHash:        c.IPHash,
		UserAgent:     c.UserAgent,
		CreatedAt:     c.CreatedAt.UnixMilli(),
		UpdatedAt:     c.UpdatedAt.UnixMilli(),
		Version:       int64(c.Version),
	}))
}

func (r *Comments) Get(ctx context.Context, id entity.CommentID) (entity.Comment, error) {
	row, err := r.q.GetComment(ctx, id.String())
	if err != nil {
		return entity.Comment{}, wrap(err)
	}
	return commentFromRow(row)
}

// GetByIDs returns only comments the viewer may read, in the caller's order.
// Missing and unreadable rows are omitted.
func (r *Comments) GetByIDs(ctx context.Context, ids []entity.CommentID, viewer *entity.UserID) ([]entity.Comment, error) {
	if len(ids) == 0 {
		return nil, nil
	}
	raw := make([]string, 0, len(ids))
	for _, id := range ids {
		raw = append(raw, id.String())
	}
	rows, err := r.q.GetComments(ctx, sqlcgen.GetCommentsParams{
		Viewer: nilableID(viewer),
		Ids:    raw,
	})
	if err != nil {
		return nil, wrap(err)
	}
	comments, err := commentsFromRows(rows)
	if err != nil {
		return nil, err
	}
	byID := make(map[entity.CommentID]entity.Comment, len(comments))
	for _, comment := range comments {
		byID[comment.ID] = comment
	}
	out := make([]entity.Comment, 0, len(ids))
	for _, id := range ids {
		if comment, ok := byID[id]; ok {
			out = append(out, comment)
		}
	}
	return out, nil
}

// Thread returns every comment under one Echo in creation order, tombstones
// included so the service can keep approved children attached.
func (r *Comments) Thread(ctx context.Context, echoID entity.EchoID) ([]entity.Comment, error) {
	rows, err := r.q.GetCommentThread(ctx, echoID.String())
	if err != nil {
		return nil, wrap(err)
	}
	return commentsFromRows(rows)
}

// ListCounts answers the timeline's one comment question: how many replies each
// Echo has. The comment feature owns the rows; this is a read-only aggregate.
func (r *Comments) ListCounts(ctx context.Context, echoIDs []entity.EchoID) (map[entity.EchoID]int, error) {
	if len(echoIDs) == 0 {
		return nil, nil
	}
	ids := make([]string, 0, len(echoIDs))
	for _, id := range echoIDs {
		ids = append(ids, id.String())
	}
	rows, err := r.q.ListCommentCounts(ctx, ids)
	if err != nil {
		return nil, wrap(err)
	}
	out := make(map[entity.EchoID]int, len(rows))
	for _, row := range rows {
		echoID, ok := entity.ParseEchoID(row.EchoID)
		if !ok {
			return nil, fmt.Errorf("repository: bad echo id %q", row.EchoID)
		}
		out[echoID] = int(row.Count)
	}
	return out, nil
}

// ListPage returns one keyset page. The join applies Echo read authority so a
// comment under a private Echo is never listed for an outsider.
func (r *Comments) ListPage(ctx context.Context, in comment.CommentFilter) (pagination.Page[entity.Comment], error) {
	if in.Limit <= 0 {
		return pagination.Page[entity.Comment]{}, nil
	}
	args := sqlcgen.ListCommentsPageAscParams{
		Viewer: nilableID(in.ViewerID),
		Limit:  int64(in.Limit) + 1,
	}
	if in.EchoID != nil {
		v := in.EchoID.String()
		args.EchoID = &v
	}
	if in.Status != nil {
		v := string(*in.Status)
		args.Status = &v
	}
	if in.Pinned != nil {
		v := int64(boolValue(*in.Pinned))
		args.Pinned = &v
	}
	if in.Search != "" {
		v := in.Search
		args.Search = &v
	}
	if in.After != nil {
		v := in.After.Sort
		args.AfterCreatedAt = &v
		id := in.After.ID
		args.AfterID = &id
	}

	var (
		rows []sqlcgen.Comment
		err  error
	)
	if in.Desc {
		desc := sqlcgen.ListCommentsPageDescParams(args)
		rows, err = r.q.ListCommentsPageDesc(ctx, desc)
	} else {
		rows, err = r.q.ListCommentsPageAsc(ctx, args)
	}
	if err != nil {
		return pagination.Page[entity.Comment]{}, wrap(err)
	}
	comments, err := commentsFromRows(rows)
	if err != nil {
		return pagination.Page[entity.Comment]{}, err
	}
	return pagination.NewPage(comments, in.Limit, func(c entity.Comment) pagination.Key {
		return pagination.Key{Sort: c.CreatedAt.UnixMilli(), ID: c.ID.String()}
	}), nil
}

// CountRecent returns the three rate-limit counters in one scan. Deleted rows
// still count: deleting a comment must not reset the throttle.
func (r *Comments) CountRecent(ctx context.Context, rate comment.CommentRate) (comment.CommentRateCount, error) {
	row, err := r.q.CountRecentComments(ctx, sqlcgen.CountRecentCommentsParams{
		IpValue:     rate.IPHash,
		Since:       rate.Since.UnixMilli(),
		EmailValue:  rate.Email,
		AuthorValue: commentUserID(rate.AuthorID),
	})
	if err != nil {
		return comment.CommentRateCount{}, wrap(err)
	}
	return comment.CommentRateCount{IP: int(row.Count), Email: int(row.Count_2), Author: int(row.Count_3)}, nil
}

// ExistsDuplicate reports a same-Echo comment by the same actor within the
// window.
func (r *Comments) ExistsDuplicate(ctx context.Context, in comment.CommentDuplicate) (bool, error) {
	found, err := r.q.ExistsDuplicateComment(ctx, sqlcgen.ExistsDuplicateCommentParams{
		EchoValue:   in.EchoID.String(),
		Content:     in.Content,
		Since:       in.Since.UnixMilli(),
		IpValue:     in.IPHash,
		EmailValue:  in.Email,
		AuthorValue: commentUserIDString(in.AuthorID),
	})
	if err != nil {
		return false, wrap(err)
	}
	return found, nil
}

// SetStatus updates moderation state with optional optimistic concurrency.
func (r *Comments) SetStatus(ctx context.Context, id entity.CommentID, status entity.CommentStatus, expected *uint64, now time.Time) (entity.Comment, error) {
	n, err := r.q.UpdateCommentStatus(ctx, sqlcgen.UpdateCommentStatusParams{
		Status:          string(status),
		Now:             now.UnixMilli(),
		ID:              id.String(),
		ExpectedVersion: expectedVersion(expected),
	})
	if err != nil {
		return entity.Comment{}, wrap(err)
	}
	if n == 0 {
		return entity.Comment{}, r.miss(ctx, id)
	}
	return r.Get(ctx, id)
}

// SetHot pins or unpins an approved comment.
func (r *Comments) SetPinned(ctx context.Context, id entity.CommentID, pinned bool, expected *uint64, now time.Time) (entity.Comment, error) {
	n, err := r.q.UpdateCommentPinned(ctx, sqlcgen.UpdateCommentPinnedParams{
		Pinned:          int64(boolValue(pinned)),
		Now:             now.UnixMilli(),
		ID:              id.String(),
		ExpectedVersion: expectedVersion(expected),
	})
	if err != nil {
		return entity.Comment{}, wrap(err)
	}
	if n == 0 {
		return entity.Comment{}, r.miss(ctx, id)
	}
	return r.Get(ctx, id)
}

// SoftDelete keeps the row so replies keep their parent edge. Repeating the
// delete is a not-found, matching Echo delete semantics.
func (r *Comments) SoftDelete(ctx context.Context, id entity.CommentID, now time.Time) error {
	n, err := r.q.SoftDeleteComment(ctx, sqlcgen.SoftDeleteCommentParams{
		Now:             milliPtr(now),
		ID:              id.String(),
		ExpectedVersion: nil,
	})
	if err != nil {
		return wrap(err)
	}
	if n == 0 {
		return r.miss(ctx, id)
	}
	return nil
}

// BatchStatus applies one status to many rows atomically.
func (r *Comments) BatchStatus(ctx context.Context, ids []entity.CommentID, status entity.CommentStatus, now time.Time) error {
	return r.batch(ctx, len(ids), func(q *sqlcgen.Queries, id entity.CommentID) error {
		_, err := q.UpdateCommentStatus(ctx, sqlcgen.UpdateCommentStatusParams{
			Status: string(status),
			Now:    now.UnixMilli(),
			ID:     id.String(),
		})
		return wrap(err)
	}, ids)
}

// BatchDelete soft-deletes many rows atomically.
func (r *Comments) BatchDelete(ctx context.Context, ids []entity.CommentID, now time.Time) error {
	return r.batch(ctx, len(ids), func(q *sqlcgen.Queries, id entity.CommentID) error {
		_, err := q.SoftDeleteComment(ctx, sqlcgen.SoftDeleteCommentParams{
			Now: milliPtr(now),
			ID:  id.String(),
		})
		return wrap(err)
	}, ids)
}

// miss distinguishes a vanished row from a version mismatch after a zero-row
// conditional update.
func (r *Comments) miss(ctx context.Context, id entity.CommentID) error {
	_, err := r.q.GetCommentVersion(ctx, id.String())
	switch {
	case errors.Is(err, sql.ErrNoRows):
		return entity.ErrNotFound
	case err != nil:
		return wrap(err)
	default:
		return entity.ErrConflict
	}
}

func (r *Comments) batch(ctx context.Context, n int, fn func(*sqlcgen.Queries, entity.CommentID) error, ids []entity.CommentID) error {
	if n == 0 {
		return nil
	}
	return r.withTx(ctx, func(q *sqlcgen.Queries) error {
		for _, id := range ids {
			if err := fn(q, id); err != nil {
				return err
			}
		}
		return nil
	})
}

func expectedVersion(v *uint64) *int64 {
	if v == nil {
		return nil
	}
	n := int64(*v)
	return &n
}

func commentsFromRows(rows []sqlcgen.Comment) ([]entity.Comment, error) {
	out := make([]entity.Comment, 0, len(rows))
	for _, row := range rows {
		c, err := commentFromRow(row)
		if err != nil {
			return nil, err
		}
		out = append(out, c)
	}
	return out, nil
}

func commentFromRow(row sqlcgen.Comment) (entity.Comment, error) {
	c := entity.Comment{
		ID:            parseCommentID(row.ID),
		EchoID:        parseEchoID(row.EchoID),
		ParentID:      commentIDPtr(row.ParentID),
		AuthorID:      commentUserIDPtr(row.AuthorID),
		AuthorName:    row.AuthorName,
		AuthorEmail:   row.AuthorEmail,
		AuthorWebsite: row.AuthorWebsite,
		Content:       row.Content,
		Status:        entity.CommentStatus(row.Status),
		Source:        entity.CommentSource(row.Source),
		Pinned:        row.Pinned != 0,
		IPHash:        row.IpHash,
		UserAgent:     row.UserAgent,
		CreatedAt:     time.UnixMilli(row.CreatedAt),
		UpdatedAt:     time.UnixMilli(row.UpdatedAt),
		Version:       uint64(row.Version),
	}
	if row.DeletedAt != nil {
		t := time.UnixMilli(*row.DeletedAt)
		c.DeletedAt = &t
	}
	return c, nil
}

func commentID(id *entity.CommentID) *string {
	if id == nil {
		return nil
	}
	v := id.String()
	return &v
}

func commentIDPtr(raw *string) *entity.CommentID {
	if raw == nil {
		return nil
	}
	id := parseCommentID(*raw)
	return &id
}

func commentUserID(id *entity.UserID) *string {
	if id == nil {
		return nil
	}
	v := id.String()
	return &v
}

func commentUserIDString(id *entity.UserID) string {
	if id == nil {
		return ""
	}
	return id.String()
}

func commentUserIDPtr(raw *string) *entity.UserID {
	if raw == nil {
		return nil
	}
	id := parseUserID(*raw)
	return &id
}

func parseCommentID(raw string) entity.CommentID {
	v, _ := uuid.Parse(raw)
	return entity.CommentID(v)
}

func parseEchoID(raw string) entity.EchoID {
	v, _ := uuid.Parse(raw)
	return entity.EchoID(v)
}

func parseUserID(raw string) entity.UserID {
	v, _ := uuid.Parse(raw)
	return entity.UserID(v)
}
