package authn

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"strings"
	"time"

	"github.com/lin-snow/ech0/internal/entity"
)

type Source string

const (
	SourceNone   Source = ""
	SourceCookie Source = "cookie"
	SourceBearer Source = "bearer"

	// lastUsedInterval bounds writes caused by ordinary request traffic.
	lastUsedInterval = 5 * time.Minute
)

type Resolver struct {
	store  CredentialStore
	cookie Cookie
}

func NewResolver(store CredentialStore, cookie Cookie) *Resolver {
	return &Resolver{store: store, cookie: cookie}
}

func (r *Resolver) Cookie() Cookie { return r.cookie }

// Resolve turns one request into an identity. No credential means anonymous;
// an invalid credential is an error, never a downgrade. A storage failure is
// returned as-is so the transport can answer 503 instead of 401.
func (r *Resolver) Resolve(ctx context.Context, req *http.Request) (Identity, Source, error) {
	if header := req.Header.Get("Authorization"); header != "" {
		secret, ok := bearer(header)
		if !ok {
			return Anonymous(), SourceBearer, ErrInvalidCredential
		}
		identity, err := r.resolve(ctx, secret, entity.CredentialKindToken)
		if err != nil {
			return Anonymous(), SourceBearer, err
		}
		return identity, SourceBearer, nil
	}
	if secret, ok := r.cookie.Read(req); ok {
		identity, err := r.resolve(ctx, secret, entity.CredentialKindSession)
		if err != nil {
			return Anonymous(), SourceCookie, err
		}
		return identity, SourceCookie, nil
	}
	return Anonymous(), SourceNone, nil
}

func (r *Resolver) resolve(ctx context.Context, secret string, kind entity.CredentialKind) (Identity, error) {
	record, found, err := r.store.Lookup(ctx, HashSecret(secret), kind)
	if err != nil {
		return Identity{}, err
	}
	if !found || record.Status != entity.UserStatusActive {
		return Identity{}, ErrInvalidCredential
	}
	now := time.Now()
	if record.LastUsedAt == nil || now.Sub(*record.LastUsedAt) >= lastUsedInterval {
		if err := r.store.TouchLastUsed(ctx, record.ID, now); err != nil {
			slog.Warn("authn: update credential last-used time", "credential", record.ID.String(), "error", err)
		}
	}
	identityKind := KindSession
	if kind == entity.CredentialKindToken {
		identityKind = KindToken
	}
	return NewIdentity(
		record.UserID,
		identityKind,
		record.Role,
		record.Status,
		record.Audience,
		record.ID,
		record.Scopes,
	), nil
}

func bearer(header string) (string, bool) {
	parts := strings.SplitN(header, " ", 2)
	if len(parts) != 2 || !strings.EqualFold(parts[0], "Bearer") {
		return "", false
	}
	secret := strings.TrimSpace(parts[1])
	return secret, secret != ""
}

var ErrNoCredential = errors.New("no credential")
