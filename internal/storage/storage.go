package storage

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"
	"sync"
)

var (
	ErrInvalidKey          = errors.New("storage: invalid key")
	ErrFSNotFound          = errors.New("storage: filesystem not found")
	ErrUnsupported         = errors.New("storage: unsupported operation")
	ErrNotFound            = errors.New("storage: object not found")
	ErrInvalidRange        = errors.New("storage: invalid range")
	ErrRangeNotSatisfiable = errors.New("storage: range not satisfiable")
)

// Storage is the single entry point above the providers. Every method: split
// key → find slot → assert capability → forward. Routing state (enabled) is
// consulted only when choosing a mount for new bytes; a key that already
// exists is always resolved, so disabling a mount never strands stored rows.
type Storage struct {
	mu    sync.RWMutex
	slots map[string]*slot
}

// slot is a registered filesystem plus the switch the manager owns.
type slot struct {
	fs      FS
	enabled bool
}

// New registers the filesystems. Duplicate or empty storage IDs, IDs
// containing "/", and descriptors whose capabilities disagree with the
// implemented interfaces are construction errors.
func New(fs ...FS) (*Storage, error) {
	s := &Storage{slots: make(map[string]*slot, len(fs))}
	for _, f := range fs {
		d, err := validateFS(f)
		if err != nil {
			return nil, err
		}
		if _, dup := s.slots[d.ID]; dup {
			return nil, fmt.Errorf("storage %q: duplicate id", d.ID)
		}
		s.slots[d.ID] = &slot{fs: f, enabled: true}
	}
	return s, nil
}

// SetFS registers or replaces one filesystem. Replacing swaps the provider;
// in-flight reads keep the old provider until they return, and the old
// provider is closed after the swap. Set enabled=false to keep existing keys
// readable while refusing new writes.
func (s *Storage) SetFS(f FS, enabled bool) error {
	d, err := validateFS(f)
	if err != nil {
		return err
	}
	s.mu.Lock()
	old := s.slots[d.ID]
	s.slots[d.ID] = &slot{fs: f, enabled: enabled}
	s.mu.Unlock()
	if old != nil {
		_ = old.fs.Close()
	}
	return nil
}

func validateFS(f FS) (Descriptor, error) {
	d := f.Describe()
	switch {
	case d.ID == "":
		return Descriptor{}, errors.New("storage: empty id")
	case strings.Contains(d.ID, "/"):
		return Descriptor{}, fmt.Errorf("storage %q: id must not contain %q", d.ID, "/")
	}
	if err := assertCaps(f, d); err != nil {
		return Descriptor{}, err
	}
	return d, nil
}

// Mount is a registered filesystem plus its routing and health state.
// Enabled is the admin switch; Ready is the provider's own report.
type Mount struct {
	Descriptor
	Enabled bool // switched on; only enabled mounts accept new writes
	Ready   bool // provider can serve; cheap, no network I/O
}

// Mounts lists every registered filesystem, ordered by ID, including the
// disabled and unready ones: /storages is a configuration view, not an upload
// menu.
func (s *Storage) Mounts() []Mount {
	s.mu.RLock()
	out := make([]Mount, 0, len(s.slots))
	for _, sl := range s.slots {
		out = append(out, Mount{
			Descriptor: sl.fs.Describe(),
			Enabled:    sl.enabled,
			Ready:      sl.fs.Ready(),
		})
	}
	s.mu.RUnlock()
	slices.SortFunc(out, func(a, b Mount) int { return strings.Compare(a.ID, b.ID) })
	return out
}

// Ready lists the registered filesystems whose provider reports Ready. It
// does not apply the Enabled switch: that is business policy.
func (s *Storage) Ready() []Mount {
	all := s.Mounts()
	out := make([]Mount, 0, len(all))
	for _, m := range all {
		if m.Ready {
			out = append(out, m)
		}
	}
	return out
}

// SetEnabled switches routing for one mount. Existing keys keep resolving;
// only new writes consult the switch.
func (s *Storage) SetEnabled(id string, enabled bool) error {
	s.mu.Lock()
	sl, ok := s.slots[id]
	if ok {
		sl.enabled = enabled
	}
	s.mu.Unlock()
	if !ok {
		return fmt.Errorf("%w: %q", ErrFSNotFound, id)
	}
	return nil
}

func (s *Storage) Get(ctx context.Context, storageID string, key Key, rng *Range) (*Object, error) {
	if key == "" {
		return nil, fmt.Errorf("%w: empty object key", ErrInvalidKey)
	}
	f, err := s.slot(storageID)
	if err != nil {
		return nil, err
	}
	r, ok := f.(Reader)
	if !ok {
		return nil, fmt.Errorf("%w: %s read", ErrUnsupported, storageID)
	}
	obj, err := r.Get(ctx, string(key), rng)
	if err != nil {
		return nil, err
	}
	obj.Key = key
	return obj, nil
}

// Put stores one object. The manager hashes the bytes as they pass, so every
// write reports a checksum regardless of the provider.
func (s *Storage) Put(ctx context.Context, p Put) (ObjectInfo, error) {
	f, err := s.slot(p.StorageID)
	if err != nil {
		return ObjectInfo{}, err
	}
	w, ok := f.(Writer)
	if !ok {
		return ObjectInfo{}, fmt.Errorf("%w: %s write", ErrUnsupported, p.StorageID)
	}
	body, h := newChecksumReader(p.Body)
	info, err := w.Put(ctx, Put{
		StorageID:   p.StorageID,
		Size:        p.Size,
		ContentType: p.ContentType,
		Body:        body,
	})
	if err != nil {
		return ObjectInfo{}, err
	}
	info.Checksum = formatChecksum(h)
	return info, nil
}

func (s *Storage) Stat(ctx context.Context, storageID string, key Key) (ObjectInfo, error) {
	if key == "" {
		return ObjectInfo{}, fmt.Errorf("%w: empty object key", ErrInvalidKey)
	}
	f, err := s.slot(storageID)
	if err != nil {
		return ObjectInfo{}, err
	}
	st, ok := f.(Statter)
	if !ok {
		return ObjectInfo{}, fmt.Errorf("%w: %s stat", ErrUnsupported, storageID)
	}
	info, err := st.Stat(ctx, string(key))
	if err != nil {
		return ObjectInfo{}, err
	}
	info.Key = key
	return info, nil
}

func (s *Storage) Delete(ctx context.Context, storageID string, key Key) error {
	if key == "" {
		return fmt.Errorf("%w: empty object key", ErrInvalidKey)
	}
	f, err := s.slot(storageID)
	if err != nil {
		return err
	}
	d, ok := f.(Deleter)
	if !ok {
		return fmt.Errorf("%w: %s delete", ErrUnsupported, storageID)
	}
	return d.Delete(ctx, string(key))
}

func (s *Storage) slot(storageID string) (FS, error) {
	s.mu.RLock()
	sl, ok := s.slots[storageID]
	s.mu.RUnlock()
	if !ok {
		return nil, fmt.Errorf("%w: %q", ErrFSNotFound, storageID)
	}
	return sl.fs, nil
}
