package task

import (
	"context"
	"errors"
	"time"

	"github.com/lin-snow/ech0/internal/scheduler"
)

// The state sweep prunes the ephemeral tables. Each table is its own port, so
// the catalog lives next to the sweep instead of at the composition root.
// DeleteExpired removes rows whose lifetime ended at or before now; it is
// idempotent.

// CredentialStore prunes credentials whose lifetime has ended.
type CredentialStore interface {
	DeleteExpired(context.Context, time.Time) error
}

// OAuthCodeStore prunes authorization codes whose lifetime has ended.
type OAuthCodeStore interface {
	DeleteExpired(context.Context, time.Time) error
}

// OAuthLoginStateStore prunes abandoned login states.
type OAuthLoginStateStore interface {
	DeleteExpired(context.Context, time.Time) error
}

// OAuthRefreshTokenStore prunes refresh tokens whose lifetime has ended.
type OAuthRefreshTokenStore interface {
	DeleteExpired(context.Context, time.Time) error
}

// DeviceCodeStore prunes device codes whose lifetime has ended.
type DeviceCodeStore interface {
	DeleteExpired(context.Context, time.Time) error
}

// WebAuthnStore prunes ceremony state whose lifetime has ended.
type WebAuthnStore interface {
	DeleteExpired(context.Context, time.Time) error
}

// KVStore prunes key-value rows whose TTL has passed.
type KVStore interface {
	DeleteExpired(context.Context, time.Time) error
}

// State is the ephemeral tables pruned by the daily pass. Tables are
// independent: one failure does not stop the rest, and errors.Join reports
// every failure to the scheduler.
type State struct {
	Credentials        CredentialStore
	OAuthCodes         OAuthCodeStore
	OAuthStates        OAuthLoginStateStore
	OAuthRefreshTokens OAuthRefreshTokenStore
	DeviceCodes        DeviceCodeStore
	WebAuthn           WebAuthnStore
	KV                 KVStore
}

// stateSweep prunes every ephemeral table in one daily pass.
func stateSweep(state State) scheduler.Task {
	return scheduler.Task{
		Name:       "state.expire",
		Schedule:   scheduler.Every(24 * time.Hour),
		RunOnStart: true,
		Timeout:    5 * time.Minute,
		Run: func(ctx context.Context) error {
			now := time.Now()
			return errors.Join(
				state.Credentials.DeleteExpired(ctx, now),
				state.OAuthCodes.DeleteExpired(ctx, now),
				state.OAuthStates.DeleteExpired(ctx, now),
				state.OAuthRefreshTokens.DeleteExpired(ctx, now),
				state.DeviceCodes.DeleteExpired(ctx, now),
				state.WebAuthn.DeleteExpired(ctx, now),
				state.KV.DeleteExpired(ctx, now),
			)
		},
	}
}
