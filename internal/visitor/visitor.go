// Package visitor owns the anonymous browser identity used by public social
// actions. It is deliberately not a credential: a Visitor may like or react,
// but it can never authorize anything else, and it is never merged into a
// member account.
//
// The package carries no HTTP middleware; cookie transport lives in
// internal/server/middleware.
package visitor

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"strings"
	"uuid"
)

type key struct{}

// WithKey stores the derived actor key on the request context.
func WithKey(ctx context.Context, value string) context.Context {
	return context.WithValue(ctx, key{}, value)
}

// KeyFromContext returns the derived visitor key, if the request is anonymous
// and the visitor middleware ran.
func KeyFromContext(ctx context.Context) (string, bool) {
	value, ok := ctx.Value(key{}).(string)
	return value, ok && value != ""
}

// NewID returns a fresh visitor identifier.
func NewID() string {
	return uuid.NewV7().String()
}

// Key derives the stored actor key from a visitor UUID. Only this digest is
// persisted; the cookie value itself never reaches the database.
func Key(id string) string {
	sum := sha256.Sum256([]byte(id))
	return hex.EncodeToString(sum[:])
}

// Signer signs and verifies visitor IDs with an HKDF-derived key. A Visitor is
// not a credential, but the signature still matters: without it a client could
// choose another browser's identity and delete its likes.
type Signer struct {
	key []byte
}

// New builds a signer. The key is derived from the instance master key and is
// never persisted.
func New(key []byte) *Signer {
	if len(key) == 0 {
		panic("visitor: signing key is required")
	}
	return &Signer{key: key}
}

// Sign returns id with its detached signature.
func (s *Signer) Sign(id string) string {
	return id + "." + s.sign(id)
}

func (s *Signer) sign(id string) string {
	mac := hmac.New(sha256.New, s.key)
	_, _ = mac.Write([]byte(id))
	return base64.RawURLEncoding.EncodeToString(mac.Sum(nil))
}

// Verify returns the visitor ID when value carries a valid signature.
func (s *Signer) Verify(value string) (string, bool) {
	id, signature, ok := strings.Cut(value, ".")
	if !ok || id == "" || signature == "" {
		return "", false
	}
	if _, err := uuid.Parse(id); err != nil {
		return "", false
	}
	if !hmac.Equal([]byte(signature), []byte(s.sign(id))) {
		return "", false
	}
	return id, true
}
