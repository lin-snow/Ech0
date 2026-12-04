package secret

import (
	"bytes"
	"encoding/base64"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func testCipher(t *testing.T) *Cipher {
	t.Helper()
	c, err := LoadOrCreate(Config{Key: base64.RawStdEncoding.EncodeToString(bytes.Repeat([]byte{7}, keySize))})
	if err != nil {
		t.Fatalf("LoadOrCreate: %v", err)
	}
	return c
}

func TestCipherRoundTrip(t *testing.T) {
	c := testCipher(t)
	envelope, err := c.Seal([]byte(`{"secret":"value"}`), "aad")
	if err != nil {
		t.Fatalf("Seal: %v", err)
	}
	if !strings.HasPrefix(envelope, "enc:v1:"+c.KeyID()+":") {
		t.Fatalf("unexpected envelope %q", envelope)
	}
	plaintext, err := c.Open(envelope, "aad")
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	if string(plaintext) != `{"secret":"value"}` {
		t.Fatalf("plaintext = %q", plaintext)
	}
}

func TestCipherRejectsWrongAADAndTamper(t *testing.T) {
	c := testCipher(t)
	envelope, err := c.Seal([]byte("payload"), "group-a")
	if err != nil {
		t.Fatalf("Seal: %v", err)
	}
	if _, err := c.Open(envelope, "group-b"); err == nil {
		t.Fatal("Open accepted a different AAD")
	}

	parts := strings.Split(envelope, ":")
	payload, err := base64.RawURLEncoding.DecodeString(parts[3])
	if err != nil {
		t.Fatalf("decode payload: %v", err)
	}
	payload[len(payload)-1] ^= 0xff
	parts[3] = base64.RawURLEncoding.EncodeToString(payload)
	if _, err := c.Open(strings.Join(parts, ":"), "group-a"); err == nil {
		t.Fatal("Open accepted tampered ciphertext")
	}
}

func TestKeyFileIsCreatedOnceAndReused(t *testing.T) {
	dir := t.TempDir()
	first, err := LoadOrCreate(Config{DataDir: dir})
	if err != nil {
		t.Fatalf("first LoadOrCreate: %v", err)
	}
	path := filepath.Join(dir, defaultName)
	info, err := os.Stat(path)
	if err != nil {
		t.Fatalf("stat key: %v", err)
	}
	if info.Mode().Perm() != 0o600 {
		t.Fatalf("key mode = %o, want 600", info.Mode().Perm())
	}
	second, err := LoadOrCreate(Config{DataDir: dir})
	if err != nil {
		t.Fatalf("second LoadOrCreate: %v", err)
	}
	if first.KeyID() != second.KeyID() {
		t.Fatalf("key id changed: %s -> %s", first.KeyID(), second.KeyID())
	}
}

func TestExplicitKeyFileMissingIsAnError(t *testing.T) {
	_, err := LoadOrCreate(Config{
		KeyFile: filepath.Join(t.TempDir(), "missing.key"),
		DataDir: t.TempDir(),
	})
	if err == nil {
		t.Fatal("missing explicit key file was accepted")
	}
}

func TestInstanceSecretValidation(t *testing.T) {
	value, err := GenerateInstanceSecret()
	if err != nil {
		t.Fatalf("GenerateInstanceSecret: %v", err)
	}
	if err := ValidateInstanceSecret(value); err != nil {
		t.Fatalf("generated secret invalid: %v", err)
	}
	if err := ValidateInstanceSecret("not-a-secret"); err == nil {
		t.Fatal("invalid secret was accepted")
	}
}
