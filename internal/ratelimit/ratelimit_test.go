package ratelimit

import (
	"strings"
	"testing"
	"time"
)

func fixedClock(now *time.Time) func() time.Time {
	return func() time.Time { return *now }
}

func TestReserveRefundAndRetryAfter(t *testing.T) {
	now := time.Unix(1_700_000_000, 0).UTC()
	limiter := NewMemoryLimiter(
		Policy{ScopeAnonymous: {Limit: 2, Window: time.Minute}},
		100,
		Options{Now: fixedClock(&now)},
	)

	a, decision := limiter.Reserve(ScopeAnonymous, "ip", 1)
	if !decision.Allowed {
		t.Fatalf("first reserve denied: %+v", decision)
	}
	if _, decision = limiter.Reserve(ScopeAnonymous, "ip", 1); !decision.Allowed {
		t.Fatalf("second reserve denied: %+v", decision)
	}
	if _, decision = limiter.Reserve(ScopeAnonymous, "ip", 1); decision.Allowed {
		t.Fatal("third reserve admitted past the limit")
	}
	if decision.RetryAfter <= 0 {
		t.Fatalf("RetryAfter = %v, want positive", decision.RetryAfter)
	}
	if got := decision.Metadata()["scope"]; got != string(ScopeAnonymous) {
		t.Fatalf("metadata scope = %q", got)
	}

	a.Cancel()
	again, decision := limiter.Reserve(ScopeAnonymous, "ip", 1)
	if !decision.Allowed {
		t.Fatalf("reserve after refund denied: %+v", decision)
	}
	again.Cancel()
	again.Cancel() // idempotent
	if _, decision = limiter.Reserve(ScopeAnonymous, "ip", 1); !decision.Allowed {
		t.Fatalf("double cancel removed two charges: %+v", decision)
	}
}

func TestCancelDoesNotRemoveAnotherRequestsCharge(t *testing.T) {
	now := time.Unix(1_700_000_000, 0).UTC()
	limiter := NewMemoryLimiter(
		Policy{ScopeSigninIP: {Limit: 2, Window: time.Minute}},
		100,
		Options{Now: fixedClock(&now)},
	)

	a, _ := limiter.Reserve(ScopeSigninIP, "ip", 1)
	if _, decision := limiter.Reserve(ScopeSigninIP, "ip", 1); !decision.Allowed {
		t.Fatalf("second reserve denied: %+v", decision)
	}

	// Roll one window, then charge a new request. A's cancel must return A's
	// previous-window charge, not the new request's current-window charge.
	now = now.Add(90 * time.Second)
	_, decision := limiter.Reserve(ScopeSigninIP, "ip", 1)
	if !decision.Allowed {
		t.Fatalf("new-window reserve denied: %+v", decision)
	}
	a.Cancel()

	if _, decision := limiter.Reserve(ScopeSigninIP, "ip", 1); !decision.Allowed {
		t.Fatalf("post-cancel reserve denied: %+v", decision)
	} else if decision.Remaining != 0 {
		t.Fatalf("Remaining = %d, want 0 (C's charge must survive A's cancel)", decision.Remaining)
	}
}

func TestCapacityFailsOpenForNewKeys(t *testing.T) {
	now := time.Unix(1_700_000_000, 0).UTC()
	limiter := NewMemoryLimiter(
		Policy{ScopeAnonymous: {Limit: 1, Window: time.Minute}},
		2,
		Options{Now: fixedClock(&now)},
	)

	if _, decision := limiter.Reserve(ScopeAnonymous, "k1", 1); !decision.Allowed {
		t.Fatalf("k1 denied: %+v", decision)
	}
	if _, decision := limiter.Reserve(ScopeAnonymous, "k1", 1); decision.Allowed {
		t.Fatal("k1 admitted twice")
	}
	if _, decision := limiter.Reserve(ScopeAnonymous, "k2", 1); !decision.Allowed {
		t.Fatalf("k2 denied: %+v", decision)
	}

	ticket, decision := limiter.Reserve(ScopeAnonymous, "k3", 1)
	if !decision.Allowed || ticket != nil {
		t.Fatalf("new key at capacity = (%v, %+v), want allowed and untracked", ticket, decision)
	}
	if _, decision := limiter.Reserve(ScopeAnonymous, "k1", 1); decision.Allowed {
		t.Fatal("existing key lost its budget at capacity")
	}
}

func TestAccountKeyMatchesLoginNormalization(t *testing.T) {
	if got, want := AccountKey("  Alice "), "alice"; got != want {
		t.Fatalf("AccountKey = %q, want %q", got, want)
	}
	long := strings.Repeat("A", 40)
	got := AccountKey(long)
	if !strings.HasPrefix(got, "sha256:") {
		t.Fatalf("long AccountKey = %q, want sha256 prefix", got)
	}
	if got != AccountKey(strings.ToLower(long)) {
		t.Fatal("case variants of a long name must share a key")
	}
	if got == AccountKey(strings.Repeat("B", 40)) {
		t.Fatal("different long names must not share a key")
	}
}
