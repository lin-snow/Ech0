// Package secret owns the at-rest encryption boundary for settings and derives
// every signing subkey the process needs from the same master key. It knows
// nothing about setting groups, SQL, or HTTP.
package secret

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
)

const (
	keySize     = 32
	nonceSize   = 12
	envelopeV1  = "v1"
	defaultName = "secret.key"
)

// Config is the key resolution input. Key wins over KeyFile, which wins over
// the generated file under DataDir.
type Config struct {
	Key     string
	KeyFile string
	DataDir string
}

// Cipher is a concrete AES-256-GCM envelope implementation. There is no
// interface until a second backend (for example KMS) exists.
type Cipher struct {
	primary []byte
	kid     string
	keys    map[string][]byte
}

// LoadOrCreate resolves a key from Config. An explicitly configured key file
// that is missing is an error; a missing default file is generated once.
func LoadOrCreate(cfg Config) (*Cipher, error) {
	key, err := resolveKey(cfg)
	if err != nil {
		return nil, err
	}
	kid := KeyID(key)
	return &Cipher{primary: key, kid: kid, keys: map[string][]byte{kid: key}}, nil
}

// KeyID is the short public identifier embedded in an envelope.
func KeyID(key []byte) string {
	sum := sha256.Sum256(key)
	return hex.EncodeToString(sum[:4])
}

// KeyID returns the primary key identifier.
func (c *Cipher) KeyID() string {
	if c == nil {
		return ""
	}
	return c.kid
}

// Seal encrypts plaintext and returns an envelope. The AAD binds the
// ciphertext to its key and setting group.
func (c *Cipher) Seal(plaintext []byte, aad string) (string, error) {
	if c == nil || len(c.primary) != keySize {
		return "", errors.New("secret: cipher is not initialized")
	}
	block, err := aes.NewCipher(c.primary)
	if err != nil {
		return "", fmt.Errorf("secret: %w", err)
	}
	gcm, err := cipher.NewGCM(block)
	if err != nil {
		return "", fmt.Errorf("secret: %w", err)
	}
	nonce := make([]byte, nonceSize)
	if _, err := io.ReadFull(rand.Reader, nonce); err != nil {
		return "", fmt.Errorf("secret: nonce: %w", err)
	}
	sealed := gcm.Seal(nil, nonce, plaintext, []byte(aad))
	payload := make([]byte, 0, len(nonce)+len(sealed))
	payload = append(payload, nonce...)
	payload = append(payload, sealed...)
	return "enc:" + envelopeV1 + ":" + c.kid + ":" +
		base64.RawURLEncoding.EncodeToString(payload), nil
}

// Open decrypts an envelope. A plaintext value is not accepted here: that is
// the codec's decision, and it is an error for encrypted groups.
func (c *Cipher) Open(envelope string, aad string) ([]byte, error) {
	if c == nil {
		return nil, errors.New("secret: cipher is not initialized")
	}
	parts := strings.Split(envelope, ":")
	if len(parts) != 4 || parts[0] != "enc" || parts[1] != envelopeV1 {
		return nil, errors.New("secret: invalid envelope")
	}
	key, ok := c.keys[parts[2]]
	if !ok {
		return nil, errors.New("secret: unknown key id")
	}
	payload, err := base64.RawURLEncoding.DecodeString(parts[3])
	if err != nil {
		return nil, fmt.Errorf("secret: envelope payload: %w", err)
	}
	if len(payload) <= nonceSize {
		return nil, errors.New("secret: envelope is too short")
	}
	block, err := aes.NewCipher(key)
	if err != nil {
		return nil, fmt.Errorf("secret: %w", err)
	}
	gcm, err := cipher.NewGCM(block)
	if err != nil {
		return nil, fmt.Errorf("secret: %w", err)
	}
	plaintext, err := gcm.Open(nil, payload[:nonceSize], payload[nonceSize:], []byte(aad))
	if err != nil {
		return nil, errors.New("secret: decrypt failed")
	}
	return plaintext, nil
}

func resolveKey(cfg Config) ([]byte, error) {
	if key := strings.TrimSpace(cfg.Key); key != "" {
		return parseKey(key)
	}
	if file := strings.TrimSpace(cfg.KeyFile); file != "" {
		key, err := readKeyFile(file)
		if err != nil {
			return nil, fmt.Errorf("secret: key file %s: %w", file, err)
		}
		return key, nil
	}
	if strings.TrimSpace(cfg.DataDir) == "" {
		return nil, errors.New("secret: data directory is required")
	}
	path := filepath.Join(cfg.DataDir, defaultName)
	key, err := readKeyFile(path)
	if err == nil {
		return key, nil
	}
	if !errors.Is(err, os.ErrNotExist) {
		return nil, fmt.Errorf("secret: key file %s: %w", path, err)
	}
	if err := os.MkdirAll(cfg.DataDir, 0o755); err != nil {
		return nil, fmt.Errorf("secret: create data directory: %w", err)
	}
	key, err = createKeyFile(path)
	if err != nil {
		return nil, fmt.Errorf("secret: create key file %s: %w", path, err)
	}
	return key, nil
}

func readKeyFile(path string) ([]byte, error) {
	body, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	return parseKey(string(body))
}

func createKeyFile(path string) ([]byte, error) {
	key := make([]byte, keySize)
	if _, err := io.ReadFull(rand.Reader, key); err != nil {
		return nil, err
	}
	encoded := base64.RawStdEncoding.EncodeToString(key) + "\n"

	file, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600)
	if errors.Is(err, os.ErrExist) {
		// Another process won the race. Read its key rather than replacing it.
		return readKeyFile(path)
	}
	if err != nil {
		return nil, err
	}
	if _, err := io.WriteString(file, encoded); err != nil {
		_ = file.Close()
		_ = os.Remove(path)
		return nil, err
	}
	if err := file.Sync(); err != nil {
		_ = file.Close()
		_ = os.Remove(path)
		return nil, err
	}
	if err := file.Close(); err != nil {
		_ = os.Remove(path)
		return nil, err
	}
	if dir, err := os.Open(filepath.Dir(path)); err == nil {
		_ = dir.Sync()
		_ = dir.Close()
	}
	return key, nil
}

func parseKey(value string) ([]byte, error) {
	value = strings.TrimSpace(value)
	if value == "" {
		return nil, errors.New("empty key")
	}
	if len(value) == keySize {
		return []byte(value), nil
	}
	for _, encoding := range []*base64.Encoding{
		base64.RawStdEncoding,
		base64.StdEncoding,
		base64.RawURLEncoding,
		base64.URLEncoding,
	} {
		key, err := encoding.DecodeString(value)
		if err == nil && len(key) == keySize {
			return key, nil
		}
	}
	return nil, fmt.Errorf("key must be %d raw bytes or base64-encoded %d bytes", keySize, keySize)
}
