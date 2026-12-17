// Package repository persists raw rows. KV is a thin adapter over app_kv:
// internal state, not a generic settings or user-facing dictionary API.
package repository

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"time"

	"github.com/lin-snow/ech0/internal/db/sqlcgen"
	"github.com/lin-snow/ech0/internal/entity"
)

// KVItem is one app_kv row. ExpiresAt is unix milliseconds; nil means no expiry.
type KVItem struct {
	Namespace string
	Key       string
	Value     string
	ExpiresAt *int64
	CreatedAt int64
	UpdatedAt int64
}

// KV is the app_kv store.
type KV struct{ kernel }

// Get returns a live row. An expired row is deleted and reported as absent.
func (s *KV) Get(ctx context.Context, namespace, key string, now time.Time) (KVItem, bool, error) {
	row, err := s.q.GetAppKV(ctx, sqlcgen.GetAppKVParams{Namespace: namespace, Key: key})
	if errors.Is(err, sql.ErrNoRows) {
		return KVItem{}, false, nil
	}
	if err != nil {
		return KVItem{}, false, fmt.Errorf("kv: get %s/%s: %w", namespace, key, err)
	}
	item := fromKVModel(row)
	if item.ExpiresAt != nil && *item.ExpiresAt <= now.UnixMilli() {
		_, _ = s.q.DeleteAppKV(ctx, sqlcgen.DeleteAppKVParams{Namespace: namespace, Key: key})
		return KVItem{}, false, nil
	}
	return item, true, nil
}

// InstanceID returns the installation identity written by the setup claim.
// Absence means the instance has never been claimed.
func (s *KV) InstanceID(ctx context.Context, now time.Time) (string, bool, error) {
	item, ok, err := s.Get(ctx, instanceNamespace, instanceKey, now)
	if err != nil || !ok {
		return "", false, err
	}
	return item.Value, true, nil
}

// GetOrCreate returns the existing value or stores the value produced by
// create. Losing the insert race returns the winner's value.
func (s *KV) GetOrCreate(ctx context.Context, namespace, key string, now time.Time, create func() (string, error)) (string, error) {
	item, ok, err := s.Get(ctx, namespace, key, now)
	if err != nil {
		return "", err
	}
	if ok {
		return item.Value, nil
	}
	value, err := create()
	if err != nil {
		return "", err
	}
	affected, err := s.q.InsertAppKVIfAbsent(ctx, sqlcgen.InsertAppKVIfAbsentParams{
		Namespace: namespace,
		Key:       key,
		Value:     value,
		CreatedAt: now.UnixMilli(),
		UpdatedAt: now.UnixMilli(),
	})
	if err != nil {
		return "", fmt.Errorf("kv: create %s/%s: %w", namespace, key, err)
	}
	if affected > 0 {
		return value, nil
	}
	item, ok, err = s.Get(ctx, namespace, key, now)
	if err != nil {
		return "", fmt.Errorf("kv: re-read %s/%s: %w", namespace, key, err)
	}
	if !ok {
		return "", entity.ErrNotFound
	}
	return item.Value, nil
}

// Set upserts a value. expiresAt is unix milliseconds; nil means no expiry.
func (s *KV) Set(ctx context.Context, namespace, key, value string, expiresAt *int64, now time.Time) error {
	if err := s.q.UpsertAppKV(ctx, sqlcgen.UpsertAppKVParams{
		Namespace: namespace,
		Key:       key,
		Value:     value,
		ExpiresAt: expiresAt,
		CreatedAt: now.UnixMilli(),
		UpdatedAt: now.UnixMilli(),
	}); err != nil {
		return fmt.Errorf("kv: set %s/%s: %w", namespace, key, err)
	}
	return nil
}

func (s *KV) Delete(ctx context.Context, namespace, key string) error {
	if _, err := s.q.DeleteAppKV(ctx, sqlcgen.DeleteAppKVParams{Namespace: namespace, Key: key}); err != nil {
		return fmt.Errorf("kv: delete %s/%s: %w", namespace, key, err)
	}
	return nil
}

// DeleteExpired prunes rows whose TTL has passed.
func (s *KV) DeleteExpired(ctx context.Context, now time.Time) error {
	if _, err := s.q.DeleteExpiredAppKV(ctx, now.UnixMilli()); err != nil {
		return fmt.Errorf("kv: delete expired: %w", err)
	}
	return nil
}

func fromKVModel(row sqlcgen.AppKv) KVItem {
	return KVItem{
		Namespace: row.Namespace,
		Key:       row.Key,
		Value:     row.Value,
		ExpiresAt: row.ExpiresAt,
		CreatedAt: row.CreatedAt,
		UpdatedAt: row.UpdatedAt,
	}
}
