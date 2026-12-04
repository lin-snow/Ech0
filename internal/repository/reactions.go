package repository

import (
	"context"
	"database/sql"
	"fmt"

	"github.com/lin-snow/ech0/internal/entity"
)

// Reactions are idempotent facts: one row per (user, echo, type). Counts are
// read with the caller's identity so "reacted" never leaks into another view.
type Reactions struct {
	db *sql.DB
}

func NewReactions(db *sql.DB) *Reactions { return &Reactions{db: db} }

// ReactionCount is one type's visible tally and the caller's own state.
type ReactionCount struct {
	Type    entity.ReactionType
	Count   int
	Reacted bool
}

// Add is idempotent: reacting twice leaves one row.
func (r *Reactions) Add(ctx context.Context, reaction entity.Reaction) error {
	_, err := r.db.ExecContext(ctx, `
		INSERT OR IGNORE INTO reactions (id, user_id, echo_id, type, created_at)
		VALUES (?, ?, ?, ?, ?)`,
		reaction.ID.String(), reaction.UserID.String(), reaction.EchoID.String(),
		string(reaction.Type), reaction.CreatedAt.UnixNano(),
	)
	return wrap(err)
}

// Remove is idempotent: removing a reaction that is not there is a no-op.
func (r *Reactions) Remove(ctx context.Context, echoID entity.EchoID, userID entity.UserID, typ entity.ReactionType) error {
	_, err := r.db.ExecContext(ctx, `
		DELETE FROM reactions WHERE echo_id = ? AND user_id = ? AND type = ?`,
		echoID.String(), userID.String(), string(typ),
	)
	return wrap(err)
}

// CountsFor returns nonzero tallies for each echo. Missing echoes are absent
// from the map.
func (r *Reactions) CountsFor(ctx context.Context, echoIDs []entity.EchoID, viewer *entity.UserID) (map[entity.EchoID][]ReactionCount, error) {
	if len(echoIDs) == 0 {
		return nil, nil
	}
	args := make([]any, 0, len(echoIDs)+1)
	args = append(args, viewerValue(viewer))
	for _, id := range echoIDs {
		args = append(args, id.String())
	}
	rows, err := r.db.QueryContext(ctx, `
		SELECT echo_id, type, COUNT(*), MAX(CASE WHEN user_id = ? THEN 1 ELSE 0 END)
		FROM reactions
		WHERE echo_id IN (`+placeholders(len(echoIDs))+`)
		GROUP BY echo_id, type`,
		args...,
	)
	if err != nil {
		return nil, wrap(err)
	}
	defer func() { _ = rows.Close() }()

	out := make(map[entity.EchoID][]ReactionCount, len(echoIDs))
	for rows.Next() {
		var (
			echoRaw, typ string
			count        int
			reacted      int
		)
		if err := rows.Scan(&echoRaw, &typ, &count, &reacted); err != nil {
			return nil, wrap(err)
		}
		echoID, ok := entity.ParseEchoID(echoRaw)
		if !ok {
			return nil, fmt.Errorf("repository: bad echo id %q", echoRaw)
		}
		out[echoID] = append(out[echoID], ReactionCount{
			Type:    entity.ReactionType(typ),
			Count:   count,
			Reacted: reacted == 1,
		})
	}
	return out, wrap(rows.Err())
}
