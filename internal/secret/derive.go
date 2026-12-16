package secret

import (
	"crypto/hkdf"
	"crypto/sha256"
	"errors"
	"fmt"
	"strings"
)

// Purposes are HKDF info strings. A purpose is part of the derived key's
// identity: changing a value derives a different key, so rotate by adding a
// versioned constant instead of editing an existing one.
const (
	// PurposeCommentForm signs comment form tokens and per-IP hashes.
	PurposeCommentForm = "ech0:comment-form-sign:v1"

	// PurposeVisitor signs visitor identity cookies.
	PurposeVisitor = "ech0:visitor-sign:v1"
)

// DeriveKey expands the master key into a 32-byte subkey bound to purpose.
// Derivation is deterministic and stateless: the result is never persisted, and
// every boot re-derives the same bytes from the same master key.
func (c *Cipher) DeriveKey(purpose string) ([]byte, error) {
	if c == nil || len(c.primary) != keySize {
		return nil, errors.New("secret: cipher is not initialized")
	}
	if strings.TrimSpace(purpose) == "" {
		return nil, errors.New("secret: derivation purpose is required")
	}
	key, err := hkdf.Key(sha256.New, c.primary, nil, purpose, keySize)
	if err != nil {
		return nil, fmt.Errorf("secret: derive %q: %w", purpose, err)
	}
	return key, nil
}
