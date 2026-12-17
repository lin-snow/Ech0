package secret

import (
	"bytes"
	"encoding/hex"
	"testing"
)

// The known answer pins the HKDF parameters (SHA-256, empty salt, info label):
// changing any of them silently invalidates every outstanding signed token.
func TestDeriveKeyKnownAnswer(t *testing.T) {
	master := make([]byte, keySize)
	for i := range master {
		master[i] = byte(i)
	}
	c, err := LoadOrCreate(Config{Key: string(master)})
	if err != nil {
		t.Fatalf("LoadOrCreate: %v", err)
	}
	key, err := c.DeriveKey(PurposeCommentForm)
	if err != nil {
		t.Fatalf("DeriveKey: %v", err)
	}
	const want = "cb20c95bf4f3d3d7041bde19d30bcd2b2b26a4091a590bb14cef1fcf06baa57c"
	if got := hex.EncodeToString(key); got != want {
		t.Fatalf("derived key = %s, want %s", got, want)
	}
}

func TestDeriveKeySeparatesPurposes(t *testing.T) {
	c := testCipher(t)
	first, err := c.DeriveKey("ech0:test-a:v1")
	if err != nil {
		t.Fatalf("DeriveKey: %v", err)
	}
	again, err := c.DeriveKey("ech0:test-a:v1")
	if err != nil {
		t.Fatalf("DeriveKey: %v", err)
	}
	if !bytes.Equal(first, again) {
		t.Fatal("same purpose derived different keys")
	}
	other, err := c.DeriveKey("ech0:test-b:v1")
	if err != nil {
		t.Fatalf("DeriveKey: %v", err)
	}
	if bytes.Equal(first, other) {
		t.Fatal("different purposes derived the same key")
	}
	if bytes.Equal(first, c.primary) {
		t.Fatal("subkey equals the master key")
	}
}

func TestDeriveKeyRejectsEmptyPurpose(t *testing.T) {
	if _, err := testCipher(t).DeriveKey("  "); err == nil {
		t.Fatal("empty purpose was accepted")
	}
}
