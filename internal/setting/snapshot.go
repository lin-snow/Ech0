package setting

import (
	"maps"
	"sync"
)

// Entry is one group's desired state at a revision.
type Entry struct {
	Key      string
	Revision uint64
	Value    any
}

// Snapshot is an immutable view of several entries. Setting values in v1 are
// scalar structs, so sharing the value with callers cannot mutate the snapshot.
type Snapshot struct {
	entries map[string]Entry
}

// Get returns one entry.
func (s *Snapshot) Get(key string) (Entry, bool) {
	if s == nil {
		return Entry{}, false
	}
	entry, ok := s.entries[key]
	return entry, ok
}

// Value returns one group's typed value.
func (s *Snapshot) Value(key string) (any, bool) {
	entry, ok := s.Get(key)
	if !ok {
		return nil, false
	}
	return entry.Value, true
}

// Revision returns the group revision, or zero for a missing group.
func (s *Snapshot) Revision(key string) uint64 {
	entry, ok := s.Get(key)
	if !ok {
		return 0
	}
	return entry.Revision
}

// Value is a typed snapshot read. The caller supplies the concrete setting
// struct, for example Value[System](snapshot, KeySystem).
func Value[T any](s *Snapshot, key string) (T, bool) {
	var zero T
	entry, ok := s.Get(key)
	if !ok {
		return zero, false
	}
	value, ok := entry.Value.(T)
	if !ok {
		return zero, false
	}
	return value, true
}

// Store publishes entries monotonically per group.
type Store struct {
	mu      sync.RWMutex
	entries map[string]Entry
}

func NewStore() *Store {
	return &Store{entries: make(map[string]Entry)}
}

// Publish accepts an entry only when its revision is newer than the current
// one. A missing group accepts revision zero, which is how defaults are
// represented before the first write.
func (s *Store) Publish(entry Entry) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	if current, ok := s.entries[entry.Key]; ok && entry.Revision <= current.Revision {
		return false
	}
	s.entries[entry.Key] = entry
	return true
}

// Snapshot copies the entry map. Entry values are immutable.
func (s *Store) Snapshot() *Snapshot {
	s.mu.RLock()
	defer s.mu.RUnlock()
	entries := make(map[string]Entry, len(s.entries))
	maps.Copy(entries, s.entries)
	return &Snapshot{entries: entries}
}
