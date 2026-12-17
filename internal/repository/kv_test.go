package repository_test

import (
	"context"
	"testing"
	"time"
)

func TestKVContract(t *testing.T) {
	store := newTestStore(t)
	ctx := context.Background()
	now := time.Now().UTC()

	if _, found, err := store.KV.Get(ctx, "ns", "missing", now); err != nil || found {
		t.Fatalf("Get missing = found %v, %v", found, err)
	}

	if err := store.KV.Set(ctx, "ns", "key", "v1", nil, now); err != nil {
		t.Fatalf("Set: %v", err)
	}
	got, found, err := store.KV.Get(ctx, "ns", "key", now)
	if err != nil || !found {
		t.Fatalf("Get = found %v, %v", found, err)
	}
	if got.Value != "v1" || got.ExpiresAt != nil {
		t.Fatalf("item = %+v", got)
	}

	if err := store.KV.Set(ctx, "ns", "key", "v2", nil, now); err != nil {
		t.Fatalf("Set upsert: %v", err)
	}
	got, found, err = store.KV.Get(ctx, "ns", "key", now)
	if err != nil || !found || got.Value != "v2" {
		t.Fatalf("Get after upsert = %+v, found %v, %v", got, found, err)
	}

	created := 0
	value, err := store.KV.GetOrCreate(ctx, "ns", "lazy", now, func() (string, error) {
		created++
		return "first", nil
	})
	if err != nil || value != "first" || created != 1 {
		t.Fatalf("GetOrCreate = %q, %v, calls=%d", value, err, created)
	}
	value, err = store.KV.GetOrCreate(ctx, "ns", "lazy", now, func() (string, error) {
		created++
		return "second", nil
	})
	if err != nil || value != "first" || created != 1 {
		t.Fatalf("GetOrCreate existing = %q, %v, calls=%d", value, err, created)
	}

	past := now.Add(-time.Second).UnixMilli()
	if err := store.KV.Set(ctx, "ns", "expired", "gone", &past, now); err != nil {
		t.Fatalf("Set expired: %v", err)
	}
	if _, found, err := store.KV.Get(ctx, "ns", "expired", now); err != nil || found {
		t.Fatalf("Get expired = found %v, %v", found, err)
	}
	// Get prunes the expired row, so a second read is still a miss.
	if _, found, err := store.KV.Get(ctx, "ns", "expired", now); err != nil || found {
		t.Fatalf("second Get expired = found %v, %v", found, err)
	}

	if err := store.KV.Delete(ctx, "ns", "key"); err != nil {
		t.Fatalf("Delete: %v", err)
	}
	if _, found, err := store.KV.Get(ctx, "ns", "key", now); err != nil || found {
		t.Fatalf("Get after delete = found %v, %v", found, err)
	}
	if err := store.KV.Delete(ctx, "ns", "key"); err != nil {
		t.Fatalf("repeated Delete = %v", err)
	}
}
