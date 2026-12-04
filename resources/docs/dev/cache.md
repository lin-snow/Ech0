# Cache

Status: proposed. No cache package exists yet.

Scope: in-process read cache for SQLite-backed aggregates on a single
instance. Out of scope: distributed cache, durable cache, write-behind, and
caching inside a database transaction.

## 1. Principles

- A cache is not a layer over every repository. A service opts in per read
  path, after the path is measured.
- The service owns the key and the invalidation rule. `internal/cache` owns
  only the mechanics.
- Cache immutable values. A caller must never be able to mutate a cached
  value through a returned slice, map, or pointer. Treat slices and maps in a
  cached value as read-only; prefer a dedicated core DTO with copied slices
  over sharing an entity that callers may sort or append to.
- Invalidate after commit, never inside a transaction.
- TTL is a safety net, not correctness. Correctness comes from an explicit
  invalidation or a new key generation.
- Entry count is bounded by construction. Value size is bounded by domain
  input limits (page size, content length, attachment count), not by the
  cache. No cache is added without a measured p95 or database-wait win.

## 2. Two cache shapes

| Shape | Use when | Invalidation | Existing example |
|---|---|---|---|
| Snapshot | Small, closed set; reads dominate; writes are rare | Publish a newer revision | `internal/setting` |
| Versioned read cache | Open set; reads are frequent; writes are rare | Bump a generation counter | Users, echo pages, file metadata |

Settings already use the snapshot shape: `setting.Store` holds an immutable
map, publication is monotonic per group, and there is no TTL. Do not wrap it
in a second cache. See `settings.md`.

The versioned read cache is the only new primitive.

## 3. Primitive

```go
package cache

type Options struct {
	MaxEntries int           // 0 => 1024
	TTL        time.Duration // 0 => 1m
	Jitter     float64       // <0 disables; 0 => 0.125; positive adds up to Jitter*TTL
	Now        func() time.Time
	Rand       func() float64 // nil => math/rand/v2.Float64
}

type Cache[T any] struct { /* ... */ }

type Stats struct {
	Hits, Misses, Loads, Errors uint64
	Entries                     int
}

func New[T any](opts Options) *Cache[T]

// Key embeds the current generation. After Invalidate, every old key is
// unreachable without deleting or tracking anything.
func (c *Cache[T]) Key(parts ...string) string

func (c *Cache[T]) Get(key string) (T, bool)
func (c *Cache[T]) Set(key string, value T)
func (c *Cache[T]) GetOrLoad(ctx context.Context, key string, load func(context.Context) (T, error)) (T, error)
func (c *Cache[T]) Invalidate()
func (c *Cache[T]) Stats() Stats
```

Implementation rules:

- Store entries in a `map[string]*list.Element` plus `container/list` for
  LRU order. `Get` moves an entry to the front; `Set` evicts from the back.
  `len(items) <= MaxEntries` is an invariant.
- Expire lazily on `Get` and on eviction. There is no background janitor, so
  there is no `Close` and no goroutine to leak.
- `gen` is an `atomic.Uint64`. `Key` reads it once; `Invalidate` increments
  it. `GetOrLoad` uses the exact key it was given and never recomputes it
  inside the loader; `Set` writes only that exact key.
- Add positive-only jitter: expiry is in `[TTL, TTL*(1+Jitter)]`. This avoids
  synchronised expiry of different keys; singleflight only coalesces the same
  key.
- `GetOrLoad` checks the cache, coalesces misses with
  `singleflight.Group` keyed by the exact cache key (including generation),
  and checks again inside the loader. A loader error is returned and never
  cached. A panic in the loader is recovered and returned as an error.
- The primitive does not clone. `Set` takes ownership of the value; `Get`
  returns a shallow copy of `T`. The domain cache must clone slices, maps, and
  pointers on the way in and out, or use a DTO with no mutable reference
  fields.
- One TTL per `Cache` instance. A different TTL needs a different instance;
  there is no per-entry TTL.
- The leader's context governs the load. A waiter that cancels does not stop
  the leader; this is the singleflight trade-off and is part of the contract.
- The key is length-prefixed, not plain concatenation, so `a` + `b:c` and
  `a:b` + `c` cannot collide:

```go
func joinKey(parts []string) string {
	var b strings.Builder
	for i, p := range parts {
		if i > 0 {
			b.WriteByte(':')
		}
		b.WriteString(strconv.Itoa(len(p)))
		b.WriteByte(':')
		b.WriteString(p)
	}
	return b.String()
}
```

No `Backend` interface, no `any` values, no cost model, and no tag index.

## 4. Placement

- `internal/cache` is stdlib-only and does not import `entity`, `repository`,
  or `service`.
- A service owns its cache fields, key builders, and invalidation calls:

```go
type EchoService struct {
	repo  *repository.Echo
	cache *echoCache
}

type echoCache struct {
	pages *cache.Cache[EchoPageCore]
	byID  *cache.Cache[EchoCore]
}
```

- Repositories stay raw SQL and transaction-friendly. They never import
  `internal/cache`.
- `internal/app` constructs the caches and injects them into services, next
  to the repository and storage dependencies.

If a cache key or invalidation rule lives in a repository, the abstraction is
already wrong.

## 5. Invalidation

Every successful write bumps the generation of every cache it can affect:

```go
err := s.tx.WithinTx(ctx, func(tx *sql.Tx) error {
	return s.repo.Insert(ctx, tx, echo)
})
if err != nil {
	return err
}
s.cache.pages.Invalidate()
s.cache.byID.Invalidate()
```

Generations are preferred over key trackers:

- The cache does not need to know which keys exist. This works after a restart
  and from any goroutine.
- A load that races with a write stores its result under the old generation.
  It cannot poison the new generation.
- A request that captured a key before `Invalidate` may still observe the old
  value. Generation invalidation makes keys fresh for requests that call
  `Key` after the invalidation; it is not linearizability for in-flight
  requests.
- There is no `Delete`-versus-load window in v1.

The cost is that one write makes the whole cache cold. Old-generation entries
remain until LRU or TTL evicts them; `MaxEntries` bounds the number of entries,
and the domain input limits above bound their size. If a domain writes so often
that its hit rate collapses, it is not a cache candidate; measure before
adding one. Exact per-key deletion can be added later only with a per-key
version, not with a key tracker.

Do not cache inside a transaction. Do not introduce a `HasTx(ctx)` check in
the cache. The service decides when a committed value becomes visible.

## 6. Transactions and SQLite

`internal/db/db.go` sets `SetMaxOpenConns(1)`. A transaction holds the only
connection. Any repository or cache-miss query that opens another connection
while the transaction is open waits for that connection and can time out.

Rules:

- Read the cache before opening a transaction.
- Inside a transaction, pass `*sql.Tx` to repository methods. Do not call
  service methods that may open a second connection.
- Populate the cache only from a read that is not part of a write
  transaction.
- `WithinTx` returns nil only after `Commit` returns nil. If the commit fails,
  do not invalidate; the database is unchanged.
- Invalidate after `Commit` and before the service returns success, not before
  the write and not between a write and its commit.
- A concurrent reader can still hit an old entry between `Commit` and
  `Invalidate`. This cache-aside window is accepted; closing it needs a reader
  lock or a version check on every read.

The old `ReadThroughUnlessTx` pattern is not needed and must not be reintroduced.

## 7. Keys

A key contains every input that can change the result, the authorization
scope, and the generation:

```go
func (c *echoCache) pageKey(page, size int, scope Scope, viewer uuid.UUID, search string) string {
	return c.pages.Key(
		"page",
		strconv.Itoa(page),
		strconv.Itoa(size),
		scope.Tag(viewer), // public | all | owner:<uuid>
		normalizeSearch(search),
	)
}
```

Rules:

- Owner-visible data includes the viewer ID in the key. A boolean
  `authenticated` flag is not enough: two users must never share an owner key.
- Normalize search with `TrimSpace` and `ToLower`.
- Cache only `search == ""` in v1. Search result sets are high-cardinality and
  are better left uncached until there is evidence; no search hashing is
  implemented yet.
- Include a schema or payload version when the cached shape changes, so a
  deploy does not read values encoded by the previous binary.
- Never build a key from a raw URL, a `fmt.Sprintf("%v", ...)` of a struct, or
  a concatenation without escaping.

## 8. Read-model boundary

Cache the aggregate core, not the viewer-specific projection:

| Cached | Hydrated per request |
|---|---|
| Echo content, layout, visibility, timestamps | Author name and avatar |
| Attachment IDs and tags | Attachment display name and URL |
| User ID and display profile | Per-viewer permissions |
| | Reactions and reaction counts |

This gives each cache one owner and one writer:

- Echo write -> invalidate the echo cache.
- User profile write -> invalidate the user cache; echo pages stay valid.
- File rename or finalize -> invalidate the file cache; echo cores stay valid.
- Reaction write -> invalidate only the reaction cache, if one exists.

Hydrate by batching IDs (`WHERE id IN (...)`), not by one query per row. The
user and file caches absorb repeated hydration lookups.

If hydration is measured to be too expensive, the fallback is to cache the
full page and have every related writer bump the echo generation. That is a
deliberate coupling; do not start there.

## 9. First candidates

| Read | Key | TTL | Max entries | Invalidated by |
|---|---|---|---|---|
| User display profile by ID | `user:<id>` | 30s | 1024 | Any user write |
| Echo page core | `echo-page:<page>:<size>:<scope>:<search>` | 60s | 256 | Any echo write |
| File metadata (display) | `file:<id>` | 5m | 1024 | Finalize, rename, tombstone, visibility |

The user value is a display DTO; role and status are not in it.

Settings and `app_kv` are not candidates:

- `settings` already reads from the in-memory snapshot.
- `app_kv` is durable TTL state. Reading it through SQLite would add I/O and
  lose the point of a cache.

Do not use these caches for authorization. A user cache holds display
profile fields, not role or status decisions; a disabled user must be rejected
by reading the authoritative row. File visibility checks likewise read the
authoritative row. Cache invalidation is not an authorization mechanism, and a
missed invalidation must never grant access. The cache is a display
optimization, not an access-control layer.

## 10. Non-goals

- A `Backend` interface or Redis. Add cross-process invalidation only when a
  second process exists.
- Ristretto, otter, or another admission-policy cache. The key space is small
  and skewed; a map plus LRU is predictable and enough.
- Tag or pattern invalidation. A generation covers "invalidate this domain".
- Write-behind. SQLite is the source of truth; the cache is read-only.
- A per-entry byte cost model. `MaxEntries` bounds entries; domain input
  limits bound value size.
- A metrics or observability stack. `Stats()` is a debug snapshot for tests
  and local diagnosis; wire it to an existing endpoint only if one exists.
- Caching errors, partial values, or transaction-local reads.
- Negative caching by default. If a miss is expensive, add a separate
  short-TTL entry deliberately.

## 11. Tests

- Fake clock: TTL expiry, LRU eviction order, `MaxEntries` bound, jitter
  bounds.
- Singleflight: N concurrent misses call the loader once; different
  generations do not share a loader.
- Generation: `Invalidate` makes old keys miss; an in-flight load can only
  populate the old generation; a key captured before `Invalidate` may still
  return the old value.
- Errors: a loader error is returned and not cached; a panic becomes an
  error and the next call recovers.
- Stats: hit, miss, load, and error counters move as expected.
- Clone: mutating a returned slice does not change the cached value.
- Transactions: a failed commit does not invalidate; a successful commit
  invalidates before the service returns.
- Concurrency: run with `-race`, plus controlled interleavings for
  Key/Invalidate/GetOrLoad. The race detector is necessary, not sufficient.
- Domain: echo write is visible on the next read; public and owner keys
  differ; user disable invalidates; file rename invalidates file metadata.
- Benchmarks: hit path allocation-free; compare core-only, hydration, and
  full-page p95, plus database wait, with and without the cache.

Acceptance is a measured p95 or database-wait improvement. If the benchmark
does not show one, delete the cache.

## 12. Decisions

| # | Decision | Reversibility |
|---|---|---|
| D1 | In-process cache only; no Redis or `Backend` abstraction until multi-instance. | cheap |
| D2 | One typed `Cache[T]`; no `any` values. | cheap |
| D3 | Generation invalidation; no global key tracker. | cheap |
| D4 | Services own keys and invalidation; repositories stay cache-free. | cheap |
| D5 | Cache aggregate cores; hydrate viewer-specific projections. | medium |
| D6 | Per-domain TTL and `MaxEntries`; no global cache configuration. | cheap |
| D7 | One TTL per cache instance; no per-entry TTL. | cheap |
| D8 | The primitive does not clone; domain caches own clone policy. | cheap |
| D9 | Authorization and visibility read authoritative rows, never the cache. | cheap |
