package webhook

import (
	"fmt"
	"slices"
	"sync/atomic"

	"github.com/lin-snow/ech0/internal/entity"
	"github.com/lin-snow/ech0/internal/secret"
)

// Endpoint is the delivery view of one row. Secret is decrypted once when the
// snapshot is built; the sealed value never leaves the repository.
type Endpoint struct {
	ID      entity.WebhookID
	URL     string
	Events  []string
	Enabled bool
	Secret  []byte
}

// Registry is an immutable snapshot behind an atomic pointer. The dispatcher
// reads it without a database query; the service replaces it after a commit.
type Registry struct {
	current atomic.Pointer[[]Endpoint]
}

func NewRegistry() *Registry { return &Registry{} }

// Build decrypts every row and returns a fresh snapshot. A corrupt secret is
// a startup error, not a delivery-time surprise.
func Build(rows []entity.Webhook, cipher *secret.Cipher) ([]Endpoint, error) {
	out := make([]Endpoint, 0, len(rows))
	for _, row := range rows {
		plain, err := cipher.Open(row.Secret, SecretAAD(row.ID))
		if err != nil {
			return nil, fmt.Errorf("webhook: open secret for %s: %w", row.ID, err)
		}
		out = append(out, Endpoint{
			ID:      row.ID,
			URL:     row.URL,
			Events:  slices.Clone(row.Events),
			Enabled: row.Enabled,
			Secret:  plain,
		})
	}
	return out, nil
}

// Replace publishes a new snapshot. It clones the slice and each mutable
// field so a caller cannot mutate a snapshot already in use.
func (r *Registry) Replace(endpoints []Endpoint) {
	out := make([]Endpoint, 0, len(endpoints))
	for _, endpoint := range endpoints {
		endpoint.Events = slices.Clone(endpoint.Events)
		endpoint.Secret = slices.Clone(endpoint.Secret)
		out = append(out, endpoint)
	}
	r.current.Store(&out)
}

// Enabled returns the enabled endpoints. The returned slice is read-only.
func (r *Registry) Enabled() []Endpoint {
	if r == nil {
		return nil
	}
	current := r.current.Load()
	if current == nil {
		return nil
	}
	out := make([]Endpoint, 0, len(*current))
	for _, endpoint := range *current {
		if endpoint.Enabled {
			out = append(out, endpoint)
		}
	}
	return out
}

// Get returns one endpoint regardless of enabled state. A worker re-checks
// this before every attempt so disable and delete apply to queued work.
func (r *Registry) Get(id entity.WebhookID) (Endpoint, bool) {
	if r == nil {
		return Endpoint{}, false
	}
	current := r.current.Load()
	if current == nil {
		return Endpoint{}, false
	}
	for _, endpoint := range *current {
		if endpoint.ID == id {
			return endpoint, true
		}
	}
	return Endpoint{}, false
}

// SecretAAD binds a sealed secret to one webhook row.
func SecretAAD(id entity.WebhookID) string { return "webhook:" + id.String() }
