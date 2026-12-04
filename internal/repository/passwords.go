package repository

import (
	"context"
	"database/sql"
	"time"

	"github.com/lin-snow/ech0/internal/entity"
)

type Passwords struct {
	db *sql.DB
}

func NewPasswords(db *sql.DB) *Passwords { return &Passwords{db: db} }

func (r *Passwords) Get(ctx context.Context, userID entity.UserID) (entity.UserPassword, error) {
	var hash string
	var updated int64
	err := r.db.QueryRowContext(ctx,
		`SELECT password_hash, updated_at FROM user_passwords WHERE user_id = ?`, userID.String(),
	).Scan(&hash, &updated)
	if err != nil {
		return entity.UserPassword{}, wrap(err)
	}
	return entity.UserPassword{UserID: userID, Hash: hash, UpdatedAt: time.Unix(0, updated)}, nil
}

func (r *Passwords) Set(ctx context.Context, userID entity.UserID, hash string, now time.Time) error {
	_, err := r.db.ExecContext(ctx, `
		INSERT INTO user_passwords (user_id, password_hash, updated_at) VALUES (?, ?, ?)
		ON CONFLICT(user_id) DO UPDATE SET password_hash = excluded.password_hash, updated_at = excluded.updated_at`,
		userID.String(), hash, now.UnixNano(),
	)
	return wrap(err)
}

func (r *Passwords) Delete(ctx context.Context, userID entity.UserID) error {
	_, err := r.db.ExecContext(ctx, `DELETE FROM user_passwords WHERE user_id = ?`, userID.String())
	return wrap(err)
}
