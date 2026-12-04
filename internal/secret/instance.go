package secret

import (
	"context"
	"crypto/rand"
	"encoding/base64"
	"errors"
	"fmt"
	"io"
	"strings"
)

const instanceSecretSize = 32

// GenerateInstanceSecret returns a fresh signing secret for sessions and
// CSRF-like tokens. It is not a settings encryption key.
func GenerateInstanceSecret() (string, error) {
	secret := make([]byte, instanceSecretSize)
	if _, err := io.ReadFull(rand.Reader, secret); err != nil {
		return "", fmt.Errorf("secret: instance secret: %w", err)
	}
	return base64.RawURLEncoding.EncodeToString(secret), nil
}

// ValidateInstanceSecret rejects a stored value that cannot be a 32-byte
// secret. A bad value is an error, never a silent rotation.
func ValidateInstanceSecret(value string) error {
	value = strings.TrimSpace(value)
	if value == "" {
		return errors.New("secret: instance secret is empty")
	}
	for _, encoding := range []*base64.Encoding{
		base64.RawURLEncoding,
		base64.URLEncoding,
		base64.RawStdEncoding,
		base64.StdEncoding,
	} {
		decoded, err := encoding.DecodeString(value)
		if err == nil && len(decoded) == instanceSecretSize {
			return nil
		}
	}
	return errors.New("secret: instance secret must encode 32 bytes")
}

// InstanceSecretStore is the narrow app_kv surface used for bootstrap. The
// settings repository is intentionally not imported here.
type InstanceSecretStore interface {
	GetOrCreate(ctx context.Context, namespace, key string, create func() (string, error)) (string, error)
}

// LoadOrCreateInstanceSecret reads the instance signing secret, creates it on
// first boot, and rejects an existing value that is not a 32-byte secret.
func LoadOrCreateInstanceSecret(ctx context.Context, store InstanceSecretStore) (string, error) {
	value, err := store.GetOrCreate(ctx, "system", "instance_secret", GenerateInstanceSecret)
	if err != nil {
		return "", fmt.Errorf("secret: instance secret: %w", err)
	}
	if err := ValidateInstanceSecret(value); err != nil {
		return "", err
	}
	return value, nil
}
