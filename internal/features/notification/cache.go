package notification

import (
	"context"
	"strings"
	"time"

	"github.com/lin-snow/ech0/internal/cache"
	"github.com/lin-snow/ech0/internal/entity"
)

const (
	preferenceCacheTTL = 10 * time.Minute
	preferenceCacheMax = 4096
)

// preferenceState is the cached user override for one category and channel.
// Found distinguishes "no override" from a stored true value.
type preferenceState struct {
	Enabled bool
	Found   bool
}

// preferenceCache names the cache type so Service does not import the
// mechanism directly.
type preferenceCache = cache.Cache[preferenceState]

func newPreferenceCache() *preferenceCache {
	return cache.New[preferenceState](cache.Options{
		Name:       "notification.preferences",
		MaxEntries: preferenceCacheMax,
		TTL:        preferenceCacheTTL,
	})
}

// preferenceCacheKey is stable: this cache uses Delete, not a generation. The
// NUL separator cannot occur in a user ID, category, or channel.
func preferenceCacheKey(userID entity.UserID, category entity.NotificationCategory, channel entity.NotificationChannel) string {
	return strings.Join([]string{userID.String(), string(category), string(channel)}, "\x00")
}

// cachedPreference loads and caches one override. An absent override is cached
// as allowed, so the next recipient check is free. Security notifications never
// reach this method.
func (s *Service) cachedPreference(ctx context.Context, userID entity.UserID,
	category entity.NotificationCategory, channel entity.NotificationChannel,
) (preferenceState, error) {
	return s.prefs.GetOrLoad(ctx, preferenceCacheKey(userID, category, channel),
		func(ctx context.Context) (preferenceState, error) {
			preference, ok, err := s.store.GetPreference(ctx, userID, category, channel)
			if err != nil {
				return preferenceState{}, err
			}
			if !ok {
				return preferenceState{Enabled: true}, nil
			}
			return preferenceState{Enabled: preference.Enabled, Found: true}, nil
		})
}

// invalidatePreference drops one user's override after a successful write.
func (s *Service) invalidatePreference(userID entity.UserID,
	category entity.NotificationCategory, channel entity.NotificationChannel,
) {
	s.prefs.Delete(preferenceCacheKey(userID, category, channel))
}
