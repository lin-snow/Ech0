# Rate Limiting

Status: implemented (v1). The limiter, client identity, middleware, and
per-flow budgets are in place; PreAuth remains opt-in and off by default.

Scope: in-process request admission control for a single Ech0 instance:
client identity behind proxies, a sliding-window limiter, the policy table,
per-flow enforcement, and the 429 contract.

Out of scope: distributed or persistent limiting, Redis, WAF/IP reputation,
captcha, account lockout, byte quotas, upload concurrency, and media
bandwidth. Those are separate policies or separate deployments.

Implements: `errors.md` (429, `RESOURCE_EXHAUSTED`, `Retry-After`).
Normative language: MUST, SHOULD, MAY per RFC 2119.

## 1. Principles

- Rate limiting is admission control, not authorization. It runs before the
  use case and never decides who may do what.
- Limit by identity, not by route string. A route can be renamed; an IP, a
  user, and a canonical username cannot.
- Two dimensions. A catch-all budget bounds every request (anonymous by IP,
  authenticated by user). A per-flow budget tightens one operation (sign-in,
  register, upload, write). The catch-all is the floor; per-flow is the
  ceiling.
- Count failures where failure is the attack. Sign-in charges before the
  password check and refunds only on success. Upload and write charge on
  success because success is the cost.
- State is in-process and ephemeral. A restart resets every budget. That is
  acceptable for one SQLite-backed instance; multi-instance coordination is a
  later design, behind the same `Limiter` interface.
- Fail open for availability, never evict active state. Capacity pressure is
  observable. Evicting an active entry would let an attacker reset a budget
  by cycling keys; that is worse than admitting a new key.
- Policy is code. The numbers in §6 are starting points; change them with
  measurements, not per-deployment knobs.
- One error shape: `google.rpc.Status`. One header in v1: `Retry-After`.
- No new dependency for the core. `golang.org/x/time/rate` is a fallback, not
  the default.

## 2. Threat model

In scope:

- Credential stuffing and password spraying: many IPs against one account,
  one IP against many accounts.
- Registration spam and account enumeration through response differences.
- Passkey, device-code, and OAuth endpoint flooding.
- Upload and write floods from a valid account.
- Anonymous API floods that cause SQLite reads or expensive JSON.
- `X-Forwarded-For` spoofing when directly exposed or behind a misconfigured
  proxy.
- IPv6 address rotation inside one delegated prefix.
- High-cardinality limiter keys filling memory.

Out of scope:

- Botnets with unlimited IPs and accounts; that is edge/WAF territory.
- Volumetric DDoS that saturates bandwidth.
- A compromised authenticated account; that is authorization and audit.
- Byte quotas, disk exhaustion, and upload concurrency; see the file and
  storage policies.
- Multi-instance coordination.

## 3. Shape

```
request
   │
   ▼
RequestID → ClientIP → AccessLog → Recover → OriginCheck
   │
   ▼
PreAuth (optional, IP ceiling)
   │
   ▼
Authenticate → authz.Actor
   │
   ▼
RateLimit (catch-all: anonymous IP | authenticated user)
   │
   ▼
handler → per-flow scope (sign-in, register, upload, write, ...)
```

| Layer | Package | Responsibility | MUST NOT |
|---|---|---|---|
| Edge identity | `internal/clientip` | peer, XFF, trusted proxies, rate-limit key | authorize, limit |
| Limiter | `internal/ratelimit` | policy, sliding window, `Reserve`/`Cancel` | HTTP, auth, logging |
| Global middleware | `internal/middleware` | catch-all scope, 429 | know per-flow policy |
| Per-flow | `internal/server/*`, `internal/handler` | sign-in, register, device, OAuth, upload, write | parse XFF, own counters |
| Error | `internal/apierror` | 429, `RetryInfo`, `Retry-After` | import `internal/ratelimit` |

`internal/ratelimit` imports the standard library only. `internal/clientip`
imports the standard library only. `internal/middleware` imports both.
`internal/apierror` stays independent: the caller passes retry duration and
metadata as primitives.

## 4. Client identity

### 4.1 Resolution

The peer is the host part of `r.RemoteAddr`, parsed with
`netip.ParseAddrPort`. An IPv4-mapped IPv6 address is unmapped to IPv4 before
any comparison.

Trusted proxies are a list of CIDRs, single IPs, or the keywords `private` and
`none`:

- `private` (default) is loopback, RFC 1918, link-local, and ULA.
- `none` trusts no proxy.
- An empty list means `private`.
- An invalid CIDR or keyword MUST fail process startup. Silent fallback hides
  a deployment error.

If the peer is not trusted, `X-Forwarded-For` and `X-Real-IP` are ignored; the
client is the peer. If the peer is trusted, the resolver walks
`X-Forwarded-For` right to left, skipping every trusted hop. The first
untrusted entry is the client. If the header is missing, `X-Real-IP` is used
only when the peer is trusted; otherwise the peer is the client. An empty or
malformed chain falls back to the peer, not to a partially trusted entry.

The resolved address is stored in the request context as a `netip.Addr`. It is
never written back to a request header.

`private` is a convention, not discovery. A public CDN or load balancer must
be listed explicitly; otherwise its address is the client and every user
shares one bucket.

### 4.2 Rate-limit key

`clientip.RateKey` turns an address into the key used by the limiter:

- IPv4: `/32`, one address.
- IPv6: `/64` by default, configurable.
- The prefix is applied with `netip.Prefix.Masked()`; the result is formatted
  canonically.

`RateKey` is only for limiter keys. `FromContext` returns the exact
client address for logging and auditing. Do not silently rewrite the identity
to the prefix.

A `/64` is a heuristic: some providers delegate `/56` or `/48`. The prefix is
configuration, not a constant in the limiter.

## 5. Limiter core

### 5.1 Types

```go
package ratelimit

type Scope string

type Rule struct {
	Limit  int
	Window time.Duration
}

type Policy map[Scope]Rule

type Decision struct {
	Allowed    bool
	Scope      Scope
	Limit      int
	Remaining  int
	Window     time.Duration
	RetryAfter time.Duration
}

type Ticket struct {
	// unexported state: scope, key, cost, window start, entry
}

type Limiter interface {
	// Reserve admits or refuses one request and returns a cancellable ticket.
	Reserve(scope Scope, key string, cost int) (*Ticket, Decision)

	// Consume charges one request and discards the ticket.
	Consume(scope Scope, key string, cost int) Decision
}

func (t *Ticket) Cancel()
```

`Reserve` increments the counter before returning. There is no public
`Commit`: a reservation is committed by default. `Cancel` is for a failed
operation that should not count. A panic leaves the charge in place; that is
conservative for sign-in.

### 5.2 Sliding window

Each key has two fixed windows and a last-seen timestamp:

```text
current   requests admitted in the current window
previous  requests admitted in the previous window
overlap   1 - elapsed/window
estimate  current + int(float64(previous) * overlap)
```

`Reserve` admits when `estimate + cost <= limit`. A refused call changes
nothing. On admission it increments `current` and updates `lastSeen`.

`Remaining` is `max(0, limit - estimate - cost)` on admission and
`max(0, limit - estimate)` on refusal. It is a snapshot, not a guarantee: a
concurrent request can consume it before the response is written.

`RetryAfter` solves the piecewise inequality `estimate(t) + cost <= limit`:

```text
need := limit - cost
if current > need:
    // wait for the current window to roll, then for old current to decay
    t = windowStart + window + window*(1 - need/current)
else if previous > 0 && current+previous > need:
    // wait for previous to decay inside the current window
    t = windowStart + window*(1 - (need-current)/previous)
else:
    t = now
```

Clamp to at least 1 second and at most two windows. If `cost > limit`, the
request can never succeed; advertise one window. Integer truncation makes the
estimate slightly optimistic, so round the advertised seconds up.

`RetryAfter` is advisory. A concurrent request can consume the recovered
budget before the client retries; there is no queue and no reservation of
future capacity. The value is a lower bound on the wait, not a promise that
the retry succeeds.

### 5.3 Tickets and cancellation

A ticket records the scope, key, cost, the window start it charged, and a
pointer to the entry. `Cancel` is idempotent (`sync.Once`) and does exactly
one of:

- entry's current window equals the ticket's window: decrement `current`;
- entry's current window is the ticket's window plus one: decrement
  `previous`;
- otherwise: no-op, the charge has aged out or the entry was evicted.

Clamp every counter at zero. A ticket for an evicted entry points at the
detached entry, so cancelling it cannot touch a recreated key.

Why not committed/reserved counters: `Reserve` already increments the
admission counter, so in-flight requests are counted and cannot over-admit.
A second counter either leaves reservations uncounted (over-admission) or
duplicates the same number. A `Commit` that only flips a boolean adds API
surface without changing the math.

### 5.4 Capacity and eviction

State is sharded by scope:

```go
type shard struct {
	entries  map[string]*entry
	lastWarn time.Time
}
```

A limiter holds `map[Scope]*shard` under one mutex. The default total is
100,000 entries, split evenly across the policy's scopes; a noisy scope
exhausts only its own share. The invariant is per-scope isolation: a
`signin_account` flood cannot starve the anonymous catch-all.

Eviction only considers entries with `lastSeen` at least two windows old.
Inspect a small sample (32); if none is expired, admit the new key and log a
warning at most once per minute per scope. Existing keys are never evicted
while active: that is what prevents key cycling from resetting a budget.

A key longer than 128 bytes is replaced by `sha256:<hex>` of the key. This
bounds memory for attacker-chosen keys. `AccountKey` already hashes usernames
longer than 32 bytes; the limiter guard is a second line of defense.

The clock is injectable for tests. Production uses `time.Now`.

## 6. Policy

The policy is a `map[Scope]Rule`. A scope not in the policy is allowed; a
missing rule is not an implicit deny.

### 6.1 Catch-all

| Scope | Key | Limit | Window | Rationale |
|---|---|---|---|---|
| `anonymous` | `ip:<rate-limit-key>` | 300 | 1m | public reads, sign-in, register |
| `authenticated` | `user:<uuid>` | 600 | 1m | normal authenticated API use |

### 6.2 Authentication

| Scope | Key | Limit | Window | Rationale |
|---|---|---|---|---|
| `signin_ip` | `ip:<rate-limit-key>` | 30 | 15m | failed sign-in per IP |
| `signin_account` | `account:<canonical>` | 10 | 15m | failed sign-in per account |
| `register_ip` | `ip:<rate-limit-key>` | 10 | 1h | account creation |
| `auth_flow_ip` | `ip:<rate-limit-key>` | 60 | 1m | passkey begin/finish, device start/approve, OAuth begin/token |
| `device_start_ip` | `ip:<rate-limit-key>` | 10 | 1h | device code creation |
| `device_poll_ip` | `ip:<rate-limit-key>` | 120 | 1m | device poll |
| `oauth_user` | `user:<uuid>` | 30 | 1m | OAuth authorize for a user |
| `credential_user` | `user:<uuid>` | 20 | 1h | credential create/revoke |

### 6.3 Content

| Scope | Key | Limit | Window | Rationale |
|---|---|---|---|---|
| `upload_user` | `user:<uuid>` | 20 | 1m | multipart upload and presigned finalize |
| `write_user` | `user:<uuid>` | 60 | 1m | echo and file metadata writes |
| `webhook_user` | `user:<uuid>` | 10 | 1h | webhook test/create |

### 6.4 Optional outer ceiling

| Scope | Key | Limit | Window | Rationale |
|---|---|---|---|---|
| `preauth_ip` | `ip:<rate-limit-key>` | 1200 | 1m | caps invalid-bearer lookups |

`preauth_ip` runs before `Authenticate` and is disabled by default. It is not
a replacement for the catch-all; it is an outer ceiling for the one expensive
step that happens before the catch-all can see an identity.

### 6.5 Account key

```go
func AccountKey(username string) string {
	name := strings.ToLower(strings.TrimSpace(username))
	if len(name) <= 32 {
		return name
	}
	sum := sha256.Sum256([]byte(name))
	return "sha256:" + hex.EncodeToString(sum[:])
}
```

Key by the submitted canonical name, not by the resolved user ID. A different
key for existing and non-existing accounts would turn 429-versus-401 into an
account-existence oracle. Sign-in trims the username before the repository
lookup (`internal/service/auth.go`), and `GetByUsername` compares
`lower(username)` (`internal/repository/users.go`); the key must use the same
canonical form.

Do not validate the key with the registration regex. Login accepts surrounding
whitespace around a valid name, so `" alice "` is a valid login for `alice`.
Returning an empty key for such input would let an attacker bypass the
per-account budget with whitespace variants.

### 6.6 Budget stacking

Every request consumes the catch-all. High-risk operations add one or more
flow scopes:

- Sign-in: catch-all + `signin_ip` + `signin_account`. Reserve IP, then
  account. If the account is refused, cancel the IP ticket. On success,
  cancel both; on failure, keep both. The catch-all is never refunded: the
  request happened.
- Register: catch-all + `register_ip`. There is no account key until the
  account exists; the IP limit bounds creation.
- Upload: catch-all + `upload_user`. The 64 MiB body cap is a separate file
  policy, not a rate limit.
- Write: catch-all + `write_user`.
- Device start: catch-all + `auth_flow_ip` + `device_start_ip`. Device
  approve: authenticated catch-all + `auth_flow_ip`. Device poll: catch-all +
  `device_poll_ip` (poll is frequent and gets its own budget).
- OAuth token: anonymous catch-all + `auth_flow_ip`; authorize:
  authenticated catch-all + `oauth_user`.

A flow scope is necessarily tighter than the catch-all; otherwise it adds no
protection.

## 7. Enforcement

### 7.1 Middleware order

```go
middleware.Chain(mux,
	RequestID,
	ClientIP(trusted),
	AccessLog,
	Recover,
	OriginCheck(origin),
	PreAuth(limiter),      // optional
	Authenticate(resolver),
	RateLimit(limiter),
)
```

`ClientIP` is before `AccessLog` so logs can include the resolved address.
`PreAuth` is after `OriginCheck`: a cheap origin rejection should not consume
a budget. `RateLimit` is after `Authenticate` so it can key authenticated
requests by user.

The catch-all middleware reads `authz.From(ctx)`. If the actor is
authenticated, the key is `user:<uuid>` and the scope is `authenticated`;
otherwise the key is `ip:<rate-limit-key>` and the scope is `anonymous`.
`Authenticate` always stores an actor, so the context lookup is not optional
in normal requests.

### 7.2 Skip rules

The catch-all and `PreAuth` skip:

- `/healthz`, `/readyz`, `/metrics` (if added);
- `OPTIONS`;
- `GET` and `HEAD` on `/files/{id}/content`;
- static assets once the web server serves them;
- `/favicon.ico` and `/robots.txt`.

Do not skip `/api/v1/auth/*`, `/oauth/*`, uploads, writes, or unknown paths.
An unknown path is cheap to reject, but counting it prevents a 404 flood from
becoming free.

### 7.3 PreAuth

When enabled, `PreAuth` runs before `Authenticate`, keys by IP only, costs 1,
and uses `preauth_ip`. It caps the SQLite lookup that an invalid bearer
triggers in `internal/authn/resolver.go`. It does not know the user and must
not try to.

`Authenticate` downgrades an invalid or missing credential to anonymous and
continues (`internal/middleware/authenticate.go`); it does not return early.
The catch-all therefore runs even for invalid bearer requests. `PreAuth` is
still useful because the lookup happens before the catch-all, but the claim
that "authentication bypasses rate limiting" is false for this codebase.

### 7.4 Per-flow helpers

Handlers call a small helper that returns the 429 error:

```go
func Throttle(ctx context.Context, l ratelimit.Limiter, scope ratelimit.Scope, key string) error {
	d := l.Consume(scope, key, 1)
	if d.Allowed {
		return nil
	}
	return apierror.RateLimited(d)
}
```

Sign-in uses `Reserve` instead of `Consume` because it needs the ticket:

```go
ipTicket, ipDecision := limiter.Reserve(ScopeSigninIP, ipKey, 1)
if !ipDecision.Allowed {
	return apierror.RateLimited(ipDecision)
}
acctTicket, acctDecision := limiter.Reserve(ScopeSigninAccount, acctKey, 1)
if !acctDecision.Allowed {
	ipTicket.Cancel()
	return apierror.RateLimited(acctDecision)
}
ok := verifyPassword(...)
if ok {
	ipTicket.Cancel()
	acctTicket.Cancel()
}
```

The real code must also handle a storage error: a 503 is not a failed
credential, so it should cancel both tickets rather than count as a failed
sign-in. Only a wrong password or an inactive account counts.

## 8. Error contract

A denial is `codes.ResourceExhausted`, which the gateway maps to HTTP 429
(`errors.md`). The error carries:

- `ErrorInfo{Reason: "RATE_LIMITED", Domain: "ech0.api", Metadata: {...}}`;
- `RetryInfo{RetryDelay: retryAfter}` when the delay is positive;
- the `Retry-After` header, in whole seconds, minimum 1, written by
  `internal/apierror/handler.go`.

Metadata keys:

| Key | Value |
|---|---|
| `scope` | policy scope, for example `signin_account` |
| `retry_after_seconds` | integer seconds |
| `limit` | rule limit |
| `window_seconds` | rule window |
| `remaining` | snapshot remaining |

Add one constructor to `internal/apierror`:

```go
func RateLimited(retryAfter time.Duration, metadata map[string]string) *Error
```

It hardcodes `ReasonRateLimited` and delegates to the existing
`ResourceExhausted` path with metadata. Do not import `internal/ratelimit`
from `internal/apierror`; pass primitives.

v1 emits only `Retry-After`. Do not emit `RateLimit` or `RateLimit-Policy`.
If they are added later, follow
draft-ietf-httpapi-ratelimit-headers-12:

```text
RateLimit-Policy: "<scope>";q=<limit>;w=<window-seconds>
RateLimit: "<scope>";a=<remaining>;w=<effective-window-seconds>
```

`a` and `w` need a precise definition for a sliding window. A header that is
syntactically valid but semantically wrong is worse than no header.

RFC 9457 `problem+json` is not used; the API contract is `google.rpc.Status`.
RFC 6585 is the 429 reference.

## 9. Configuration

```go
type Config struct {
	RateLimit RateLimitConfig `envPrefix:"ECH0_RATELIMIT_"`
}

type RateLimitConfig struct {
	Enabled      bool `env:"ENABLED" envDefault:"true"`
	Capacity     int  `env:"CAPACITY" envDefault:"100000"`
	IPv6Prefix   int  `env:"IPV6_PREFIX" envDefault:"64"`
	MaxKeyBytes  int  `env:"MAX_KEY_BYTES" envDefault:"128"`
	PreAuth      bool `env:"PREAUTH" envDefault:"false"`
	PreAuthLimit int  `env:"PREAUTH_LIMIT" envDefault:"1200"`
}

type HTTPConfig struct {
	Host           string   `env:"HOST" envDefault:"0.0.0.0"`
	Port           string   `env:"PORT" envDefault:"6277"`
	TrustedProxies []string `env:"TRUSTED_PROXIES" envSeparator:"," envDefault:"private"`
}
```

Validation:

- `Capacity > 0`; `IPv6Prefix` in 1..128; `MaxKeyBytes >= 16`;
  `PreAuthLimit > 0`.
- `TrustedProxies` is parsed when the server is constructed; an invalid entry
  returns an error and the process exits.
- `Enabled=false` constructs a no-op limiter. Handlers do not branch on the
  flag.
- No per-scope environment knobs in v1. Policy is code; deployments that need
  different numbers get a release or a future policy file.

## 10. Observability

- `slog` warnings for capacity fail-open.
- `Stats()` reports the live key count per scope, for a debug endpoint or
  `expvar`; allowed/denied/refunded counters are a later increment.
- No Prometheus dependency in v1. If the project adds a metrics stack, export
  the same counters; do not grow a second one here.
- A denial is a normal 429. Do not log raw IPs or usernames at info level.

## 11. Failure modes

| Failure | Behavior | Why |
|---|---|---|
| Limiter disabled | all requests allowed | explicit config |
| Capacity full, no expired entry | new key allowed, warning | availability; existing keys still limited |
| Clock jumps backward | windows clamp, no negative durations | monotonic clock |
| Clock jumps forward | windows roll, old entries expire | expected |
| Key longer than 128 bytes | SHA-256 key | bounded memory |
| Invalid trusted CIDR | startup error | fail fast |
| Missing or malformed XFF | peer is client | do not trust a partial chain |
| Panic after `Reserve` | charge remains | conservative, no leak |
| Restart | budgets reset | accepted single-node tradeoff |
| Multi-instance | each process limits independently | out of scope; Redis later |

## 12. Tests

Use a deterministic clock and table-driven cases.

Window math:

- boundaries at 0, `window-1ns`, `window`, `window+1ns`;
- previous overlap 0, 0.5, 1;
- `cost > limit`;
- `Remaining` never negative;
- `RetryAfter` never earlier than the computed recovery for a quiescent
  limiter.

Tickets:

- cancel in the same window;
- cancel after one roll (decrements `previous`);
- cancel after two rolls (no-op);
- double cancel;
- entry evicted and recreated (old ticket points at a detached entry);
- concurrent reserve/cancel under `-race`.

Capacity:

- fill a shard;
- active entry is not evicted;
- expired entry is evicted;
- fail-open applies only to a new key;
- an existing key stays limited.

Client identity:

- no XFF;
- trusted single proxy;
- trusted chain;
- untrusted peer spoofing;
- right-to-left walk;
- empty or malformed XFF;
- `X-Real-IP` fallback;
- IPv4-mapped IPv6;
- IPv6 `/64` aggregation;
- invalid CIDR startup error.

HTTP:

- anonymous versus authenticated key;
- skip paths;
- 429 body is `google.rpc.Status`;
- `Retry-After` is at least 1;
- `RetryInfo` and `ErrorInfo` metadata.

Sign-in:

- failure charges both scopes;
- success refunds both;
- account denial refunds IP;
- storage error refunds both;
- concurrent attempts cannot share the last unit.

Other:

- upload still returns 413 at 64 MiB; rate limiting is separate;
- disabled mode is a no-op;
- invalid policy values fail construction.

Run `go test -race ./internal/ratelimit ./internal/clientip ./internal/middleware`.

## 13. Alternatives considered

| Option | Why not |
|---|---|
| `golang.org/x/time/rate` alone | token bucket returns reservations, not `(scope, key, cost)`; failure-only counting needs refund; no policy table or client identity |
| `ulule/limiter` | fixed window plus a store; still need per-flow keys, error shape, and trusted proxies; the default IP key is a spoofing trap |
| `tollbooth` | HTTP middleware with explicit IP lookup, but no account budget or per-flow error contract |
| Redis / `redis_rate` | network round trip per request and a new operational dependency for a single-node SQLite deployment |
| Edge-only (nginx/Cloudflare) | cannot see users, cannot count sign-in failures, cannot refund on success |
| Account lockout | an attacker can lock a known account by name; denial of service |
| Sliding log | exact but unbounded memory per key; overkill |
| Active-entry eviction at capacity | resets an attacker's budget; worse than fail-open |

## 14. Decisions

- **No `Commit` state machine.** `Reserve` increments immediately; `Cancel`
  is idempotent and window-bound. A separate committed/reserved counter
  either over-admits or duplicates state.
- **No active-entry eviction.** Only expired entries are evicted. Fail-open
  affects new keys only; existing budgets survive.
- **Account key is `lower(trim)`, not regex-validated.** Login accepts
  surrounding whitespace; regex-gating the key would let `" alice "` bypass
  the account budget.
- **No `RateLimit` headers in v1.** Only `Retry-After`. Draft-12 `a`/`w`
  needs a precise sliding-window definition.
- **PreAuth is optional.** It caps invalid-bearer lookups but is not the
  primary limiter; 600/min is too low for NAT, 1200/min is the starting point.
- **Per-scope shards.** One scope's key cardinality cannot starve another.
- **No Prometheus in v1.** `slog` plus `expvar`/`Stats()`; add the metrics
  stack separately.
- **Trusted proxies are explicit in production.** `private` is a default,
  not a discovery mechanism; public CDN/LB CIDRs must be listed.

## 15. Implementation map

| Path | Change |
|---|---|
| `internal/ratelimit/ratelimit.go` | types, policy, sliding window, shards, tickets |
| `internal/ratelimit/ratelimit_test.go` | window, cancel, capacity, account-key tests |
| `internal/clientip/clientip.go` | parse, middleware, context, `RateKey` |
| `internal/clientip/clientip_test.go` | XFF, IPv6, trusted, fallback tests |
| `internal/middleware/ratelimit.go` | catch-all and PreAuth middleware, skip rules |
| `internal/middleware/ratelimit_test.go` | anonymous keying, skip rules, PreAuth |
| `internal/server/router.go` | chain order and `RateLimitOptions` |
| `internal/config/config.go` | `RateLimitConfig`, `HTTPConfig.TrustedProxies`, validation |
| `internal/apierror/apierror.go` | `RateLimited` metadata constructor |
| `internal/server/auth/*.go` | sign-in, register, device, OAuth, credential budget |
| `internal/server/files/*.go` | upload and content-upload budget |
| `internal/handler/*.go` | write and webhook budgets |
| `internal/app/*.go` | construct and inject the limiter and client IP |

Order:

1. `clientip` plus tests; no behavior change until wired.
2. `ratelimit` core plus tests.
3. `apierror` constructor.
4. Global middleware and router wiring; measure.
5. Sign-in and register per-flow; refund tests.
6. Device, OAuth, upload, write, webhook.
7. Optional PreAuth.
8. Config, docs, and a load check.

## 16. Open questions

- Is 300/min anonymous enough for a page that polls several JSON endpoints?
  Media GET is skipped; measure before changing the number.
- Should authenticated requests also consume an IP budget for high-risk
  flows? Start with sign-in and register only; a blanket IP dimension
  penalizes NAT.
- Is 1200/min PreAuth enough for a shared egress? Measure the false-positive
  rate before enabling it.
- Does the web server serve static assets in-process? If yes, add the prefix
  to the skip list explicitly.
- Will Ech0 ever run multiple instances against one database? If yes, move
  the `Limiter` interface to Redis; callers do not change.
