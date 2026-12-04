package repository

import (
	"context"
	"database/sql"
	"errors"
	"strings"
	"time"

	"github.com/google/uuid"

	"github.com/lin-snow/ech0/internal/entity"
	"github.com/lin-snow/ech0/internal/pagination"
)

// Comments owns the comment rows. Threads are read whole and assembled by the
// service: an Echo is a personal timeline, so a thread is small enough that
// one ordered scan beats recursive SQL.
type Comments struct {
	db *sql.DB
}

func NewComments(db *sql.DB) *Comments { return &Comments{db: db} }

// CommentFilter drives both the public feed and the moderation list. The
// public caller always sets Status to approved; moderation leaves it optional.
type CommentFilter struct {
	ViewerID      *entity.UserID
	Authenticated bool
	EchoID        *entity.EchoID
	Status        *entity.CommentStatus
	Search        string
	Hot           *bool
	After         *pagination.Key
	Limit         int
	Desc          bool
}

// CommentRate is one rate-limit window for the three actor dimensions.
type CommentRate struct {
	IPHash   string
	Email    string
	AuthorID *entity.UserID
	Since    time.Time
}

type CommentRateCount struct {
	IP     int
	Email  int
	Author int
}

// CommentDuplicate is the 90-second suppression lookup.
type CommentDuplicate struct {
	EchoID   entity.EchoID
	Content  string
	IPHash   string
	Email    string
	AuthorID *entity.UserID
	Since    time.Time
}

func (r *Comments) Create(ctx context.Context, c entity.Comment) error {
	_, err := r.db.ExecContext(ctx, `
		INSERT INTO comments (
			id, echo_id, parent_id, author_id, author_name, author_email,
			author_website, content, status, source, hot, ip_hash, user_agent,
			created_at, updated_at, version
		) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		c.ID.String(), c.EchoID.String(), commentID(c.ParentID), commentUserID(c.AuthorID),
		c.AuthorName, c.AuthorEmail, c.AuthorWebsite, c.Content, string(c.Status),
		string(c.Source), boolValue(c.Hot), c.IPHash, c.UserAgent,
		c.CreatedAt.UnixNano(), c.UpdatedAt.UnixNano(), int64(c.Version),
	)
	return wrap(err)
}

func (r *Comments) Get(ctx context.Context, id entity.CommentID) (entity.Comment, error) {
	return scanComment(r.db.QueryRowContext(ctx,
		commentSelect+` WHERE id = ?`, id.String()))
}

// GetMany returns only comments the viewer may read, so batch moderation can
// never touch a comment under an Echo the actor cannot read. Deleted rows are
// omitted.
func (r *Comments) GetMany(ctx context.Context, ids []entity.CommentID, viewer *entity.UserID, authenticated bool) ([]entity.Comment, error) {
	if len(ids) == 0 {
		return nil, nil
	}
	args := []any{boolValue(authenticated), viewerValue(viewer)}
	placeholders := make([]string, 0, len(ids))
	for _, id := range ids {
		placeholders = append(placeholders, "?")
		args = append(args, id.String())
	}
	rows, err := r.db.QueryContext(ctx, commentSelect+`
		JOIN echoes e ON e.id = c.echo_id
		WHERE c.id IN (`+strings.Join(placeholders, ",")+`)
			AND c.deleted_at IS NULL AND `+tagEchoAccess, args...)
	if err != nil {
		return nil, wrap(err)
	}
	defer func() { _ = rows.Close() }()

	comments := make([]entity.Comment, 0, len(ids))
	for rows.Next() {
		c, err := scanComment(rows)
		if err != nil {
			return nil, err
		}
		comments = append(comments, c)
	}
	if err := rows.Err(); err != nil {
		return nil, wrap(err)
	}
	return comments, nil
}

// Thread returns every comment under one Echo in creation order, tombstones
// included so the service can keep approved children attached.
func (r *Comments) Thread(ctx context.Context, echoID entity.EchoID) ([]entity.Comment, error) {
	rows, err := r.db.QueryContext(ctx,
		commentSelect+` WHERE echo_id = ? ORDER BY created_at ASC, id ASC`, echoID.String())
	if err != nil {
		return nil, wrap(err)
	}
	defer func() { _ = rows.Close() }()

	comments := make([]entity.Comment, 0, 16)
	for rows.Next() {
		c, err := scanComment(rows)
		if err != nil {
			return nil, err
		}
		comments = append(comments, c)
	}
	if err := rows.Err(); err != nil {
		return nil, wrap(err)
	}
	return comments, nil
}

// Page returns one keyset page. The join applies Echo read authority so a
// comment under a private Echo is never listed for an outsider.
func (r *Comments) Page(ctx context.Context, in CommentFilter) ([]entity.Comment, error) {
	if in.Limit <= 0 {
		return nil, nil
	}
	where := []string{tagEchoAccess, `c.deleted_at IS NULL`}
	args := []any{boolValue(in.Authenticated), viewerValue(in.ViewerID)}

	if in.EchoID != nil {
		where = append(where, `c.echo_id = ?`)
		args = append(args, in.EchoID.String())
	}
	if in.Status != nil {
		where = append(where, `c.status = ?`)
		args = append(args, string(*in.Status))
	}
	if in.Hot != nil {
		where = append(where, `c.hot = ?`)
		args = append(args, boolValue(*in.Hot))
	}
	if in.Search != "" {
		where = append(where, `(c.content LIKE ? ESCAPE '\'
			OR c.author_name LIKE ? ESCAPE '\'
			OR c.author_email LIKE ? ESCAPE '\')`)
		like := "%" + escapeLike(in.Search) + "%"
		args = append(args, like, like, like)
	}
	if in.After != nil {
		if in.Desc {
			where = append(where, `(c.created_at < ? OR (c.created_at = ? AND c.id < ?))`)
		} else {
			where = append(where, `(c.created_at > ? OR (c.created_at = ? AND c.id > ?))`)
		}
		args = append(args, in.After.Sort, in.After.Sort, in.After.ID)
	}

	order := "ASC"
	if in.Desc {
		order = "DESC"
	}
	query := `SELECT ` + commentColumns + ` FROM comments c
		JOIN echoes e ON e.id = c.echo_id
		WHERE ` + strings.Join(where, ` AND `) +
		` ORDER BY c.created_at ` + order + `, c.id ` + order + ` LIMIT ?`
	args = append(args, in.Limit)

	rows, err := r.db.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, wrap(err)
	}
	defer func() { _ = rows.Close() }()

	comments := make([]entity.Comment, 0, in.Limit)
	for rows.Next() {
		c, err := scanComment(rows)
		if err != nil {
			return nil, err
		}
		comments = append(comments, c)
	}
	if err := rows.Err(); err != nil {
		return nil, wrap(err)
	}
	return comments, nil
}

// SetStatus updates moderation state with optional optimistic concurrency.
func (r *Comments) SetStatus(ctx context.Context, id entity.CommentID, status entity.CommentStatus, expected *uint64, now time.Time) (entity.Comment, error) {
	if err := r.mutate(ctx, `
		UPDATE comments SET status = ?, version = version + 1, updated_at = ?
		WHERE id = ? AND deleted_at IS NULL`, []any{string(status), now.UnixNano(), id.String()}, expected, id); err != nil {
		return entity.Comment{}, err
	}
	return r.Get(ctx, id)
}

// SetHot pins or unpins an approved comment.
func (r *Comments) SetHot(ctx context.Context, id entity.CommentID, hot bool, expected *uint64, now time.Time) (entity.Comment, error) {
	if err := r.mutate(ctx, `
		UPDATE comments SET hot = ?, version = version + 1, updated_at = ?
		WHERE id = ? AND deleted_at IS NULL`, []any{boolValue(hot), now.UnixNano(), id.String()}, expected, id); err != nil {
		return entity.Comment{}, err
	}
	return r.Get(ctx, id)
}

// SoftDelete keeps the row so replies keep their parent edge. Repeating the
// delete is a not-found, matching Echo delete semantics.
func (r *Comments) SoftDelete(ctx context.Context, id entity.CommentID, now time.Time) error {
	return r.mutate(ctx, `
		UPDATE comments SET deleted_at = ?, version = version + 1, updated_at = ?
		WHERE id = ? AND deleted_at IS NULL`, []any{now.UnixNano(), now.UnixNano(), id.String()}, nil, id)
}

// BatchStatus applies one status to many rows, atomically.
func (r *Comments) BatchStatus(ctx context.Context, ids []entity.CommentID, status entity.CommentStatus, now time.Time) error {
	return r.batch(ctx, len(ids), func(tx *sql.Tx, id entity.CommentID) error {
		_, err := tx.ExecContext(ctx, `
			UPDATE comments SET status = ?, version = version + 1, updated_at = ?
			WHERE id = ? AND deleted_at IS NULL`, string(status), now.UnixNano(), id.String())
		return wrap(err)
	}, ids)
}

// BatchDelete soft-deletes many rows, atomically.
func (r *Comments) BatchDelete(ctx context.Context, ids []entity.CommentID, now time.Time) error {
	return r.batch(ctx, len(ids), func(tx *sql.Tx, id entity.CommentID) error {
		_, err := tx.ExecContext(ctx, `
			UPDATE comments SET deleted_at = ?, version = version + 1, updated_at = ?
			WHERE id = ? AND deleted_at IS NULL`, now.UnixNano(), now.UnixNano(), id.String())
		return wrap(err)
	}, ids)
}

// CountRecent returns the three rate-limit counters in one scan. Deleted rows
// still count: deleting a comment must not reset the throttle.
func (r *Comments) CountRecent(ctx context.Context, rate CommentRate) (CommentRateCount, error) {
	var count CommentRateCount
	// Three partial-index probes: a single SUM over every recent comment would
	// scan the whole window for each request.
	err := r.db.QueryRowContext(ctx, `
		SELECT
			(SELECT COUNT(*) FROM comments
			 WHERE ip_hash = ? AND ip_hash <> '' AND created_at >= ?),
			(SELECT COUNT(*) FROM comments
			 WHERE author_email = ? AND author_email <> '' AND created_at >= ?),
			(SELECT COUNT(*) FROM comments
			 WHERE author_id = ? AND created_at >= ?)`,
		rate.IPHash, rate.Since.UnixNano(),
		rate.Email, rate.Since.UnixNano(),
		commentUserID(rate.AuthorID), rate.Since.UnixNano(),
	).Scan(&count.IP, &count.Email, &count.Author)
	return count, wrap(err)
}

// Duplicate reports a same-Echo comment by the same actor within the window.
func (r *Comments) Duplicate(ctx context.Context, in CommentDuplicate) (bool, error) {
	var one int
	err := r.db.QueryRowContext(ctx, `
		SELECT 1 FROM comments
		WHERE echo_id = ? AND content = ? AND created_at >= ?
			AND ((? <> '' AND ip_hash = ?)
				OR (? <> '' AND author_email = ?)
				OR (? <> '' AND author_id = ?))
		LIMIT 1`,
		in.EchoID.String(), in.Content, in.Since.UnixNano(),
		in.IPHash, in.IPHash, in.Email, in.Email,
		commentUserIDString(in.AuthorID), commentUserIDString(in.AuthorID),
	).Scan(&one)
	switch {
	case errors.Is(err, sql.ErrNoRows):
		return false, nil
	case err != nil:
		return false, wrap(err)
	default:
		return one == 1, nil
	}
}

func (r *Comments) mutate(ctx context.Context, query string, args []any, expected *uint64, id entity.CommentID) error {
	if expected != nil {
		query += ` AND version = ?`
		args = append(args, int64(*expected))
	}
	res, err := r.db.ExecContext(ctx, query, args...)
	if err != nil {
		return wrap(err)
	}
	n, err := res.RowsAffected()
	if err != nil {
		return wrap(err)
	}
	if n == 1 {
		return nil
	}
	var version uint64
	err = r.db.QueryRowContext(ctx,
		`SELECT version FROM comments WHERE id = ? AND deleted_at IS NULL`, id.String()).Scan(&version)
	switch {
	case errors.Is(err, sql.ErrNoRows):
		return ErrNotFound
	case err != nil:
		return wrap(err)
	default:
		return ErrConflict
	}
}

func (r *Comments) batch(ctx context.Context, n int, fn func(*sql.Tx, entity.CommentID) error, ids []entity.CommentID) error {
	if n == 0 {
		return nil
	}
	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return wrap(err)
	}
	defer func() { _ = tx.Rollback() }()
	for _, id := range ids {
		if err := fn(tx, id); err != nil {
			return err
		}
	}
	return wrap(tx.Commit())
}

const (
	commentColumns = `c.id, c.echo_id, c.parent_id, c.author_id, c.author_name,
		c.author_email, c.author_website, c.content, c.status, c.source, c.hot,
		c.ip_hash, c.user_agent, c.created_at, c.updated_at, c.version, c.deleted_at`

	commentSelect = `SELECT ` + commentColumns + ` FROM comments c`
)

type commentScanner interface {
	Scan(dest ...any) error
}

func scanComment(row commentScanner) (entity.Comment, error) {
	var (
		c                  entity.Comment
		id, echoID         string
		parentID, authorID sql.NullString
		status, source     string
		hot                int
		created, updated   int64
		version            int64
		deletedAt          sql.NullInt64
	)
	if err := row.Scan(
		&id, &echoID, &parentID, &authorID, &c.AuthorName, &c.AuthorEmail,
		&c.AuthorWebsite, &c.Content, &status, &source, &hot, &c.IPHash,
		&c.UserAgent, &created, &updated, &version, &deletedAt,
	); err != nil {
		return entity.Comment{}, wrap(err)
	}
	c.ID = parseCommentID(id)
	c.EchoID = parseEchoID(echoID)
	c.ParentID = commentIDPtr(parentID)
	c.AuthorID = commentUserIDPtr(authorID)
	c.Status = entity.CommentStatus(status)
	c.Source = entity.CommentSource(source)
	c.Hot = hot != 0
	c.CreatedAt = time.Unix(0, created)
	c.UpdatedAt = time.Unix(0, updated)
	c.Version = uint64(version)
	if deletedAt.Valid {
		t := time.Unix(0, deletedAt.Int64)
		c.DeletedAt = &t
	}
	return c, nil
}

func commentID(id *entity.CommentID) any {
	if id == nil {
		return nil
	}
	return id.String()
}

func commentIDPtr(v sql.NullString) *entity.CommentID {
	if !v.Valid {
		return nil
	}
	id := parseCommentID(v.String)
	return &id
}

func commentUserID(id *entity.UserID) any {
	if id == nil {
		return nil
	}
	return id.String()
}

func commentUserIDString(id *entity.UserID) string {
	if id == nil {
		return ""
	}
	return id.String()
}

func commentUserIDPtr(v sql.NullString) *entity.UserID {
	if !v.Valid {
		return nil
	}
	id := parseUserID(v.String)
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
