package cursor

import (
	"errors"
	"testing"

	"github.com/lin-snow/ech0/internal/pagination"
)

func TestEncodeDecodeRoundTrip(t *testing.T) {
	hash := pagination.Hash(pagination.KindFile, "created_at:desc", "scope")
	want := pagination.Token{
		Version:    pagination.Version,
		Kind:       pagination.KindFile,
		Order:      "created_at:desc",
		Key:        pagination.Key{Sort: 1_700_000_000_000_000_000, ID: "00000000-0000-0000-0000-000000000001"},
		FilterHash: hash,
	}
	raw, err := Encode(want)
	if err != nil {
		t.Fatalf("Encode: %v", err)
	}
	if raw == "" {
		t.Fatal("Encode returned an empty token")
	}
	got, err := Decode(raw, pagination.KindFile, "created_at:desc", hash)
	if err != nil {
		t.Fatalf("Decode: %v", err)
	}
	if got != want {
		t.Fatalf("Decode = %+v, want %+v", got, want)
	}
	if got.After() == nil || *got.After() != want.Key {
		t.Fatalf("After = %+v, want %+v", got.After(), want.Key)
	}
}

func TestDecodeRejectsMismatches(t *testing.T) {
	hash := pagination.Hash(pagination.KindFile)
	raw, err := Encode(pagination.Token{
		Kind:       pagination.KindFile,
		Order:      "created_at:desc",
		Key:        pagination.Key{Sort: 1, ID: "00000000-0000-0000-0000-000000000001"},
		FilterHash: hash,
	})
	if err != nil {
		t.Fatalf("Encode: %v", err)
	}
	tests := []struct {
		name  string
		raw   string
		kind  string
		order string
		hash  uint64
	}{
		{"kind", raw, pagination.KindEcho, "created_at:desc", hash},
		{"order", raw, pagination.KindFile, "created_at:asc", hash},
		{"filter", raw, pagination.KindFile, "created_at:desc", hash + 1},
		{"malformed", "not-base64!", pagination.KindFile, "created_at:desc", hash},
	}
	for _, tt := range tests {
		if _, err := Decode(tt.raw, tt.kind, tt.order, tt.hash); !errors.Is(err, pagination.ErrInvalid) {
			t.Fatalf("%s: Decode error = %v, want pagination.ErrInvalid", tt.name, err)
		}
	}
}

func TestDecodeEmptyIsFirstPage(t *testing.T) {
	got, err := Decode("", pagination.KindFile, "created_at:desc", 42)
	if err != nil {
		t.Fatalf("Decode empty: %v", err)
	}
	if got.After() != nil {
		t.Fatalf("empty token After = %+v, want nil", got.After())
	}
}

func TestEncodeRejectsIncompleteToken(t *testing.T) {
	if _, err := Encode(pagination.Token{Kind: pagination.KindFile, Order: "created_at:desc"}); !errors.Is(err, pagination.ErrInvalid) {
		t.Fatalf("Encode missing id error = %v, want pagination.ErrInvalid", err)
	}
	if _, err := Encode(pagination.Token{
		Kind:  pagination.KindFile,
		Order: "created_at:desc",
		Key:   pagination.Key{ID: "not-a-uuid"},
	}); !errors.Is(err, pagination.ErrInvalid) {
		t.Fatalf("Encode bad id error = %v, want pagination.ErrInvalid", err)
	}
}
