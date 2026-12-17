package repository

import (
	"context"
	"time"

	"github.com/lin-snow/ech0/internal/db/sqlcgen"
	"github.com/lin-snow/ech0/internal/entity"
	"github.com/lin-snow/ech0/internal/features/auth"
)

type OAuthStates struct{ kernel }

func (r *OAuthStates) Create(ctx context.Context, state auth.OAuthLoginState) error {
	return wrap(r.q.CreateOAuthLoginState(ctx, sqlcgen.CreateOAuthLoginStateParams{
		StateHash:          state.StateHash,
		Provider:           state.Provider,
		Verifier:           state.Verifier,
		RedirectUri:        state.RedirectURI,
		ExpiresAt:          state.ExpiresAt.UnixMilli(),
		CreatedAt:          state.CreatedAt.UnixMilli(),
		Nonce:              state.Nonce,
		LinkUserID:         nilableID(state.LinkUserID),
		StepUpUserID:       nilableID(state.StepUpUserID),
		StepUpCredentialID: credentialIDValue(state.StepUpCredentialID),
		ReturnTo:           state.ReturnTo,
	}))
}

func (r *OAuthStates) Consume(ctx context.Context, hash []byte, now time.Time) (auth.OAuthLoginState, error) {
	return withTxValue(ctx, r.kernel, func(q *sqlcgen.Queries) (auth.OAuthLoginState, error) {
		row, err := q.GetOAuthLoginState(ctx, sqlcgen.GetOAuthLoginStateParams{
			StateHash: hash,
			Now:       now.UnixMilli(),
		})
		if err != nil {
			return auth.OAuthLoginState{}, wrap(err)
		}
		if err := q.DeleteOAuthLoginState(ctx, hash); err != nil {
			return auth.OAuthLoginState{}, wrap(err)
		}
		return auth.OAuthLoginState{
			StateHash:          row.StateHash,
			Provider:           row.Provider,
			Verifier:           row.Verifier,
			Nonce:              row.Nonce,
			RedirectURI:        row.RedirectUri,
			LinkUserID:         commentUserIDPtr(row.LinkUserID),
			StepUpUserID:       commentUserIDPtr(row.StepUpUserID),
			StepUpCredentialID: parseCredentialID(row.StepUpCredentialID),
			ReturnTo:           row.ReturnTo,
			ExpiresAt:          time.UnixMilli(row.ExpiresAt),
			CreatedAt:          time.UnixMilli(row.CreatedAt),
		}, nil
	})
}

func credentialIDValue(id *entity.CredentialID) string {
	if id == nil {
		return ""
	}
	return id.String()
}

func parseCredentialID(value string) *entity.CredentialID {
	if value == "" {
		return nil
	}
	id, ok := entity.ParseCredentialID(value)
	if !ok {
		return nil
	}
	return &id
}

// DeleteExpired removes abandoned login states. A state is deleted on consume;
// this sweep covers the flows the user never finished.
func (r *OAuthStates) DeleteExpired(ctx context.Context, now time.Time) error {
	return wrap(r.q.DeleteExpiredOAuthLoginStates(ctx, now.UnixMilli()))
}
