package entity

import (
	"errors"
	"fmt"
)

var (
	// ErrNotFound means the required row does not exist.
	ErrNotFound = errors.New("not found")

	// ErrConflict means a state, version, lease, or ownership precondition
	// rejected the write.
	ErrConflict = errors.New("conflict")

	// ErrDuplicate means a unique or primary-key constraint rejected the write.
	ErrDuplicate = errors.New("duplicate")

	// ErrOAuthReuse means a rotated refresh token was presented again.
	ErrOAuthReuse = fmt.Errorf("%w: refresh token reuse", ErrConflict)

	// ErrAlreadyInitialized means the setup claim lost to another claim.
	ErrAlreadyInitialized = fmt.Errorf("%w: already initialized", ErrConflict)

	// ErrFileOwnerConflict means a file already belongs to another owner.
	ErrFileOwnerConflict = fmt.Errorf("%w: file already has an owner", ErrConflict)
)
