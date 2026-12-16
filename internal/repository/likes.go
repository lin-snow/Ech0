package repository

import (
	"context"
	"fmt"
	"time"

	"github.com/lin-snow/ech0/internal/db/sqlcgen"
	"github.com/lin-snow/ech0/internal/entity"
	"github.com/lin-snow/ech0/internal/features/echo"
	"github.com/lin-snow/ech0/internal/pagination"
)

// Likes are idempotent facts: one row per (echo, actor). An actor is a member
// or a browser Visitor, never both; the exclusive arc in the table enforces it
// and the partial unique indexes make a repeat like a no-op.
type Likes struct{ kernel }

// Create reports whether a new row landed. A repeat like is ignored.
func (r *Likes) Create(ctx context.Context, like entity.Like) (bool, error) {
	userID, visitorKey := interactionKey(like.UserID, like.VisitorKey)
	affected, err := r.q.CreateLike(ctx, sqlcgen.CreateLikeParams{
		EchoID:     like.EchoID.String(),
		UserID:     userID,
		VisitorKey: visitorKey,
		CreatedAt:  like.CreatedAt.UnixMilli(),
	})
	if err != nil {
		return false, wrap(err)
	}
	return affected > 0, nil
}

// Delete is idempotent: removing a like that is not there is a no-op.
func (r *Likes) Delete(ctx context.Context, echoID entity.EchoID, viewer echo.Viewer) error {
	userID, visitorKey := interactionKey(viewer.UserID, viewer.VisitorKey)
	_, err := r.q.DeleteLike(ctx, sqlcgen.DeleteLikeParams{
		EchoID:     echoID.String(),
		UserID:     userID,
		VisitorKey: visitorKey,
	})
	return wrap(err)
}

// ListCounts returns nonzero tallies for each echo. Missing echoes are absent
// from the map. Visitor rows count toward the total, and "liked" is relative
// to the viewer's own identity.
func (r *Likes) ListCounts(ctx context.Context, echoIDs []entity.EchoID, viewer echo.Viewer) (map[entity.EchoID]echo.LikeCount, error) {
	if len(echoIDs) == 0 {
		return nil, nil
	}
	ids := make([]string, 0, len(echoIDs))
	for _, id := range echoIDs {
		ids = append(ids, id.String())
	}
	userID, visitorKey := interactionKey(viewer.UserID, viewer.VisitorKey)
	rows, err := r.q.ListLikeCounts(ctx, sqlcgen.ListLikeCountsParams{
		ViewerUserID:     userID,
		ViewerVisitorKey: visitorKey,
		EchoIds:          ids,
	})
	if err != nil {
		return nil, wrap(err)
	}

	out := make(map[entity.EchoID]echo.LikeCount, len(echoIDs))
	for _, row := range rows {
		echoID, ok := entity.ParseEchoID(row.EchoID)
		if !ok {
			return nil, fmt.Errorf("repository: bad echo id %q", row.EchoID)
		}
		liked, _ := row.Liked.(int64)
		out[echoID] = echo.LikeCount{Count: int(row.Count), Liked: liked == 1}
	}
	return out, nil
}

// ListActors returns one page of member likes, newest first, plus the total
// number of Visitor likes for the Echo. Visitors never appear as rows.
func (r *Likes) ListActors(ctx context.Context, echoID entity.EchoID, after *pagination.Key, limit int) (pagination.Page[echo.LikeActor], int, error) {
	visitors, err := r.q.CountVisitorLikes(ctx, echoID.String())
	if err != nil {
		return pagination.Page[echo.LikeActor]{}, 0, wrap(err)
	}
	if limit <= 0 {
		return pagination.Page[echo.LikeActor]{}, int(visitors), nil
	}
	params := sqlcgen.ListLikeActorsParams{
		EchoID: echoID.String(),
		Limit:  int64(limit) + 1,
	}
	if after != nil {
		params.AfterCreatedAt = &after.Sort
		params.AfterID = &after.ID
	}
	rows, err := r.q.ListLikeActors(ctx, params)
	if err != nil {
		return pagination.Page[echo.LikeActor]{}, 0, wrap(err)
	}
	actors := make([]echo.LikeActor, 0, len(rows))
	for _, row := range rows {
		userID, ok := entity.ParseUserID(row.UserID)
		if !ok {
			return pagination.Page[echo.LikeActor]{}, 0, fmt.Errorf("repository: bad user id %q", row.UserID)
		}
		actors = append(actors, echo.LikeActor{UserID: userID, LikedAt: time.UnixMilli(row.CreatedAt).UTC()})
	}
	return pagination.NewPage(actors, limit, func(a echo.LikeActor) pagination.Key {
		return pagination.Key{Sort: a.LikedAt.UnixMilli(), ID: a.UserID.String()}
	}), int(visitors), nil
}

// interactionKey splits an actor into the exclusive nullable columns.
func interactionKey(userID *entity.UserID, visitorKey string) (*string, *string) {
	var user *string
	if userID != nil {
		value := userID.String()
		user = &value
	}
	var visitor *string
	if visitorKey != "" {
		value := visitorKey
		visitor = &value
	}
	return user, visitor
}
