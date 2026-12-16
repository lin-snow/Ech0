package authn

import (
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"errors"
)

const (
	SessionPrefix = "ech0_sess_"
	TokenPrefix   = "ech0_pat_"
	secretBytes   = 32
)

// NewSecret returns a plaintext credential and its at-rest hash. The plaintext
// is shown exactly once; only the hash is stored.
func NewSecret(prefix string) (string, []byte, error) {
	raw := make([]byte, secretBytes)
	if _, err := rand.Read(raw); err != nil {
		return "", nil, err
	}
	secret := prefix + base64.RawURLEncoding.EncodeToString(raw)
	return secret, HashSecret(secret), nil
}

func HashSecret(secret string) []byte {
	sum := sha256.Sum256([]byte(secret))
	return sum[:]
}

var ErrMalformedSecret = errors.New("malformed credential")
