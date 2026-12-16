package setting

import (
	"errors"
	"fmt"
	"strings"

	"github.com/lin-snow/ech0/internal/secret"
)

// Codec is the JSON and optional AES-GCM boundary. Repository rows stay raw
// strings; only this type knows whether a group is encrypted.
type Codec struct {
	cipher *secret.Cipher
}

func NewCodec(cipher *secret.Cipher) *Codec { return &Codec{cipher: cipher} }

// Encode normalizes, serializes, and optionally encrypts one group value.
func (c *Codec) Encode(group Group, value any) (string, error) {
	normalized, err := group.Normalize(value)
	if err != nil {
		return "", err
	}
	body, err := group.Encode(normalized)
	if err != nil {
		return "", err
	}
	if !group.Encrypted() {
		return string(body), nil
	}
	if c == nil || c.cipher == nil {
		return "", errors.New("setting: encryption is not configured")
	}
	envelope, err := c.cipher.Seal(body, c.aad(group.Key()))
	if err != nil {
		return "", err
	}
	return envelope, nil
}

// Decode reverses Encode and rejects plaintext for an encrypted group.
func (c *Codec) Decode(group Group, raw string) (any, error) {
	body := []byte(raw)
	if group.Encrypted() {
		if c == nil || c.cipher == nil {
			return nil, errors.New("setting: encryption is not configured")
		}
		if !strings.HasPrefix(raw, "enc:") {
			return nil, fmt.Errorf("setting %s: encrypted group contains plaintext", group.Key())
		}
		plaintext, err := c.cipher.Open(raw, c.aad(group.Key()))
		if err != nil {
			return nil, fmt.Errorf("setting %s: %w", group.Key(), err)
		}
		body = plaintext
	} else if strings.HasPrefix(raw, "enc:") {
		return nil, fmt.Errorf("setting %s: unencrypted group contains an envelope", group.Key())
	}

	value, err := group.Decode(body)
	if err != nil {
		return nil, err
	}
	value, err = group.Normalize(value)
	if err != nil {
		return nil, err
	}
	if err := group.Validate(value); err != nil {
		return nil, fmt.Errorf("setting %s: %w", group.Key(), err)
	}
	return value, nil
}

func (c *Codec) aad(groupKey string) string {
	if c == nil || c.cipher == nil {
		return ""
	}
	return "ech0:settings:v1:" + c.cipher.KeyID() + ":" + groupKey
}
