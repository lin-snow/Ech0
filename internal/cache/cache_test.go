package cache_test

import (
	"context"
	"errors"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/lin-snow/ech0/internal/cache"
)

type fakeClock struct {
	mu  sync.Mutex
	now time.Time
}

func newFakeClock() *fakeClock {
	return &fakeClock{now: time.Unix(0, 0).UTC()}
}

func (c *fakeClock) Now() time.Time {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.now
}

func (c *fakeClock) Advance(d time.Duration) {
	c.mu.Lock()
	c.now = c.now.Add(d)
	c.mu.Unlock()
}

func newCache[T any](clock *fakeClock, opts cache.Options) *cache.Cache[T] {
	opts.Now = clock.Now
	if opts.Rand == nil {
		opts.Rand = func() float64 { return 0 }
	}
	return cache.New[T](opts)
}

func TestTTLAndJitter(t *testing.T) {
	const ttl = 100 * time.Second
	tests := []struct {
		name    string
		jitter  float64
		random  float64
		expires time.Duration
	}{
		{name: "disabled", jitter: -1, random: 0, expires: ttl},
		{name: "explicit", jitter: 0.2, random: 0.5, expires: 110 * time.Second},
		{name: "default", jitter: 0, random: 1, expires: 112500 * time.Millisecond},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			clock := newFakeClock()
			c := newCache[string](clock, cache.Options{
				TTL:    ttl,
				Jitter: tt.jitter,
				Rand:   func() float64 { return tt.random },
			})
			c.Set("k", "v")

			clock.Advance(tt.expires - time.Nanosecond)
			if got, ok := c.Get("k"); !ok || got != "v" {
				t.Fatalf("before expiry = %q, %v; want v, true", got, ok)
			}

			clock.Advance(time.Nanosecond)
			if _, ok := c.Get("k"); ok {
				t.Fatal("entry survived its expiry")
			}
			if got := c.Stats(); got.Hits != 1 || got.Misses != 1 || got.Entries != 0 {
				t.Fatalf("stats = %+v", got)
			}
		})
	}
}

func TestLRUEviction(t *testing.T) {
	c := newCache[string](newFakeClock(), cache.Options{
		MaxEntries: 2,
		TTL:        time.Hour,
		Jitter:     -1,
	})
	c.Set("a", "a")
	c.Set("b", "b")
	if _, ok := c.Get("a"); !ok {
		t.Fatal("a missing before eviction")
	}

	c.Set("c", "c")
	if _, ok := c.Get("b"); ok {
		t.Fatal("least recently used entry survived")
	}
	if _, ok := c.Get("a"); !ok {
		t.Fatal("recently used entry was evicted")
	}
	if _, ok := c.Get("c"); !ok {
		t.Fatal("new entry missing")
	}
	if got := c.Stats().Entries; got != 2 {
		t.Fatalf("entries = %d, want 2", got)
	}
}

func TestDefaults(t *testing.T) {
	clock := newFakeClock()
	c := newCache[int](clock, cache.Options{})
	for i := range 1025 {
		c.Set(strconv.Itoa(i), i)
	}
	if got := c.Stats().Entries; got != 1024 {
		t.Fatalf("entries = %d, want 1024", got)
	}
	if _, ok := c.Get("0"); ok {
		t.Fatal("oldest entry survived the default bound")
	}
	if got, ok := c.Get("1024"); !ok || got != 1024 {
		t.Fatalf("newest entry = %d, %v", got, ok)
	}

	clock.Advance(time.Minute)
	if _, ok := c.Get("1024"); ok {
		t.Fatal("default TTL did not expire")
	}
}

func TestZeroOptions(t *testing.T) {
	c := cache.New[int](cache.Options{})
	c.Set("k", 1)
	if got, ok := c.Get("k"); !ok || got != 1 {
		t.Fatalf("get = %d, %v", got, ok)
	}
}

func TestKeyIsLengthPrefixed(t *testing.T) {
	c := newCache[string](newFakeClock(), cache.Options{})
	if a, b := c.Key("a", "b:c"), c.Key("a:b", "c"); a == b {
		t.Fatalf("ambiguous keys: %q", a)
	}
	if a, b := c.Key(), c.Key(""); a == b {
		t.Fatalf("empty parts collided: %q", a)
	}
}

func TestInvalidateChangesKeys(t *testing.T) {
	clock := newFakeClock()
	c := newCache[string](clock, cache.Options{TTL: time.Hour, Jitter: -1})
	oldKey := c.Key("echo", "1")
	c.Set(oldKey, "old")
	if got, ok := c.Get(oldKey); !ok || got != "old" {
		t.Fatalf("old key = %q, %v", got, ok)
	}

	c.Invalidate()
	newKey := c.Key("echo", "1")
	if newKey == oldKey {
		t.Fatal("key did not include the new generation")
	}
	if _, ok := c.Get(newKey); ok {
		t.Fatal("new key read the old generation")
	}
	// Invalidate does not walk the map: a caller holding the old key can
	// still read the old value. New keys are what miss.
	if got, ok := c.Get(oldKey); !ok || got != "old" {
		t.Fatalf("held old key = %q, %v", got, ok)
	}

	c.Set(newKey, "new")
	if got, ok := c.Get(newKey); !ok || got != "new" {
		t.Fatalf("new key = %q, %v", got, ok)
	}
}

func TestInvalidateDoesNotPoisonInFlightLoad(t *testing.T) {
	c := newCache[string](newFakeClock(), cache.Options{TTL: time.Hour, Jitter: -1})
	oldKey := c.Key("echo", "1")
	started := make(chan struct{})
	release := make(chan struct{})
	type result struct {
		value string
		err   error
	}
	oldDone := make(chan result, 1)
	go func() {
		value, err := c.GetOrLoad(context.Background(), oldKey, func(context.Context) (string, error) {
			close(started)
			<-release
			return "old", nil
		})
		oldDone <- result{value: value, err: err}
	}()

	<-started
	c.Invalidate()
	newKey := c.Key("echo", "1")
	got, err := c.GetOrLoad(context.Background(), newKey, func(context.Context) (string, error) {
		return "new", nil
	})
	if err != nil || got != "new" {
		t.Fatalf("new generation = %q, %v", got, err)
	}

	close(release)
	old := <-oldDone
	if old.err != nil || old.value != "old" {
		t.Fatalf("old load = %q, %v", old.value, old.err)
	}
	if got, ok := c.Get(newKey); !ok || got != "new" {
		t.Fatalf("new key after old load = %q, %v", got, ok)
	}
	if got, ok := c.Get(oldKey); !ok || got != "old" {
		t.Fatalf("old key = %q, %v", got, ok)
	}
}

func TestStats(t *testing.T) {
	c := newCache[int](newFakeClock(), cache.Options{TTL: time.Hour, Jitter: -1})
	if got := c.Stats(); got != (cache.Stats{}) {
		t.Fatalf("empty stats = %+v", got)
	}
	c.Set("hit", 1)
	if _, ok := c.Get("hit"); !ok {
		t.Fatal("hit missing")
	}
	if _, ok := c.Get("miss"); ok {
		t.Fatal("miss present")
	}
	if _, err := c.GetOrLoad(context.Background(), "load", func(context.Context) (int, error) {
		return 2, nil
	}); err != nil {
		t.Fatalf("load: %v", err)
	}

	got := c.Stats()
	want := cache.Stats{Hits: 1, Misses: 2, Loads: 1, Entries: 2}
	if got != want {
		t.Fatalf("stats = %+v, want %+v", got, want)
	}
}

func TestGetOrLoadCoalesces(t *testing.T) {
	c := newCache[int](newFakeClock(), cache.Options{TTL: time.Hour, Jitter: -1})
	var loads atomic.Int32
	started := make(chan struct{})
	release := make(chan struct{})
	const n = 8
	var wg sync.WaitGroup
	wg.Add(n)
	values := make([]int, n)
	errs := make([]error, n)
	for i := range n {
		go func(i int) {
			defer wg.Done()
			values[i], errs[i] = c.GetOrLoad(context.Background(), "k", func(context.Context) (int, error) {
				if loads.Add(1) == 1 {
					close(started)
				}
				<-release
				return 42, nil
			})
		}(i)
	}

	<-started
	// Give the waiters a chance to join before the leader returns. The
	// assertion is the load count; this only makes overlap likely.
	time.Sleep(10 * time.Millisecond)
	close(release)
	wg.Wait()

	if got := loads.Load(); got != 1 {
		t.Fatalf("loader ran %d times, want 1", got)
	}
	for i := range n {
		if errs[i] != nil || values[i] != 42 {
			t.Fatalf("call %d = %d, %v", i, values[i], errs[i])
		}
	}
	if got := c.Stats().Loads; got != 1 {
		t.Fatalf("loads = %d, want 1", got)
	}
}

func TestGetOrLoadDoesNotCacheErrors(t *testing.T) {
	c := newCache[string](newFakeClock(), cache.Options{TTL: time.Hour, Jitter: -1})
	boom := errors.New("boom")
	var calls atomic.Int32
	_, err := c.GetOrLoad(context.Background(), "k", func(context.Context) (string, error) {
		calls.Add(1)
		return "", boom
	})
	if !errors.Is(err, boom) {
		t.Fatalf("error = %v, want boom", err)
	}
	if got := c.Stats(); got.Misses != 1 || got.Loads != 1 || got.Errors != 1 || got.Entries != 0 {
		t.Fatalf("stats after error = %+v", got)
	}

	got, err := c.GetOrLoad(context.Background(), "k", func(context.Context) (string, error) {
		calls.Add(1)
		return "ok", nil
	})
	if err != nil || got != "ok" {
		t.Fatalf("retry = %q, %v", got, err)
	}
	if calls.Load() != 2 {
		t.Fatalf("loader calls = %d, want 2", calls.Load())
	}
	if got := c.Stats(); got.Misses != 2 || got.Loads != 2 || got.Errors != 1 || got.Entries != 1 {
		t.Fatalf("stats after retry = %+v", got)
	}
}

func TestGetOrLoadRecoversPanic(t *testing.T) {
	c := newCache[int](newFakeClock(), cache.Options{TTL: time.Hour, Jitter: -1})
	_, err := c.GetOrLoad(context.Background(), "k", func(context.Context) (int, error) {
		panic("boom")
	})
	if err == nil || !strings.Contains(err.Error(), "panic") || !strings.Contains(err.Error(), "boom") {
		t.Fatalf("error = %v, want recovered panic", err)
	}
	if got := c.Stats(); got.Misses != 1 || got.Loads != 1 || got.Errors != 1 || got.Entries != 0 {
		t.Fatalf("stats after panic = %+v", got)
	}

	got, err := c.GetOrLoad(context.Background(), "k", func(context.Context) (int, error) {
		return 7, nil
	})
	if err != nil || got != 7 {
		t.Fatalf("retry = %d, %v", got, err)
	}
	if got := c.Stats(); got.Misses != 2 || got.Loads != 2 || got.Errors != 1 || got.Entries != 1 {
		t.Fatalf("stats after retry = %+v", got)
	}
}

func TestDeleteAndDeletePrefix(t *testing.T) {
	c := newCache[string](newFakeClock(), cache.Options{TTL: time.Hour, Jitter: -1})
	c.Set("user:1:a", "a")
	c.Set("user:1:b", "b")
	c.Set("user:2:a", "c")

	before := c.Stats()
	if !c.Delete("user:1:a") {
		t.Fatal("Delete missed a present key")
	}
	if c.Delete("user:1:a") {
		t.Fatal("Delete reported a second removal")
	}
	if got := c.DeletePrefix("user:1:"); got != 1 {
		t.Fatalf("DeletePrefix = %d, want 1", got)
	}
	after := c.Stats()
	if after.Hits != before.Hits || after.Misses != before.Misses {
		t.Fatalf("Delete moved hit/miss counters: before %+v after %+v", before, after)
	}

	if _, ok := c.Get("user:1:b"); ok {
		t.Fatal("prefix delete left user:1:b")
	}
	if got, ok := c.Get("user:2:a"); !ok || got != "c" {
		t.Fatalf("user:2:a = %q, %v", got, ok)
	}
}

func TestEvictionsAndName(t *testing.T) {
	c := newCache[string](newFakeClock(), cache.Options{
		Name:       "files",
		MaxEntries: 1,
		TTL:        time.Hour,
		Jitter:     -1,
	})
	c.Set("a", "a")
	c.Set("b", "b")

	got := c.Stats()
	if got.Name != "files" || got.Evictions != 1 {
		t.Fatalf("stats = %+v, want name files and 1 eviction", got)
	}
	if c.Name() != "files" {
		t.Fatalf("Name = %q", c.Name())
	}
}

func TestConcurrentAccess(t *testing.T) {
	c := cache.New[int](cache.Options{MaxEntries: 64, TTL: time.Minute, Jitter: -1})
	var wg sync.WaitGroup
	for i := range 8 {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			for j := range 500 {
				key := strconv.Itoa((i*500 + j) % 128)
				value := i*500 + j
				if j%3 == 0 {
					c.Set(key, value)
				}
				c.Get(key)
				if j%7 == 0 {
					_, _ = c.GetOrLoad(context.Background(), key, func(context.Context) (int, error) {
						return value, nil
					})
				}
				if j%11 == 0 {
					c.Invalidate()
				}
				_ = c.Stats()
			}
		}(i)
	}
	wg.Wait()
	if got := c.Stats().Entries; got > 64 {
		t.Fatalf("entries = %d, want <= 64", got)
	}
}
