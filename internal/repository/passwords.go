package repository

import (
	"context"
	"time"

	"github.com/lin-snow/ech0/internal/db/sqlcgen"
	"github.com/lin-snow/ech0/internal/entity"
)

type Passwords struct{ kernel }

func (r *Passwords) Get(ctx context.Context, userID entity.UserID) (entity.UserPassword, error) {
	row, err := r.q.GetPassword(ctx, userID.String())
	if err != nil {
		return entity.UserPassword{}, wrap(err)
	}
	return entity.UserPassword{
		UserID:    userID,
		Hash:      row.PasswordHash,
		UpdatedAt: time.UnixMilli(row.UpdatedAt),
	}, nil
}

func (r *Passwords) Set(ctx context.Context, userID entity.UserID, hash string, now time.Time) error {
	return wrap(r.q.UpsertPassword(ctx, sqlcgen.UpsertPasswordParams{
		UserID:       userID.String(),
		PasswordHash: hash,
		UpdatedAt:    now.UnixMilli(),
	}))
}

func (r *Passwords) Delete(ctx context.Context, userID entity.UserID) error {
	return wrap(r.q.DeletePassword(ctx, userID.String()))
}
