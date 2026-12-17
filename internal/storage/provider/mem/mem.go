// Package mem keeps objects in process memory. It is the test double for the
// storage contract; nothing in production is served from it.
package mem

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/hex"
	"fmt"
	"io"
	"sync"
	"time"

	"github.com/lin-snow/ech0/internal/storage"
)

const caps = storage.CapRead | storage.CapWrite | storage.CapDelete | storage.CapStat

type object struct {
	data    []byte
	modTime time.Time
}

// FS is a flat map. Keys are random hex; there is no fanout because there is
// no filesystem underneath.
type FS struct {
	mu   sync.RWMutex
	id   string
	objs map[string]object
}

var (
	_ storage.FS      = (*FS)(nil)
	_ storage.Reader  = (*FS)(nil)
	_ storage.Writer  = (*FS)(nil)
	_ storage.Deleter = (*FS)(nil)
	_ storage.Statter = (*FS)(nil)
)

func New(id string) *FS {
	return &FS{id: id, objs: make(map[string]object)}
}

func (f *FS) Describe() storage.Descriptor {
	return storage.Descriptor{ID: f.id, Kind: storage.KindMem, Caps: caps}
}

// Ready is always true: the map exists for the lifetime of the process.
func (f *FS) Ready() bool { return true }

func (f *FS) Close() error { return nil }

func (f *FS) Put(ctx context.Context, p storage.Put) (storage.ObjectInfo, error) {
	if err := ctx.Err(); err != nil {
		return storage.ObjectInfo{}, err
	}
	data, err := io.ReadAll(p.Body)
	if err != nil {
		return storage.ObjectInfo{}, err
	}
	if p.Size >= 0 && int64(len(data)) != p.Size {
		return storage.ObjectInfo{}, fmt.Errorf("mem: read %d bytes, declared %d", len(data), p.Size)
	}
	key, err := newKey()
	if err != nil {
		return storage.ObjectInfo{}, err
	}
	now := time.Now()
	f.mu.Lock()
	f.objs[key] = object{data: data, modTime: now}
	f.mu.Unlock()
	return storage.ObjectInfo{Key: storage.Key(key), Size: int64(len(data)), ModTime: now}, nil
}

func (f *FS) Get(ctx context.Context, key string, rng *storage.Range) (*storage.Object, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	info, o, err := f.lookup(key)
	if err != nil {
		return nil, err
	}
	obj := &storage.Object{ObjectInfo: info}
	if rng == nil {
		obj.Body = io.NopCloser(bytes.NewReader(o.data))
		return obj, nil
	}

	switch {
	case rng.Offset < 0 || rng.Length < 0:
		return nil, fmt.Errorf("%w: offset %d length %d", storage.ErrInvalidRange, rng.Offset, rng.Length)
	case rng.Offset >= info.Size:
		return nil, fmt.Errorf("%w: offset %d size %d", storage.ErrRangeNotSatisfiable, rng.Offset, info.Size)
	}
	length := rng.Length
	if length == 0 || length > info.Size-rng.Offset {
		length = info.Size - rng.Offset
	}
	served := storage.Range{Offset: rng.Offset, Length: length}
	obj.Range = &served
	obj.Body = io.NopCloser(bytes.NewReader(o.data[rng.Offset : rng.Offset+length]))
	return obj, nil
}

func (f *FS) Stat(ctx context.Context, key string) (storage.ObjectInfo, error) {
	if err := ctx.Err(); err != nil {
		return storage.ObjectInfo{}, err
	}
	info, _, err := f.lookup(key)
	return info, err
}

func (f *FS) Delete(ctx context.Context, key string) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	f.mu.Lock()
	delete(f.objs, key)
	f.mu.Unlock()
	return nil
}

func (f *FS) lookup(key string) (storage.ObjectInfo, object, error) {
	f.mu.RLock()
	o, ok := f.objs[key]
	f.mu.RUnlock()
	if !ok {
		return storage.ObjectInfo{}, object{}, storage.ErrNotFound
	}
	return storage.ObjectInfo{
		Key:     storage.Key(key),
		Size:    int64(len(o.data)),
		ModTime: o.modTime,
	}, o, nil
}

func newKey() (string, error) {
	var raw [8]byte
	if _, err := rand.Read(raw[:]); err != nil {
		return "", fmt.Errorf("mem: %w", err)
	}
	return hex.EncodeToString(raw[:]), nil
}
