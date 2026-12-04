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
)

// KVItem is one app_kv row. ExpiresAt is Unix seconds; nil means no expiry.
type KVItem struct {
	Namespace string
	Key       string
	Value     string
	ExpiresAt *int64
	CreatedAt int64
	UpdatedAt int64
}

// KV is the app_kv store.
type KV struct {
	q *sqlcgen.Queries
}

func NewKV(db *sql.DB) *KV { return &KV{q: sqlcgen.New(db)} }

// Get returns a live row. An expired row is deleted and reported as missing.
func (s *KV) Get(ctx context.Context, namespace, key string) (KVItem, error) {
	row, err := s.q.GetAppKV(ctx, sqlcgen.GetAppKVParams{Namespace: namespace, Key: key})
	if errors.Is(err, sql.ErrNoRows) {
		return KVItem{}, ErrNotFound
	}
	if err != nil {
		return KVItem{}, fmt.Errorf("kv: get %s/%s: %w", namespace, key, err)
	}
	item := fromKVModel(row)
	if item.ExpiresAt != nil && *item.ExpiresAt <= time.Now().Unix() {
		_, _ = s.q.DeleteAppKV(ctx, sqlcgen.DeleteAppKVParams{Namespace: namespace, Key: key})
		return KVItem{}, ErrNotFound
	}
	return item, nil
}

// GetOrCreate returns the existing value or stores the value produced by
// create. Losing the insert race returns the winner's value.
func (s *KV) GetOrCreate(ctx context.Context, namespace, key string, create func() (string, error)) (string, error) {
	item, err := s.Get(ctx, namespace, key)
	if err == nil {
		return item.Value, nil
	}
	if !errors.Is(err, ErrNotFound) {
		return "", err
	}
	value, err := create()
	if err != nil {
		return "", err
	}
	now := time.Now().Unix()
	affected, err := s.q.InsertAppKVIfAbsent(ctx, sqlcgen.InsertAppKVIfAbsentParams{
		Namespace: namespace,
		Key:       key,
		Value:     value,
		ExpiresAt: nil,
		CreatedAt: now,
	})
	if err != nil {
		return "", fmt.Errorf("kv: create %s/%s: %w", namespace, key, err)
	}
	if affected > 0 {
		return value, nil
	}
	item, err = s.Get(ctx, namespace, key)
	if err != nil {
		return "", fmt.Errorf("kv: re-read %s/%s: %w", namespace, key, err)
	}
	return item.Value, nil
}

// Set upserts a value. expiresAt is Unix seconds; nil means no expiry.
func (s *KV) Set(ctx context.Context, namespace, key, value string, expiresAt *int64) error {
	now := time.Now().Unix()
	if err := s.q.UpsertAppKV(ctx, sqlcgen.UpsertAppKVParams{
		Namespace: namespace,
		Key:       key,
		Value:     value,
		ExpiresAt: expiresAt,
		CreatedAt: now,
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
func (s *KV) DeleteExpired(ctx context.Context) error {
	now := time.Now().Unix()
	if _, err := s.q.DeleteExpiredAppKV(ctx, &now); err != nil {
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
