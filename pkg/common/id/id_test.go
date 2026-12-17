package id_test

import (
	"testing"
	"uuid"

	"github.com/lin-snow/ech0/pkg/common/id"
)

const (
	echo id.Prefix = "echo_"
	file id.Prefix = "file_"
)

func TestRoundTrip(t *testing.T) {
	key := uuid.NewV7()

	got, ok := echo.Parse(echo.Format(key))
	if !ok {
		t.Fatalf("Parse(Format(%s)) rejected", key)
	}

	if got != key {
		t.Fatalf("round trip: got %s want %s", got, key)
	}
}

func TestNewIsParseable(t *testing.T) {
	s := echo.New()

	if _, ok := echo.Parse(s); !ok {
		t.Fatalf("Parse(New()) rejected %q", s)
	}

	if len(s) != len(echo)+26 {
		t.Fatalf("len(New()) = %d want %d", len(s), len(echo)+26)
	}
}

func TestParseRejectsOtherTypes(t *testing.T) {
	if _, ok := echo.Parse(file.Format(uuid.NewV7())); ok {
		t.Fatal("accepted an id with another prefix")
	}
}

func TestParseRejectsMalformed(t *testing.T) {
	encoded := echo.Format(uuid.NewV7())

	for name, s := range map[string]string{
		"empty":        "",
		"prefix only":  string(echo),
		"no prefix":    encoded[len(echo):],
		"truncated":    encoded[:len(encoded)-1],
		"padded":       encoded + "a",
		"bad alphabet": string(echo) + "0" + encoded[len(echo)+1:],
		"upper case":   "ECHO_" + encoded[len(echo):],
	} {
		if _, ok := echo.Parse(s); ok {
			t.Errorf("accepted %s: %q", name, s)
		}
	}
}

func TestFormatIsTheOnlySpelling(t *testing.T) {
	key := uuid.NewV7()
	encoded := echo.Format(key)

	spellings := 0

	for _, last := range "abcdefghijklmnopqrstuvwxyz234567" {
		candidate := encoded[:len(encoded)-1] + string(last)

		if got, ok := echo.Parse(candidate); ok && got == key {
			spellings++
		}
	}

	if spellings != 1 {
		t.Fatalf("id has %d accepted spellings, want 1", spellings)
	}
}
