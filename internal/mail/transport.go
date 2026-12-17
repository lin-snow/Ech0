package mail

import (
	"context"
	"errors"
)

// Transport performs one delivery attempt. Retry policy belongs to the caller.
type Transport interface {
	Send(ctx context.Context, msg Message) error
}

var (
	// ErrNotConfigured means no usable SMTP configuration exists.
	ErrNotConfigured = errors.New("mail: not configured")
	// ErrInvalidConfig means the stored configuration cannot build a transport.
	ErrInvalidConfig = errors.New("mail: invalid configuration")
)
