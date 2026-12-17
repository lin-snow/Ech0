package repository

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"github.com/lin-snow/ech0/internal/db/sqlcgen"
	"github.com/lin-snow/ech0/internal/entity"
)

const (
	setupNamespace = "setup"
	setupKey       = "initialized"

	instanceNamespace = "instance"
	instanceKey       = "id"
)

// Setup is the one-way instance lifecycle marker. The row's presence is the
// state; its value is diagnostic only.
type Setup struct{ kernel }

type setupMarker struct {
	Version int    `json:"version"`
	At      int64  `json:"at"`
	Owner   string `json:"owner"`
}

// Initialized reports whether the claim row exists. It deliberately ignores
// expires_at: the lifecycle is not a cache entry.
func (s *Setup) Initialized(ctx context.Context) (bool, error) {
	_, err := s.q.GetAppKV(ctx, sqlcgen.GetAppKVParams{
		Namespace: setupNamespace,
		Key:       setupKey,
	})
	if errors.Is(err, sql.ErrNoRows) {
		return false, nil
	}
	if err != nil {
		return false, fmt.Errorf("setup: read flag: %w", err)
	}
	return true, nil
}

// Claim creates the owner, its password, and the flag in one transaction. The
// conditional insert serializes concurrent claims; zero rows means another
// claim won.
func (s *Setup) Claim(ctx context.Context, u entity.User, passwordHash, instanceID string, now time.Time) error {
	return s.withTx(ctx, func(q *sqlcgen.Queries) error {
		n, err := q.InsertOwnerIfAbsent(ctx, sqlcgen.InsertOwnerIfAbsentParams{
			ID:        u.ID.String(),
			Username:  u.Username,
			Nickname:  u.Nickname,
			Email:     u.Email,
			Locale:    u.Locale,
			Timezone:  u.Timezone,
			Version:   int64(u.Version),
			CreatedAt: u.CreatedAt.UnixMilli(),
			UpdatedAt: u.UpdatedAt.UnixMilli(),
		})
		if err != nil {
			return fmt.Errorf("setup: insert owner: %w", wrap(err))
		}
		if n == 0 {
			return entity.ErrAlreadyInitialized
		}
		if err := q.UpsertPassword(ctx, sqlcgen.UpsertPasswordParams{
			UserID:       u.ID.String(),
			PasswordHash: passwordHash,
			UpdatedAt:    now.UnixMilli(),
		}); err != nil {
			return fmt.Errorf("setup: insert password: %w", wrap(err))
		}
		marker, err := json.Marshal(setupMarker{
			Version: 1,
			At:      now.UnixMilli(),
			Owner:   u.ID.String(),
		})
		if err != nil {
			return fmt.Errorf("setup: encode marker: %w", err)
		}
		if err := q.UpsertAppKV(ctx, sqlcgen.UpsertAppKVParams{
			Namespace: setupNamespace,
			Key:       setupKey,
			Value:     string(marker),
			CreatedAt: now.UnixMilli(),
			UpdatedAt: now.UnixMilli(),
		}); err != nil {
			return fmt.Errorf("setup: write flag: %w", wrap(err))
		}
		if err := q.UpsertAppKV(ctx, sqlcgen.UpsertAppKVParams{
			Namespace: instanceNamespace,
			Key:       instanceKey,
			Value:     instanceID,
			CreatedAt: now.UnixMilli(),
			UpdatedAt: now.UnixMilli(),
		}); err != nil {
			return fmt.Errorf("setup: write instance id: %w", wrap(err))
		}
		return nil
	})
}
