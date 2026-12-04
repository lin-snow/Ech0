package repository

import (
	"context"
	"database/sql"
	"time"
	"uuid"

	"github.com/lin-snow/ech0/internal/entity"
)

type AuthIdentities struct {
	db *sql.DB
}

func NewAuthIdentities(db *sql.DB) *AuthIdentities { return &AuthIdentities{db: db} }

func (r *AuthIdentities) Get(ctx context.Context, provider, subject string) (entity.AuthIdentity, error) {
	var id, userID string
	var created int64
	err := r.db.QueryRowContext(ctx, `
		SELECT id, user_id, created_at FROM auth_identities
		WHERE provider = ? AND subject = ?`, provider, subject,
	).Scan(&id, &userID, &created)
	if err != nil {
		return entity.AuthIdentity{}, wrap(err)
	}
	return scanIdentity(id, userID, provider, subject, created)
}

func (r *AuthIdentities) Create(ctx context.Context, identity entity.AuthIdentity) error {
	_, err := r.db.ExecContext(ctx, `
		INSERT INTO auth_identities (id, user_id, provider, subject, created_at)
		VALUES (?, ?, ?, ?, ?)`,
		identity.ID.String(), identity.UserID.String(), identity.Provider, identity.Subject,
		identity.CreatedAt.UnixNano(),
	)
	return wrap(err)
}

func NewAuthIdentity(userID entity.UserID, provider, subject string, now time.Time) entity.AuthIdentity {
	return entity.AuthIdentity{
		Base:     entity.Base[entity.AuthIdentityID]{ID: entity.AuthIdentityID(uuid.New()), CreatedAt: now},
		UserID:   userID,
		Provider: provider,
		Subject:  subject,
	}
}

func scanIdentity(id, userID, provider, subject string, created int64) (entity.AuthIdentity, error) {
	parsedID, ok := entity.ParseAuthIdentityID(id)
	if !ok {
		return entity.AuthIdentity{}, ErrNotFound
	}
	parsedUser, ok := entity.ParseUserID(userID)
	if !ok {
		return entity.AuthIdentity{}, ErrNotFound
	}
	return entity.AuthIdentity{
		Base:     entity.Base[entity.AuthIdentityID]{ID: parsedID, CreatedAt: time.Unix(0, created)},
		UserID:   parsedUser,
		Provider: provider,
		Subject:  subject,
	}, nil
}
