package visitor_test

import (
	"strings"
	"testing"
	"uuid"

	"github.com/lin-snow/ech0/internal/visitor"
)

func TestSignerRoundTrip(t *testing.T) {
	signer := visitor.New([]byte("test-signing-key"))
	id := uuid.NewV7().String()
	value := signer.Sign(id)

	got, ok := signer.Verify(value)
	if !ok || got != id {
		t.Fatalf("Verify(%q) = %q, %v", value, got, ok)
	}
	if _, ok := signer.Verify(id); ok {
		t.Fatal("an unsigned id must not verify")
	}
	if _, ok := signer.Verify(value + "x"); ok {
		t.Fatal("a tampered signature must not verify")
	}
	if _, ok := signer.Verify("not-a-uuid." + strings.Split(value, ".")[1]); ok {
		t.Fatal("a malformed id must not verify")
	}
	if visitor.New([]byte("another-key")).Sign(id) == value {
		t.Fatal("different keys must produce different signatures")
	}
}

func TestKeyIsNotTheCookieValue(t *testing.T) {
	id := uuid.NewV7().String()
	key := visitor.Key(id)
	if key == id || len(key) != 64 {
		t.Fatalf("Key(%q) = %q", id, key)
	}
	if key != visitor.Key(id) {
		t.Fatal("Key must be deterministic")
	}
}

func TestNewIDIsParseable(t *testing.T) {
	id := visitor.NewID()
	if _, err := uuid.Parse(id); err != nil {
		t.Fatalf("NewID() = %q: %v", id, err)
	}
	if id == visitor.NewID() {
		t.Fatal("NewID must not repeat")
	}
}
