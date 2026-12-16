package connect

import (
	"context"
	"net/http"
	"time"

	"github.com/lin-snow/ech0/internal/egress"
	"github.com/lin-snow/ech0/internal/entity"
	"github.com/lin-snow/ech0/internal/setting"
)

// PeerStore is the subscription list persistence the use cases need.
type PeerStore interface {
	Create(ctx context.Context, peer entity.ConnectPeer) error
	Get(ctx context.Context, id entity.ConnectPeerID) (entity.ConnectPeer, error)
	GetByURL(ctx context.Context, url string) (entity.ConnectPeer, error)
	GetByInstanceID(ctx context.Context, instanceID string) (entity.ConnectPeer, error)
	List(ctx context.Context) ([]entity.ConnectPeer, error)
	ListEnabled(ctx context.Context) ([]entity.ConnectPeer, error)
	UpdateProfile(ctx context.Context, peer entity.ConnectPeer) error
	UpdateStatus(ctx context.Context, id entity.ConnectPeerID, status entity.ConnectPeerStatus, lastError string, at time.Time) error
	Delete(ctx context.Context, id entity.ConnectPeerID) error
}

// InstanceStore reads the installation identity written at setup.
type InstanceStore interface {
	InstanceID(ctx context.Context, now time.Time) (string, bool, error)
}

// SystemSettings is the public site configuration the profile publishes.
type SystemSettings interface {
	System() (setting.System, error)
}

// Egress is the guarded outbound policy every peer fetch uses.
type Egress interface {
	Client(profile egress.Profile) *http.Client
	ValidateURL(ctx context.Context, raw string) error
}

// ProfileFetcher reads a peer's public profile.
type ProfileFetcher interface {
	FetchProfile(ctx context.Context, baseURL string) (PeerProfile, error)
}
