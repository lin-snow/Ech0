// Package ratelimit owns the in-process request budgets. It is deliberately
// transport-free: HTTP middleware and service adapters supply the key and turn
// a denial into their own error shape.
package ratelimit

import (
	"crypto/sha256"
	"encoding/hex"
	"log/slog"
	"maps"
	"strconv"
	"strings"
	"sync"
	"time"
)

// Scope names one budget. Values are stable and appear in error metadata.
type Scope string

const (
	ScopeAnonymous      Scope = "anonymous"
	ScopeAuthenticated  Scope = "authenticated"
	ScopeSigninIP       Scope = "signin_ip"
	ScopeSigninAccount  Scope = "signin_account"
	ScopeRegisterIP     Scope = "register_ip"
	ScopeSetupIP        Scope = "setup_ip"
	ScopeAuthFlowIP     Scope = "auth_flow_ip"
	ScopeDeviceStartIP  Scope = "device_start_ip"
	ScopeDevicePollIP   Scope = "device_poll_ip"
	ScopeOAuthUser      Scope = "oauth_user"
	ScopeCredentialUser Scope = "credential_user"
	ScopeUploadUser     Scope = "upload_user"
	ScopeWriteUser      Scope = "write_user"
	ScopeSocialWriteIP  Scope = "social_write_ip"
	ScopeWebhookUser    Scope = "webhook_user"
	ScopeConnectUser    Scope = "connect_user"
	ScopePreAuthIP      Scope = "preauth_ip"
)

// Rule is one budget.
type Rule struct {
	Limit  int
	Window time.Duration
}

// Policy maps every scope to its rule.
type Policy map[Scope]Rule

// DefaultPolicy is the production table. A missing scope is unlimited, which
// keeps a new handler fail-open until its budget is deliberate.
var DefaultPolicy = Policy{
	ScopeAnonymous:      {Limit: 300, Window: time.Minute},
	ScopeAuthenticated:  {Limit: 600, Window: time.Minute},
	ScopeSigninIP:       {Limit: 30, Window: 15 * time.Minute},
	ScopeSigninAccount:  {Limit: 10, Window: 15 * time.Minute},
	ScopeRegisterIP:     {Limit: 10, Window: time.Hour},
	ScopeSetupIP:        {Limit: 10, Window: time.Hour},
	ScopeAuthFlowIP:     {Limit: 60, Window: time.Minute},
	ScopeDeviceStartIP:  {Limit: 10, Window: time.Hour},
	ScopeDevicePollIP:   {Limit: 120, Window: time.Minute},
	ScopeOAuthUser:      {Limit: 30, Window: time.Minute},
	ScopeCredentialUser: {Limit: 20, Window: time.Hour},
	ScopeUploadUser:     {Limit: 20, Window: time.Minute},
	ScopeWriteUser:      {Limit: 60, Window: time.Minute},
	ScopeSocialWriteIP:  {Limit: 30, Window: time.Minute},
	ScopeWebhookUser:    {Limit: 10, Window: time.Hour},
	ScopeConnectUser:    {Limit: 30, Window: time.Minute},
	ScopePreAuthIP:      {Limit: 1200, Window: time.Minute},
}

// Decision is the outcome of a reservation or a charge.
type Decision struct {
	Allowed    bool
	Scope      Scope
	Limit      int
	Remaining  int
	Window     time.Duration
	RetryAfter time.Duration
}

// Metadata is the ErrorInfo payload for a denial.
func (d Decision) Metadata() map[string]string {
	if d.Scope == "" {
		return nil
	}
	remaining := max(0, d.Remaining)
	seconds := max(1, int64((d.RetryAfter+time.Second-1)/time.Second))
	return map[string]string{
		"scope":               string(d.Scope),
		"retry_after_seconds": strconv.FormatInt(seconds, 10),
		"limit":               strconv.Itoa(d.Limit),
		"window_seconds":      strconv.FormatInt(int64(d.Window/time.Second), 10),
		"remaining":           strconv.Itoa(remaining),
	}
}

// Ticket is one admitted reservation. Cancel returns its cost to the window.
// Cancelling twice is safe.
type Ticket struct {
	limiter *MemoryLimiter
	entry   *entry
	scope   Scope
	key     string
	cost    int
	window  time.Duration
	start   time.Time
	once    sync.Once
}

// Cancel returns the reservation when the work did not happen.
func (t *Ticket) Cancel() {
	if t == nil || t.limiter == nil {
		return
	}
	t.once.Do(func() {
		l := t.limiter
		l.mu.Lock()
		defer l.mu.Unlock()
		if t.entry == nil {
			return
		}
		switch {
		case t.entry.windowStart.Equal(t.start):
			t.entry.current -= t.cost
			if t.entry.current < 0 {
				t.entry.current = 0
			}
		case t.entry.windowStart.Equal(t.start.Add(t.window)):
			t.entry.previous -= t.cost
			if t.entry.previous < 0 {
				t.entry.previous = 0
			}
		}
	})
}

// Limiter is the port used by middleware and handlers.
type Limiter interface {
	Reserve(scope Scope, key string, cost int) (*Ticket, Decision)
	Consume(scope Scope, key string, cost int) Decision
}

// Options tunes one limiter.
type Options struct {
	MaxKeyBytes    int
	EvictionSample int
	Now            func() time.Time
}

// MemoryLimiter keeps sliding-window counters in process memory.
type MemoryLimiter struct {
	mu          sync.Mutex
	policy      Policy
	shards      map[Scope]*shard
	shardCap    int
	maxKeyBytes int
	sample      int
	now         func() time.Time
}

type shard struct {
	entries  map[string]*entry
	lastWarn time.Time
}

type entry struct {
	current     int
	previous    int
	windowStart time.Time
	lastSeen    time.Time
}

// NewMemoryLimiter builds a limiter. Capacity is split evenly across the
// policy's scopes so one noisy scope cannot evict the others.
func NewMemoryLimiter(policy Policy, capacity int, opts Options) *MemoryLimiter {
	if capacity <= 0 {
		capacity = 100_000
	}
	if opts.MaxKeyBytes <= 0 {
		opts.MaxKeyBytes = 128
	}
	if opts.EvictionSample <= 0 {
		opts.EvictionSample = 32
	}
	if opts.Now == nil {
		opts.Now = time.Now
	}
	cp := make(Policy, len(policy))
	maps.Copy(cp, policy)
	shardCap := max(1, capacity/max(1, len(cp)))
	return &MemoryLimiter{
		policy:      cp,
		shards:      make(map[Scope]*shard, len(cp)),
		shardCap:    shardCap,
		maxKeyBytes: opts.MaxKeyBytes,
		sample:      opts.EvictionSample,
		now:         opts.Now,
	}
}

// Reserve admits cost units and returns a ticket. A refusal changes no state.
func (l *MemoryLimiter) Reserve(scope Scope, key string, cost int) (*Ticket, Decision) {
	rule, ok := l.policy[scope]
	if !ok || rule.Limit <= 0 || rule.Window <= 0 {
		return nil, Decision{Allowed: true, Scope: scope, Limit: rule.Limit, Window: rule.Window}
	}
	if cost <= 0 {
		cost = 1
	}
	if cost > rule.Limit {
		return nil, Decision{
			Scope: scope, Limit: rule.Limit, Window: rule.Window,
			RetryAfter: rule.Window,
		}
	}
	key = l.key(key)
	now := l.now()

	l.mu.Lock()
	defer l.mu.Unlock()

	sh := l.shard(scope)
	e := sh.entries[key]
	if e == nil {
		if len(sh.entries) >= l.shardCap && !sh.evict(now, rule.Window, l.sample, l.shardCap) {
			l.warn(scope, sh, now)
			return nil, Decision{Allowed: true, Scope: scope, Limit: rule.Limit, Window: rule.Window}
		}
		e = &entry{windowStart: now}
		sh.entries[key] = e
	}
	e.roll(now, rule.Window)
	estimate := e.estimate(now, rule.Window)
	if estimate+cost > rule.Limit {
		return nil, Decision{
			Scope: scope, Limit: rule.Limit, Window: rule.Window,
			Remaining:  max(0, rule.Limit-estimate),
			RetryAfter: retryAfter(now, e, rule, cost),
		}
	}
	e.current += cost
	e.lastSeen = now
	ticket := Ticket{
		limiter: l, entry: e, scope: scope, key: key,
		cost: cost, window: rule.Window, start: e.windowStart,
	}
	return &ticket, Decision{
		Allowed:   true,
		Scope:     scope,
		Limit:     rule.Limit,
		Window:    rule.Window,
		Remaining: max(0, rule.Limit-estimate-cost),
	}
}

// Consume charges one request and leaves the charge in place.
func (l *MemoryLimiter) Consume(scope Scope, key string, cost int) Decision {
	_, decision := l.Reserve(scope, key, cost)
	return decision
}

// Stats reports the live key count per scope.
func (l *MemoryLimiter) Stats() map[Scope]int {
	l.mu.Lock()
	defer l.mu.Unlock()
	out := make(map[Scope]int, len(l.shards))
	for scope, sh := range l.shards {
		out[scope] = len(sh.entries)
	}
	return out
}

func (l *MemoryLimiter) shard(scope Scope) *shard {
	sh, ok := l.shards[scope]
	if !ok {
		sh = &shard{entries: make(map[string]*entry)}
		l.shards[scope] = sh
	}
	return sh
}

func (l *MemoryLimiter) key(key string) string {
	key = strings.TrimSpace(key)
	if key == "" {
		key = "unknown"
	}
	if len(key) > l.maxKeyBytes {
		sum := sha256.Sum256([]byte(key))
		return "sha256:" + hex.EncodeToString(sum[:])
	}
	return key
}

func (l *MemoryLimiter) warn(scope Scope, sh *shard, now time.Time) {
	if now.Sub(sh.lastWarn) < time.Minute {
		return
	}
	sh.lastWarn = now
	slog.Warn("ratelimit: scope capacity reached; new keys are untracked",
		"scope", scope, "capacity", l.shardCap)
}

func (s *shard) evict(now time.Time, window time.Duration, sample, limit int) bool {
	checked := 0
	for key, e := range s.entries {
		if checked >= sample {
			break
		}
		checked++
		if now.Sub(e.lastSeen) >= 2*window {
			delete(s.entries, key)
		}
	}
	return len(s.entries) < limit
}

func (e *entry) roll(now time.Time, window time.Duration) {
	if e.windowStart.IsZero() {
		e.windowStart = now
		return
	}
	elapsed := now.Sub(e.windowStart)
	if elapsed < window {
		return
	}
	steps := int(elapsed / window)
	if steps == 1 {
		e.previous = e.current
	} else {
		e.previous = 0
	}
	e.current = 0
	e.windowStart = e.windowStart.Add(time.Duration(steps) * window)
}

func (e *entry) estimate(now time.Time, window time.Duration) int {
	elapsed := max(0, now.Sub(e.windowStart))
	if elapsed >= window {
		return e.current
	}
	overlap := 1 - float64(elapsed)/float64(window)
	if overlap < 0 {
		overlap = 0
	}
	return e.current + int(float64(e.previous)*overlap)
}

func retryAfter(now time.Time, e *entry, rule Rule, cost int) time.Duration {
	target := rule.Limit - cost
	elapsed := max(0, now.Sub(e.windowStart))
	var wait time.Duration
	if e.current <= target {
		if e.previous <= 0 {
			return time.Second
		}
		need := float64(target-e.current) / float64(e.previous)
		if need < 0 {
			need = 0
		}
		wait = time.Duration(float64(rule.Window)*(1-need)) - elapsed
	} else {
		// The current window cannot recover. Wait for the roll and for the
		// previous weight to decay to the target.
		need := float64(target) / float64(e.current)
		if need < 0 {
			need = 0
		}
		wait = rule.Window - elapsed + time.Duration(float64(rule.Window)*(1-need))
	}
	if wait < time.Second {
		wait = time.Second
	}
	if wait > 2*rule.Window {
		wait = 2 * rule.Window
	}
	return wait
}

// AccountKey canonicalizes a login name the same way the user lookup does:
// trim and lower-case. Long names are hashed so the key stays bounded.
func AccountKey(username string) string {
	key := strings.ToLower(strings.TrimSpace(username))
	if len(key) > 32 {
		sum := sha256.Sum256([]byte(key))
		return "sha256:" + hex.EncodeToString(sum[:])
	}
	return key
}
