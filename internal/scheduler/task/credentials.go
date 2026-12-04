package task

import (
	"context"
	"time"

	"github.com/lin-snow/ech0/internal/scheduler"
)

// CredentialCleaner removes credentials whose lifetime has ended. Revoked
// rows are kept until expiry so an operator can still see the audit trail.
type CredentialCleaner interface {
	DeleteExpired(context.Context, time.Time) error
}

func credentialsSweep(creds CredentialCleaner) scheduler.Task {
	return scheduler.Task{
		Name:       "credentials.expire",
		Schedule:   scheduler.Every(24 * time.Hour),
		RunOnStart: true,
		Timeout:    time.Minute,
		Run: func(ctx context.Context) error {
			return creds.DeleteExpired(ctx, time.Now())
		},
	}
}
