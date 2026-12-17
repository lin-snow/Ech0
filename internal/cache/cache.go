// Package cache provides a typed, in-process read cache: a bounded LRU, a
// lazy TTL, singleflight loads, and generation invalidation. It knows nothing
// about entities, repositories, or SQL; callers own keys and invalidation.
package cache

import (
	"container/list"
	"context"
	"fmt"
	"math"
	"math/rand/v2"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"golang.org/x/sync/singleflight"
)

const (
	defaultMaxEntries = 1024
	defaultTTL        = time.Minute
	defaultJitter     = 0.125
)

// Options configures one cache instance. One TTL per instance; a different
// TTL needs a different cache.
type Options struct {
	MaxEntries int           // 0 => 1024
	TTL        time.Duration // 0 => 1m
	Jitter     float64       // <0 disables; 0 => 0.125; positive adds up to Jitter*TTL
	Name       string        // optional label for logs and tests
	Now        func() time.Time
	Rand       func() float64 // nil => math/rand/v2.Float64
}

// Stats is a debug snapshot. It is not a metrics contract.
type Stats struct {
	Name                        string
	Hits, Misses, Loads, Errors uint64
	Evictions                   uint64
	Entries                     int
}

// Cache is a typed cache safe for concurrent use. It must not be copied after
// first use.
type Cache[T any] struct {
	mu         sync.Mutex
	items      map[string]*list.Element
	lru        list.List
	maxEntries int
	ttl        time.Duration
	jitter     float64
	name       string
	now        func() time.Time
	rand       func() float64

	group singleflight.Group
	gen   atomic.Uint64

	hits      atomic.Uint64
	misses    atomic.Uint64
	loads     atomic.Uint64
	errors    atomic.Uint64
	evictions atomic.Uint64
}

type entry[T any] struct {
	key       string
	value     T
	expiresAt time.Time
}

// loadResult carries the loader's typed result through singleflight, which
// works in any. It preserves a typed nil value and the loader error.
type loadResult[T any] struct {
	value T
	err   error
}

// New returns an empty cache. Zero options select 1024 entries, a one-minute
// TTL, and 12.5% positive jitter. A negative Jitter disables jitter.
func New[T any](opts Options) *Cache[T] {
	if opts.MaxEntries <= 0 {
		opts.MaxEntries = defaultMaxEntries
	}
	if opts.TTL <= 0 {
		opts.TTL = defaultTTL
	}
	switch {
	case math.IsNaN(opts.Jitter) || opts.Jitter < 0:
		opts.Jitter = 0
	case opts.Jitter == 0:
		opts.Jitter = defaultJitter
	}
	if opts.Now == nil {
		opts.Now = time.Now
	}
	if opts.Rand == nil {
		opts.Rand = rand.Float64
	}
	return &Cache[T]{
		items:      make(map[string]*list.Element),
		maxEntries: opts.MaxEntries,
		ttl:        opts.TTL,
		jitter:     opts.Jitter,
		name:       opts.Name,
		now:        opts.Now,
		rand:       opts.Rand,
	}
}

// Key builds a length-prefixed key from the current generation and parts.
// The generation is read once. Callers use the returned key for the operation
// they are about to perform; it must not be cached across Invalidate.
func (c *Cache[T]) Key(parts ...string) string {
	gen := c.gen.Load()
	var b strings.Builder
	b.Grow(24)
	writeKeyPart(&b, strconv.FormatUint(gen, 10))
	for _, part := range parts {
		b.WriteByte(':')
		writeKeyPart(&b, part)
	}
	return b.String()
}

// Get returns a value and whether it was present and unexpired. The returned
// value is a shallow copy: slices, maps, and pointers still refer to the
// cached value. Domain caches must clone them, or cache a DTO without mutable
// reference fields.
func (c *Cache[T]) Get(key string) (T, bool) {
	now := c.now()
	c.mu.Lock()
	el, ok := c.items[key]
	if !ok {
		c.mu.Unlock()
		c.misses.Add(1)
		var zero T
		return zero, false
	}
	item := el.Value.(*entry[T])
	if !now.Before(item.expiresAt) {
		c.removeLocked(el)
		c.mu.Unlock()
		c.misses.Add(1)
		var zero T
		return zero, false
	}
	c.lru.MoveToFront(el)
	value := item.value
	c.mu.Unlock()
	c.hits.Add(1)
	return value, true
}

// Set stores a value and takes ownership of it. Mutating a slice, map, or
// pointer after Set mutates the cached value; callers must hand over a value
// they will not change.
func (c *Cache[T]) Set(key string, value T) {
	now := c.now()
	expiresAt := c.expiry(now)

	c.mu.Lock()
	defer c.mu.Unlock()
	if el, ok := c.items[key]; ok {
		item := el.Value.(*entry[T])
		item.value = value
		item.expiresAt = expiresAt
		c.lru.MoveToFront(el)
		return
	}
	el := c.lru.PushFront(&entry[T]{key: key, value: value, expiresAt: expiresAt})
	c.items[key] = el
	for c.lru.Len() > c.maxEntries {
		back := c.lru.Back()
		if back == nil {
			break
		}
		c.removeLocked(back)
		c.evictions.Add(1)
	}
}

// GetOrLoad returns the cached value or runs load once for concurrent misses
// on the same key. The leader's context governs the load; a waiter that
// cancels does not stop it. A loader error is returned and not cached; a panic
// is recovered and returned as an error. The loader must not call GetOrLoad
// for the same key.
func (c *Cache[T]) GetOrLoad(ctx context.Context, key string, load func(context.Context) (T, error)) (T, error) {
	if value, ok := c.Get(key); ok {
		return value, nil
	}

	result, err, _ := c.group.Do(key, func() (any, error) {
		// The initial Get already counted the miss. This recheck closes the
		// gap between that miss and this leader; it is not a second lookup
		// from the caller's point of view, so it does not move the counters.
		if value, ok := c.peek(key); ok {
			return loadResult[T]{value: value}, nil
		}
		value, err := c.load(ctx, key, load)
		return loadResult[T]{value: value, err: err}, nil
	})
	if err != nil {
		var zero T
		return zero, err
	}
	res, ok := result.(loadResult[T])
	if !ok {
		var zero T
		return zero, fmt.Errorf("cache: unexpected singleflight result %T", result)
	}
	return res.value, res.err
}

// Invalidate advances the generation. It does not walk or clear the map: a
// caller that already holds an old key can still read it, but every key built
// by Key after this call is new and misses. Old entries leave by LRU or TTL.
func (c *Cache[T]) Invalidate() {
	c.gen.Add(1)
}

// Delete removes key and reports whether an entry was removed. It is intended
// for a small cache with a stable key space. A key built by Key is tied to the
// generation; after Invalidate, Delete with that key may remove an entry that
// no new reader can reach, so use a stable key for per-key deletion.
func (c *Cache[T]) Delete(key string) bool {
	c.mu.Lock()
	defer c.mu.Unlock()
	el, ok := c.items[key]
	if !ok {
		return false
	}
	c.removeLocked(el)
	return true
}

// DeletePrefix removes every entry whose key starts with prefix and reports how
// many were removed. It walks the map, so use it only for a bounded key space
// (for example, one user's entries after a purge).
func (c *Cache[T]) DeletePrefix(prefix string) int {
	c.mu.Lock()
	defer c.mu.Unlock()
	removed := 0
	for key, el := range c.items {
		if strings.HasPrefix(key, prefix) {
			c.removeLocked(el)
			removed++
		}
	}
	return removed
}

// Name returns the label supplied in Options.
func (c *Cache[T]) Name() string {
	return c.name
}

// Stats returns counters and the current map size. Entries are removed
// lazily, so Entries can include values that a Get would drop.
func (c *Cache[T]) Stats() Stats {
	c.mu.Lock()
	entries := len(c.items)
	c.mu.Unlock()
	return Stats{
		Name:      c.name,
		Hits:      c.hits.Load(),
		Misses:    c.misses.Load(),
		Loads:     c.loads.Load(),
		Errors:    c.errors.Load(),
		Evictions: c.evictions.Load(),
		Entries:   entries,
	}
}

// peek is Get without counters or caller-visible semantics; it is the
// leader's recheck under singleflight.
func (c *Cache[T]) peek(key string) (T, bool) {
	now := c.now()
	c.mu.Lock()
	defer c.mu.Unlock()
	el, ok := c.items[key]
	if !ok {
		var zero T
		return zero, false
	}
	item := el.Value.(*entry[T])
	if !now.Before(item.expiresAt) {
		c.removeLocked(el)
		var zero T
		return zero, false
	}
	c.lru.MoveToFront(el)
	return item.value, true
}

func (c *Cache[T]) load(ctx context.Context, key string, load func(context.Context) (T, error)) (value T, err error) {
	c.loads.Add(1)
	defer func() {
		if recovered := recover(); recovered != nil {
			c.errors.Add(1)
			var zero T
			value = zero
			err = fmt.Errorf("cache: load panic: %v", recovered)
		}
	}()

	value, err = load(ctx)
	if err != nil {
		c.errors.Add(1)
		var zero T
		return zero, err
	}
	c.Set(key, value)
	return value, nil
}

func (c *Cache[T]) expiry(now time.Time) time.Time {
	if c.jitter <= 0 {
		return now.Add(c.ttl)
	}
	r := c.rand()
	switch {
	case math.IsNaN(r) || r <= 0:
		r = 0
	case r >= 1:
		r = 1
	}
	return now.Add(c.ttl + time.Duration(float64(c.ttl)*c.jitter*r))
}

func (c *Cache[T]) removeLocked(el *list.Element) {
	item := el.Value.(*entry[T])
	delete(c.items, item.key)
	c.lru.Remove(el)
}

func writeKeyPart(b *strings.Builder, part string) {
	b.WriteString(strconv.Itoa(len(part)))
	b.WriteByte(':')
	b.WriteString(part)
}
