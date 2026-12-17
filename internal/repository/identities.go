package repository

import (
	"context"
	"time"

	"github.com/google/uuid"

	"github.com/lin-snow/ech0/internal/db/sqlcgen"
	"github.com/lin-snow/ech0/internal/entity"
)

type AuthIdentities struct{ kernel }

func (r *AuthIdentities) Create(ctx context.Context, identity entity.AuthIdentity) error {
	return wrap(r.q.CreateAuthIdentity(ctx, sqlcgen.CreateAuthIdentityParams{
		ID:        identity.ID.String(),
		UserID:    identity.UserID.String(),
		Provider:  identity.Provider,
		Subject:   identity.Subject,
		CreatedAt: identity.CreatedAt.UnixMilli(),
	}))
}

func (r *AuthIdentities) Get(ctx context.Context, provider, subject string) (entity.AuthIdentity, error) {
	row, err := r.q.GetAuthIdentity(ctx, sqlcgen.GetAuthIdentityParams{
		Provider: provider,
		Subject:  subject,
	})
	if err != nil {
		return entity.AuthIdentity{}, wrap(err)
	}
	return scanIdentity(row.ID, row.UserID, row.Provider, row.Subject, row.CreatedAt)
}

func (r *AuthIdentities) ListByUser(ctx context.Context, userID entity.UserID) ([]entity.AuthIdentity, error) {
	rows, err := r.q.ListAuthIdentitiesByUser(ctx, userID.String())
	if err != nil {
		return nil, wrap(err)
	}
	out := make([]entity.AuthIdentity, 0, len(rows))
	for _, row := range rows {
		identity, err := scanIdentity(row.ID, row.UserID, row.Provider, row.Subject, row.CreatedAt)
		if err != nil {
			return nil, err
		}
		out = append(out, identity)
	}
	return out, nil
}

func (r *AuthIdentities) Delete(ctx context.Context, id entity.AuthIdentityID, userID entity.UserID) error {
	n, err := r.q.DeleteAuthIdentity(ctx, sqlcgen.DeleteAuthIdentityParams{
		ID:     id.String(),
		UserID: userID.String(),
	})
	if err != nil {
		return wrap(err)
	}
	if n == 0 {
		return entity.ErrNotFound
	}
	return nil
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
		return entity.AuthIdentity{}, entity.ErrNotFound
	}
	parsedUser, ok := entity.ParseUserID(userID)
	if !ok {
		return entity.AuthIdentity{}, entity.ErrNotFound
	}
	return entity.AuthIdentity{
		Base:     entity.Base[entity.AuthIdentityID]{ID: parsedID, CreatedAt: time.UnixMilli(created)},
		UserID:   parsedUser,
		Provider: provider,
		Subject:  subject,
	}, nil
}
