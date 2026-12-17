package repository

import (
	"context"
	"fmt"

	"github.com/lin-snow/ech0/internal/db/sqlcgen"
	"github.com/lin-snow/ech0/internal/entity"
	"github.com/lin-snow/ech0/internal/features/echo"
)

// Reactions are idempotent facts: one row per (echo, type, actor). Counts are
// read with the caller's identity so "reacted" never leaks into another view.
type Reactions struct{ kernel }

func (r *Reactions) Create(ctx context.Context, reaction entity.Reaction) error {
	userID, visitorKey := interactionKey(reaction.UserID, reaction.VisitorKey)
	return wrap(r.q.CreateReaction(ctx, sqlcgen.CreateReactionParams{
		EchoID:     reaction.EchoID.String(),
		Type:       string(reaction.Type),
		UserID:     userID,
		VisitorKey: visitorKey,
		CreatedAt:  reaction.CreatedAt.UnixMilli(),
	}))
}

// ListCounts returns nonzero tallies for each echo. Missing echoes are absent
// from the map.
func (r *Reactions) ListCounts(ctx context.Context, echoIDs []entity.EchoID, viewer echo.Viewer) (map[entity.EchoID][]echo.ReactionCount, error) {
	if len(echoIDs) == 0 {
		return nil, nil
	}
	ids := make([]string, 0, len(echoIDs))
	for _, id := range echoIDs {
		ids = append(ids, id.String())
	}
	userID, visitorKey := interactionKey(viewer.UserID, viewer.VisitorKey)
	rows, err := r.q.ListReactionCounts(ctx, sqlcgen.ListReactionCountsParams{
		ViewerUserID:     userID,
		ViewerVisitorKey: visitorKey,
		EchoIds:          ids,
	})
	if err != nil {
		return nil, wrap(err)
	}

	out := make(map[entity.EchoID][]echo.ReactionCount, len(echoIDs))
	for _, row := range rows {
		echoID, ok := entity.ParseEchoID(row.EchoID)
		if !ok {
			return nil, fmt.Errorf("repository: bad echo id %q", row.EchoID)
		}
		reacted, _ := row.Reacted.(int64)
		out[echoID] = append(out[echoID], echo.ReactionCount{
			Type:    entity.ReactionType(row.Type),
			Count:   int(row.Count),
			Reacted: reacted == 1,
		})
	}
	return out, nil
}

// Delete is idempotent: removing a reaction that is not there is a no-op.
func (r *Reactions) Delete(ctx context.Context, echoID entity.EchoID, viewer echo.Viewer, typ entity.ReactionType) error {
	userID, visitorKey := interactionKey(viewer.UserID, viewer.VisitorKey)
	return wrap(r.q.DeleteReaction(ctx, sqlcgen.DeleteReactionParams{
		EchoID:     echoID.String(),
		Type:       string(typ),
		UserID:     userID,
		VisitorKey: visitorKey,
	}))
}
