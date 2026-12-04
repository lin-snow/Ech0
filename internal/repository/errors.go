package repository

import "errors"

var (
	// ErrNotFound means the row does not exist.
	ErrNotFound = errors.New("repository: not found")
	// ErrConflict means a uniqueness rule rejected the write.
	ErrConflict = errors.New("repository: conflict")
	// ErrOAuthReuse means a rotated refresh token was presented again.
	ErrOAuthReuse = errors.New("repository: refresh token reuse")
)
