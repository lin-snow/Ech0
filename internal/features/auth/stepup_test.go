package auth

import (
	"testing"
	"time"
)

func TestSessionViewZeroProofIsStale(t *testing.T) {
	created := time.Now()
	view := toSession(Session{CreatedAt: created})

	plain, err := time.Parse(time.RFC3339Nano, view.AuthenticatedAt)
	if err != nil {
		t.Fatalf("parse authenticatedAt: %v", err)
	}
	if !plain.Equal(created) {
		t.Fatalf("authenticatedAt = %v, want display fallback %v", plain, created)
	}
	fresh, err := time.Parse(time.RFC3339Nano, view.FreshUntil)
	if err != nil {
		t.Fatalf("parse freshUntil: %v", err)
	}
	if !fresh.Before(created) {
		t.Fatalf("freshUntil = %v, want a past instant for a zero proof time", fresh)
	}
}

func TestStepUpReturnToRejectsOpenRedirects(t *testing.T) {
	for _, target := range []string{"/", "/settings/account?tab=security", "/a#b"} {
		got, err := stepUpReturnTo(target)
		if err != nil {
			t.Fatalf("stepUpReturnTo(%q): %v", target, err)
		}
		if got != target {
			t.Fatalf("stepUpReturnTo(%q) = %q", target, got)
		}
	}
	for _, target := range []string{
		"https://evil.example",
		"//evil.example/path",
		"/\\evil.example",
		"evil",
		"javascript:alert(1)",
	} {
		if _, err := stepUpReturnTo(target); err == nil {
			t.Fatalf("stepUpReturnTo(%q) accepted an unsafe target", target)
		}
	}
}
