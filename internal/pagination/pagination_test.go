package pagination

import (
	"errors"
	"testing"
)

func TestLimit(t *testing.T) {
	tests := []struct {
		in   int32
		want int
		bad  bool
	}{
		{-1, 0, true},
		{0, DefaultLimit, false},
		{1, 1, false},
		{MaxLimit, MaxLimit, false},
		{MaxLimit + 1, MaxLimit, false},
	}
	for _, tt := range tests {
		got, err := Limit(tt.in)
		if tt.bad {
			if !errors.Is(err, ErrInvalid) {
				t.Fatalf("Limit(%d) error = %v, want ErrInvalid", tt.in, err)
			}
			continue
		}
		if err != nil || got != tt.want {
			t.Fatalf("Limit(%d) = %d, %v; want %d, nil", tt.in, got, err, tt.want)
		}
	}
}

func TestSort(t *testing.T) {
	got, err := Sort("", "")
	if err != nil || got.By != "created_at" || got.Order != OrderDesc {
		t.Fatalf("Sort defaults = %+v, %v", got, err)
	}
	got, err = Sort(" Created_At ", "ASC")
	if err != nil || got.TokenOrder() != "created_at:asc" {
		t.Fatalf("Sort explicit = %+v, %v", got, err)
	}
	if _, err := Sort("updated_at", ""); !errors.Is(err, ErrInvalid) {
		t.Fatalf("Sort(updated_at) error = %v, want ErrInvalid", err)
	}
	if _, err := Sort("", "sideways"); !errors.Is(err, ErrInvalid) {
		t.Fatalf("Sort(sideways) error = %v, want ErrInvalid", err)
	}
}

func TestHashSeparatesParts(t *testing.T) {
	if Hash("ab", "c") == Hash("a", "bc") {
		t.Fatal("length-prefixed hash collided on different part boundaries")
	}
	first, second := Hash("a", "b"), Hash("a", "b")
	if first != second {
		t.Fatal("hash is not stable")
	}
}

func TestEncodeDecodeRoundTrip(t *testing.T) {
	hash := Hash(KindFile, "created_at:desc", "scope")
	want := Token{
		Version:    Version,
		Kind:       KindFile,
		Order:      "created_at:desc",
		Key:        Key{Sort: 1_700_000_000_000_000_000, ID: "00000000-0000-0000-0000-000000000001"},
		FilterHash: hash,
	}
	raw, err := Encode(want)
	if err != nil {
		t.Fatalf("Encode: %v", err)
	}
	if raw == "" {
		t.Fatal("Encode returned an empty token")
	}
	got, err := Decode(raw, KindFile, "created_at:desc", hash)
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
	hash := Hash(KindFile)
	raw, err := Encode(Token{
		Kind:       KindFile,
		Order:      "created_at:desc",
		Key:        Key{Sort: 1, ID: "00000000-0000-0000-0000-000000000001"},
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
		{"kind", raw, KindEcho, "created_at:desc", hash},
		{"order", raw, KindFile, "created_at:asc", hash},
		{"filter", raw, KindFile, "created_at:desc", hash + 1},
		{"malformed", "not-base64!", KindFile, "created_at:desc", hash},
	}
	for _, tt := range tests {
		if _, err := Decode(tt.raw, tt.kind, tt.order, tt.hash); !errors.Is(err, ErrInvalid) {
			t.Fatalf("%s: Decode error = %v, want ErrInvalid", tt.name, err)
		}
	}
}

func TestDecodeEmptyIsFirstPage(t *testing.T) {
	got, err := Decode("", KindFile, "created_at:desc", 42)
	if err != nil {
		t.Fatalf("Decode empty: %v", err)
	}
	if got.After() != nil {
		t.Fatalf("empty token After = %+v, want nil", got.After())
	}
}

func TestEncodeRejectsIncompleteToken(t *testing.T) {
	if _, err := Encode(Token{Kind: KindFile, Order: "created_at:desc"}); !errors.Is(err, ErrInvalid) {
		t.Fatalf("Encode missing id error = %v, want ErrInvalid", err)
	}
	if _, err := Encode(Token{
		Kind:  KindFile,
		Order: "created_at:desc",
		Key:   Key{ID: "not-a-uuid"},
	}); !errors.Is(err, ErrInvalid) {
		t.Fatalf("Encode bad id error = %v, want ErrInvalid", err)
	}
}
