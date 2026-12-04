package setting

import (
	"errors"
	"fmt"
	"slices"
)

// Registry is the static group catalogue plus the process snapshot store.
type Registry struct {
	groups map[string]Group
	order  []string
	store  *Store
}

// NewRegistry validates a group catalogue. Duplicate or empty keys are
// construction errors.
func NewRegistry(groups ...Group) (*Registry, error) {
	r := &Registry{
		groups: make(map[string]Group, len(groups)),
		order:  make([]string, 0, len(groups)),
		store:  NewStore(),
	}
	for _, group := range groups {
		if group == nil {
			return nil, errors.New("setting: nil group")
		}
		key := group.Key()
		if key == "" {
			return nil, errors.New("setting: empty group key")
		}
		if _, exists := r.groups[key]; exists {
			return nil, fmt.Errorf("setting: duplicate group %q", key)
		}
		r.groups[key] = group
		r.order = append(r.order, key)
	}
	slices.Sort(r.order)
	return r, nil
}

// Group returns one registered group.
func (r *Registry) Group(key string) (Group, bool) {
	group, ok := r.groups[key]
	return group, ok
}

// Groups returns the catalogue in stable key order.
func (r *Registry) Groups() []Group {
	out := make([]Group, 0, len(r.order))
	for _, key := range r.order {
		out = append(out, r.groups[key])
	}
	return out
}

// Snapshot returns the current immutable desired state.
func (r *Registry) Snapshot() *Snapshot { return r.store.Snapshot() }

// Publish replaces one group only when the revision is newer.
func (r *Registry) Publish(entry Entry) bool { return r.store.Publish(entry) }
