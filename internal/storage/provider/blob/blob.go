// Package blob stores bytes in a SQL table owned by this provider. The mount
// takes an opened *sql.DB from its caller: internal/db owns the connection and
// the pool, blob only creates and uses its own table on top of it.
package blob

import (
	"bytes"
	"context"
	"crypto/rand"
	"database/sql"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"time"

	"github.com/lin-snow/ech0/internal/storage"
)

const caps = storage.CapRead | storage.CapWrite | storage.CapDelete | storage.CapStat

// Config is one mount. DB is a connection the caller already opened and owns;
// blob never closes it, so several mounts (or the business code) can share one
// handle. Dialect must match the driver behind DB: it selects the DDL and the
// placeholder spelling.
type Config struct {
	ID            string
	Label         string
	DB            *sql.DB
	Dialect       Dialect
	MaxObjectSize int64
}

type FS struct {
	id    string
	label string
	max   int64
	db    *sql.DB
	q     queries
}

var (
	_ storage.FS      = (*FS)(nil)
	_ storage.Reader  = (*FS)(nil)
	_ storage.Writer  = (*FS)(nil)
	_ storage.Deleter = (*FS)(nil)
	_ storage.Statter = (*FS)(nil)
)

func New(ctx context.Context, cfg Config) (*FS, error) {
	switch {
	case cfg.ID == "":
		return nil, errors.New("blob: id is required")
	case cfg.DB == nil:
		return nil, errors.New("blob: db is required")
	case cfg.Dialect == "":
		return nil, errors.New("blob: dialect is required")
	}
	if _, err := cfg.DB.ExecContext(ctx, cfg.Dialect.schema()); err != nil {
		return nil, fmt.Errorf("blob: create table: %w", err)
	}
	return &FS{id: cfg.ID, label: cfg.Label, max: cfg.MaxObjectSize, db: cfg.DB, q: newQueries(cfg.Dialect)}, nil
}

func (f *FS) Describe() storage.Descriptor {
	return storage.Descriptor{
		ID:            f.id,
		Kind:          storage.KindBlob,
		Label:         f.label,
		Caps:          caps,
		MaxObjectSize: f.max,
	}
}

// Ready reports whether the backing pool is still attached. No ping: the
// list endpoint must not turn into a database health probe.
func (f *FS) Ready() bool { return f.db != nil }

// Close does nothing on purpose: the pool belongs to the caller, and closing it
// here would break every other user of the handle.
func (f *FS) Close() error { return nil }

func (f *FS) Put(ctx context.Context, p storage.Put) (storage.ObjectInfo, error) {
	src := p.Body
	if f.max > 0 {
		src = io.LimitReader(p.Body, f.max+1)
	}
	data, err := io.ReadAll(src)
	if err != nil {
		return storage.ObjectInfo{}, fmt.Errorf("blob: %w", err)
	}
	if p.Size >= 0 && int64(len(data)) != p.Size {
		return storage.ObjectInfo{}, fmt.Errorf("blob: read %d bytes, declared %d", len(data), p.Size)
	}
	if f.max > 0 && int64(len(data)) > f.max {
		return storage.ObjectInfo{}, fmt.Errorf("blob: object size %d exceeds limit %d", len(data), f.max)
	}

	key, err := newKey()
	if err != nil {
		return storage.ObjectInfo{}, err
	}
	mod := time.Now()
	_, err = f.db.ExecContext(ctx, f.q.insert, key, len(data), p.ContentType, mod.UnixMilli(), data)
	if err != nil {
		return storage.ObjectInfo{}, fmt.Errorf("blob: put: %w", err)
	}
	return storage.ObjectInfo{Key: storage.Key(key), Size: int64(len(data)), ModTime: mod}, nil
}

func (f *FS) Get(ctx context.Context, key string, rng *storage.Range) (*storage.Object, error) {
	var (
		size int64
		ct   string
		mod  int64
		data []byte
	)
	err := f.db.QueryRowContext(ctx, f.q.get, key).Scan(&size, &ct, &mod, &data)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, storage.ErrNotFound
	}
	if err != nil {
		return nil, fmt.Errorf("blob: get: %w", err)
	}

	obj := &storage.Object{
		ObjectInfo:  storage.ObjectInfo{Key: storage.Key(key), Size: size, ModTime: time.UnixMilli(mod)},
		ContentType: ct,
	}
	if rng == nil {
		obj.Body = io.NopCloser(bytes.NewReader(data))
		return obj, nil
	}

	switch {
	case rng.Offset < 0 || rng.Length < 0:
		return nil, fmt.Errorf("%w: offset %d length %d", storage.ErrInvalidRange, rng.Offset, rng.Length)
	case rng.Offset >= size:
		return nil, fmt.Errorf("%w: offset %d size %d", storage.ErrRangeNotSatisfiable, rng.Offset, size)
	}
	length := rng.Length
	if length == 0 || length > size-rng.Offset {
		length = size - rng.Offset
	}
	served := storage.Range{Offset: rng.Offset, Length: length}
	obj.Range = &served
	obj.Body = io.NopCloser(bytes.NewReader(data[rng.Offset : rng.Offset+length]))
	return obj, nil
}

func (f *FS) Stat(ctx context.Context, key string) (storage.ObjectInfo, error) {
	var (
		size int64
		mod  int64
	)
	err := f.db.QueryRowContext(ctx, f.q.stat, key).Scan(&size, &mod)
	if errors.Is(err, sql.ErrNoRows) {
		return storage.ObjectInfo{}, storage.ErrNotFound
	}
	if err != nil {
		return storage.ObjectInfo{}, fmt.Errorf("blob: stat: %w", err)
	}
	return storage.ObjectInfo{Key: storage.Key(key), Size: size, ModTime: time.UnixMilli(mod)}, nil
}

// Delete removes the row; a missing key is already deleted.
func (f *FS) Delete(ctx context.Context, key string) error {
	if _, err := f.db.ExecContext(ctx, f.q.delete, key); err != nil {
		return fmt.Errorf("blob: delete: %w", err)
	}
	return nil
}

func newKey() (string, error) {
	var raw [16]byte
	if _, err := rand.Read(raw[:]); err != nil {
		return "", fmt.Errorf("blob: %w", err)
	}
	return hex.EncodeToString(raw[:]), nil
}
