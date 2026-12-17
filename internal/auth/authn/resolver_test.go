package authn_test

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/lin-snow/ech0/internal/auth/authn"
	"github.com/lin-snow/ech0/internal/entity"
)

func TestResolverDoesNotFallBackFromInvalidBearerToCookie(t *testing.T) {
	store := &stubStore{record: activeRecord(time.Now())}
	resolver := authn.NewResolver(store, authn.NewCookie())

	req := httptest.NewRequestWithContext(context.Background(), "GET", "/api/v1/files", nil)
	req.AddCookie(&http.Cookie{Name: authn.SessionCookieName, Value: "valid-cookie"})
	req.Header.Set("Authorization", "Basic not-a-bearer")

	identity, source, err := resolver.Resolve(context.Background(), req)
	if !errors.Is(err, authn.ErrInvalidCredential) {
		t.Fatalf("err = %v, want ErrInvalidCredential", err)
	}
	if source != authn.SourceBearer {
		t.Fatalf("source = %q, want bearer", source)
	}
	if identity.Authenticated() {
		t.Fatal("invalid bearer must not fall back to the cookie")
	}
	if store.lookups != 0 || store.touches != 0 {
		t.Fatalf("lookups = %d, touches = %d; cookie must not be resolved", store.lookups, store.touches)
	}
}

func TestResolverTouchesLastUsedAtMostOncePerInterval(t *testing.T) {
	now := time.Now()
	store := &stubStore{record: activeRecord(now)}
	resolver := authn.NewResolver(store, authn.NewCookie())

	req := httptest.NewRequestWithContext(context.Background(), "GET", "/api/v1/files", nil)
	req.AddCookie(&http.Cookie{Name: authn.SessionCookieName, Value: "valid-cookie"})

	if _, _, err := resolver.Resolve(context.Background(), req); err != nil {
		t.Fatal(err)
	}
	if store.touches != 1 {
		t.Fatalf("touches = %d, want 1", store.touches)
	}

	store.record.LastUsedAt = &now
	if _, _, err := resolver.Resolve(context.Background(), req); err != nil {
		t.Fatal(err)
	}
	if store.touches != 1 {
		t.Fatalf("touches = %d, want no second write inside the interval", store.touches)
	}
}

type stubStore struct {
	record  entity.CredentialRecord
	touches int
	lookups int
}

func (s *stubStore) Create(context.Context, entity.Credential) error { return nil }

func (s *stubStore) Lookup(context.Context, []byte, entity.CredentialKind, time.Time) (entity.CredentialRecord, bool, error) {
	s.lookups++
	return s.record, true, nil
}

func (s *stubStore) SetLastUsedAt(_ context.Context, _ entity.CredentialID, now time.Time) error {
	s.touches++
	s.record.LastUsedAt = &now
	return nil
}

func (s *stubStore) SetAuthAt(_ context.Context, _ entity.CredentialID, _ entity.UserID, now time.Time) error {
	s.record.AuthAt = now
	return nil
}

func (s *stubStore) List(context.Context, entity.UserID) ([]entity.Credential, error) {
	return nil, nil
}

func (s *stubStore) Get(context.Context, entity.CredentialID, entity.UserID) (entity.Credential, error) {
	return entity.Credential{}, nil
}

func (s *stubStore) Revoke(context.Context, entity.CredentialID, entity.UserID, time.Time) error {
	return nil
}

func (s *stubStore) RevokeByClient(context.Context, entity.UserID, string, time.Time) error {
	return nil
}

func (s *stubStore) RevokeAll(context.Context, entity.UserID, entity.CredentialID, time.Time) error {
	return nil
}

func (s *stubStore) RevokeSessions(context.Context, entity.UserID, entity.CredentialID, time.Time) error {
	return nil
}

func activeRecord(now time.Time) entity.CredentialRecord {
	return entity.CredentialRecord{
		Credential: entity.Credential{
			Base: entity.Base[entity.CredentialID]{
				ID:        entity.CredentialID{1},
				CreatedAt: now,
			},
			UserID:    entity.UserID{1},
			Kind:      entity.CredentialKindSession,
			ExpiresAt: now.Add(time.Hour),
			AuthAt:    now,
		},
		Role:   entity.UserRoleMember,
		Status: entity.UserStatusActive,
	}
}
