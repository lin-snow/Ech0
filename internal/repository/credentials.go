package repository

import (
	"context"
	"encoding/json"
	"errors"
	"time"

	"github.com/lin-snow/ech0/internal/db/sqlcgen"
	"github.com/lin-snow/ech0/internal/entity"
)

// Credentials owns API tokens and browser sessions. The secret hash is the
// lookup key; the row is the authority for expiry, revocation, and scope.
type Credentials struct{ kernel }

func (r *Credentials) Create(ctx context.Context, c entity.Credential) error {
	scopes, err := json.Marshal(c.Scopes)
	if err != nil {
		return err
	}
	return wrap(r.q.CreateCredential(ctx, sqlcgen.CreateCredentialParams{
		ID:         c.ID.String(),
		UserID:     c.UserID.String(),
		Kind:       string(c.Kind),
		SecretHash: c.SecretHash,
		Name:       c.Name,
		Scopes:     string(scopes),
		Audience:   c.Audience,
		ClientID:   c.ClientID,
		ExpiresAt:  c.ExpiresAt.UnixMilli(),
		RevokedAt:  millis(c.RevokedAt),
		LastUsedAt: millis(c.LastUsedAt),
		AuthAt:     c.AuthAt.UnixMilli(),
		CreatedAt:  c.CreatedAt.UnixMilli(),
		UpdatedAt:  c.UpdatedAt.UnixMilli(),
	}))
}

func (r *Credentials) Get(ctx context.Context, id entity.CredentialID, userID entity.UserID) (entity.Credential, error) {
	row, err := r.q.GetCredential(ctx, sqlcgen.GetCredentialParams{
		ID:     id.String(),
		UserID: userID.String(),
	})
	if err != nil {
		return entity.Credential{}, wrap(err)
	}
	return credentialFromRow(row)
}

// Resolve returns the credential and its user's current role/status for a
// presented secret. Expiry and revocation are part of the
func (r *Credentials) Resolve(ctx context.Context, hash []byte, kind entity.CredentialKind, now time.Time) (entity.CredentialRecord, error) {
	row, err := r.q.ResolveCredential(ctx, sqlcgen.ResolveCredentialParams{
		SecretHash: hash,
		Kind:       string(kind),
		Now:        now.UnixMilli(),
	})
	if err != nil {
		return entity.CredentialRecord{}, wrap(err)
	}
	return credentialRecordFromRow(row)
}

// Lookup is Resolve for callers that treat an unknown secret as absence.
func (r *Credentials) Lookup(ctx context.Context, hash []byte, kind entity.CredentialKind, now time.Time) (entity.CredentialRecord, bool, error) {
	record, err := r.Resolve(ctx, hash, kind, now)
	if errors.Is(err, entity.ErrNotFound) {
		return entity.CredentialRecord{}, false, nil
	}
	if err != nil {
		return entity.CredentialRecord{}, false, err
	}
	return record, true, nil
}

func (r *Credentials) List(ctx context.Context, userID entity.UserID) ([]entity.Credential, error) {
	rows, err := r.q.ListCredentials(ctx, userID.String())
	if err != nil {
		return nil, wrap(err)
	}
	out := make([]entity.Credential, 0, len(rows))
	for _, row := range rows {
		c, err := credentialFromRow(row)
		if err != nil {
			return nil, err
		}
		out = append(out, c)
	}
	return out, nil
}

func (r *Credentials) Revoke(ctx context.Context, id entity.CredentialID, userID entity.UserID, now time.Time) error {
	n, err := r.q.RevokeCredential(ctx, sqlcgen.RevokeCredentialParams{
		Now:    milliPtr(now),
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

func (r *Credentials) RevokeAll(ctx context.Context, userID entity.UserID, except entity.CredentialID, now time.Time) error {
	_, err := r.q.RevokeOtherCredentials(ctx, sqlcgen.RevokeOtherCredentialsParams{
		Now:      milliPtr(now),
		UserID:   userID.String(),
		ExceptID: except.String(),
	})
	return wrap(err)
}

// RevokeByClient disconnects one OAuth client: every token that client received
// for this user stops resolving. Sessions and personal tokens carry no client
// id, so the predicate can never touch them.
func (r *Credentials) RevokeByClient(ctx context.Context, userID entity.UserID, clientID string, now time.Time) error {
	_, err := r.q.RevokeClientCredentials(ctx, sqlcgen.RevokeClientCredentialsParams{
		Now:      milliPtr(now),
		UserID:   userID.String(),
		ClientID: clientID,
	})
	return wrap(err)
}

// SetLastUsedAt records activity at most once per resolver interval. The
// predicate keeps concurrent requests from moving the timestamp backwards.
func (r *Credentials) SetLastUsedAt(ctx context.Context, id entity.CredentialID, now time.Time) error {
	_, err := r.q.SetCredentialLastUsedAt(ctx, sqlcgen.SetCredentialLastUsedAtParams{
		Now: milliPtr(now),
		ID:  id.String(),
	})
	return wrap(err)
}

// SetAuthAt records a successful step-up. It never moves the session expiry:
// proving the subject again is not a new login.
func (r *Credentials) SetAuthAt(ctx context.Context, id entity.CredentialID, userID entity.UserID, now time.Time) error {
	_, err := r.q.SetCredentialAuthAt(ctx, sqlcgen.SetCredentialAuthAtParams{
		Now:    now.UnixMilli(),
		ID:     id.String(),
		UserID: userID.String(),
	})
	return wrap(err)
}

// RevokeSessions signs out every browser session except the current one.
// API tokens are left alone; password changes use RevokeAll instead.
func (r *Credentials) RevokeSessions(ctx context.Context, userID entity.UserID, except entity.CredentialID, now time.Time) error {
	_, err := r.q.RevokeOtherSessions(ctx, sqlcgen.RevokeOtherSessionsParams{
		Now:      milliPtr(now),
		UserID:   userID.String(),
		Kind:     string(entity.CredentialKindSession),
		ExceptID: except.String(),
	})
	return wrap(err)
}

func (r *Credentials) DeleteExpired(ctx context.Context, now time.Time) error {
	return wrap(r.q.DeleteExpiredCredentials(ctx, now.UnixMilli()))
}

func credentialFromRow(row sqlcgen.Credential) (entity.Credential, error) {
	parsedID, ok := entity.ParseCredentialID(row.ID)
	if !ok {
		return entity.Credential{}, entity.ErrNotFound
	}
	parsedUser, ok := entity.ParseUserID(row.UserID)
	if !ok {
		return entity.Credential{}, entity.ErrNotFound
	}
	values, err := decodeScopes(row.Scopes)
	if err != nil {
		return entity.Credential{}, err
	}
	return entity.Credential{
		Base:       entity.Base[entity.CredentialID]{ID: parsedID, CreatedAt: time.UnixMilli(row.CreatedAt)},
		UserID:     parsedUser,
		Kind:       entity.CredentialKind(row.Kind),
		SecretHash: row.SecretHash,
		Name:       row.Name,
		Scopes:     values,
		Audience:   row.Audience,
		ClientID:   row.ClientID,
		ExpiresAt:  time.UnixMilli(row.ExpiresAt),
		RevokedAt:  timeOf(row.RevokedAt),
		LastUsedAt: timeOf(row.LastUsedAt),
		AuthAt:     time.UnixMilli(row.AuthAt),
		UpdatedAt:  time.UnixMilli(row.UpdatedAt),
	}, nil
}

func credentialRecordFromRow(row sqlcgen.ResolveCredentialRow) (entity.CredentialRecord, error) {
	parsedID, ok := entity.ParseCredentialID(row.ID)
	if !ok {
		return entity.CredentialRecord{}, entity.ErrNotFound
	}
	parsedUser, ok := entity.ParseUserID(row.UserID)
	if !ok {
		return entity.CredentialRecord{}, entity.ErrNotFound
	}
	values, err := decodeScopes(row.Scopes)
	if err != nil {
		return entity.CredentialRecord{}, err
	}
	return entity.CredentialRecord{
		Credential: entity.Credential{
			Base:       entity.Base[entity.CredentialID]{ID: parsedID, CreatedAt: time.UnixMilli(row.CreatedAt)},
			UserID:     parsedUser,
			Kind:       entity.CredentialKind(row.Kind),
			SecretHash: row.SecretHash,
			Name:       row.Name,
			Scopes:     values,
			Audience:   row.Audience,
			ExpiresAt:  time.UnixMilli(row.ExpiresAt),
			RevokedAt:  timeOf(row.RevokedAt),
			LastUsedAt: timeOf(row.LastUsedAt),
			AuthAt:     time.UnixMilli(row.AuthAt),
			UpdatedAt:  time.UnixMilli(row.UpdatedAt),
		},
		Role:   entity.UserRole(row.Role),
		Status: entity.UserStatus(row.Status),
	}, nil
}

func decodeScopes(raw string) ([]string, error) {
	if raw == "" {
		return nil, nil
	}
	var values []string
	if err := json.Unmarshal([]byte(raw), &values); err != nil {
		return nil, err
	}
	return values, nil
}
