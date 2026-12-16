package file

import (
	"context"
	"slices"
	"time"

	"github.com/lin-snow/ech0/internal/cache"
	"github.com/lin-snow/ech0/internal/entity"
)

const (
	displayCacheTTL = time.Minute
	displayCacheMax = 4096
)

// displayCache names the cache type so FileService does not import the
// mechanism directly.
type displayCache = cache.Cache[entity.File]

func newDisplayCache() *displayCache {
	return cache.New[entity.File](cache.Options{
		Name:       "file.display",
		MaxEntries: displayCacheMax,
		TTL:        displayCacheTTL,
	})
}

// display returns the cached display fields with fresh authorization and
// lifecycle state. Owner and DeletingAt never come from the cache.
func (s *FileService) display(ctx context.Context, id entity.FileID) (entity.File, error) {
	key := s.view.Key(id.String())
	if cached, ok := s.view.Get(key); ok {
		state, err := s.repo.GetState(ctx, id)
		if err != nil {
			return entity.File{}, s.mapError(err)
		}
		cached.Owner = state.Owner
		cached.DeletingAt = state.DeletingAt
		return cloneDisplayFile(cached), nil
	}
	f, err := s.repo.Get(ctx, id)
	if err != nil {
		return entity.File{}, s.mapError(err)
	}
	s.view.Set(key, displayFields(f))
	return f, nil
}

// displayFields strips the fields that must stay authoritative and copies the
// metadata payload so a caller cannot mutate the cached value.
func displayFields(f entity.File) entity.File {
	f.Owner = entity.FileOwner{}
	f.DeletingAt = nil
	f.PurgeAt = nil
	f.GCLeaseUntil = nil
	if f.Meta != nil {
		meta := *f.Meta
		meta.Payload = slices.Clone(meta.Payload)
		f.Meta = &meta
	}
	return f
}

func cloneDisplayFile(f entity.File) entity.File {
	if f.Meta != nil {
		meta := *f.Meta
		meta.Payload = slices.Clone(meta.Payload)
		f.Meta = &meta
	}
	return f
}

// invalidateDisplay makes every display key stale. The writes that change the
// cached fields are rare, so one generation bump is cheaper than key tracking.
func (s *FileService) invalidateDisplay() {
	s.view.Invalidate()
}
