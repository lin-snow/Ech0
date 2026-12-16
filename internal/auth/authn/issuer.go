package authn

import (
	"context"
	"errors"
	"time"

	"github.com/google/uuid"

	"github.com/lin-snow/ech0/internal/entity"
)

// CredentialStore is the persistence shape authn needs. The concrete
// repository lives in internal/repository and returns entity.CredentialRecord.
type CredentialStore interface {
	Create(ctx context.Context, credential entity.Credential) error
	Lookup(ctx context.Context, hash []byte, kind entity.CredentialKind, now time.Time) (entity.CredentialRecord, bool, error)
	SetLastUsedAt(ctx context.Context, id entity.CredentialID, now time.Time) error
	SetAuthAt(ctx context.Context, id entity.CredentialID, userID entity.UserID, now time.Time) error
	RevokeByClient(ctx context.Context, userID entity.UserID, clientID string, now time.Time) error
	List(ctx context.Context, userID entity.UserID) ([]entity.Credential, error)
	Get(ctx context.Context, id entity.CredentialID, userID entity.UserID) (entity.Credential, error)
	Revoke(ctx context.Context, id entity.CredentialID, userID entity.UserID, now time.Time) error
	RevokeAll(ctx context.Context, userID entity.UserID, except entity.CredentialID, now time.Time) error
	RevokeSessions(ctx context.Context, userID entity.UserID, except entity.CredentialID, now time.Time) error
}

const MaxTokenTTL = 365 * 24 * time.Hour

type Issuer struct {
	store CredentialStore
	now   func() time.Time
}

func NewIssuer(store CredentialStore) *Issuer {
	return &Issuer{store: store, now: time.Now}
}

func (i *Issuer) nowOr() time.Time {
	if i.now != nil {
		return i.now()
	}
	return time.Now()
}

func (i *Issuer) IssueSession(ctx context.Context, userID entity.UserID) (string, entity.Credential, error) {
	secret, hash, err := NewSecret(SessionPrefix)
	if err != nil {
		return "", entity.Credential{}, err
	}
	now := i.nowOr()
	credential := entity.Credential{
		Base:       entity.Base[entity.CredentialID]{ID: entity.CredentialID(uuid.New()), CreatedAt: now},
		UserID:     userID,
		Kind:       entity.CredentialKindSession,
		SecretHash: hash,
		Name:       "session",
		Audience:   "web",
		ExpiresAt:  now.Add(SessionTTL),
		AuthAt:     now,
		UpdatedAt:  now,
	}
	if err := i.store.Create(ctx, credential); err != nil {
		return "", entity.Credential{}, err
	}
	return secret, credential, nil
}

func (i *Issuer) IssueToken(
	ctx context.Context,
	userID entity.UserID,
	name string,
	clientID string,
	scopes []string,
	audience string,
	ttl time.Duration,
) (string, entity.Credential, error) {
	if ttl <= 0 || ttl > MaxTokenTTL {
		return "", entity.Credential{}, errors.New("token lifetime must be between 0 and 365 days")
	}
	if audience == "" {
		audience = "api"
	}
	secret, hash, err := NewSecret(TokenPrefix)
	if err != nil {
		return "", entity.Credential{}, err
	}
	now := i.nowOr()
	credential := entity.Credential{
		Base:       entity.Base[entity.CredentialID]{ID: entity.CredentialID(uuid.New()), CreatedAt: now},
		UserID:     userID,
		Kind:       entity.CredentialKindToken,
		SecretHash: hash,
		Name:       name,
		Scopes:     scopes,
		Audience:   audience,
		ClientID:   clientID,
		ExpiresAt:  now.Add(ttl),
		AuthAt:     now,
		UpdatedAt:  now,
	}
	if err := i.store.Create(ctx, credential); err != nil {
		return "", entity.Credential{}, err
	}
	return secret, credential, nil
}

func (i *Issuer) Revoke(ctx context.Context, id entity.CredentialID, userID entity.UserID) error {
	return i.store.Revoke(ctx, id, userID, i.nowOr())
}

func (i *Issuer) RevokeAll(ctx context.Context, userID entity.UserID, except entity.CredentialID) error {
	return i.store.RevokeAll(ctx, userID, except, i.nowOr())
}

func (i *Issuer) RevokeSessions(ctx context.Context, userID entity.UserID, except entity.CredentialID) error {
	return i.store.RevokeSessions(ctx, userID, except, i.nowOr())
}
