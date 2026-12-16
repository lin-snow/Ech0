package connect

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/lin-snow/ech0/internal/apierror"
	"github.com/lin-snow/ech0/internal/auth/authz"
	"github.com/lin-snow/ech0/internal/entity"
	"github.com/lin-snow/ech0/internal/setting"
	"github.com/lin-snow/ech0/internal/version"
)

// Service owns the peer collection and this installation's profile. It never
// reads peer Echoes; the feed does that.
type Service struct {
	peers     PeerStore
	instances InstanceStore
	settings  SystemSettings
	egress    Egress
	profiles  ProfileFetcher
	now       func() time.Time
}

func NewService(
	peers PeerStore,
	instances InstanceStore,
	settings SystemSettings,
	egress Egress,
	profiles ProfileFetcher,
) *Service {
	switch {
	case peers == nil:
		panic("connect: nil peer store")
	case instances == nil:
		panic("connect: nil instance store")
	case settings == nil:
		panic("connect: nil settings reader")
	case egress == nil:
		panic("connect: nil egress")
	case profiles == nil:
		panic("connect: nil profile fetcher")
	}
	return &Service{
		peers:     peers,
		instances: instances,
		settings:  settings,
		egress:    egress,
		profiles:  profiles,
		now:       time.Now,
	}
}

// Profile composes the public identity. A missing instance id means setup has
// not completed; an empty server_url means the instance cannot name itself.
func (s *Service) Profile(ctx context.Context) (ProfileView, error) {
	now := s.now().UTC()
	instanceID, ok, err := s.instances.InstanceID(ctx, now)
	if err != nil {
		return ProfileView{}, apierror.Internal(err)
	}
	if !ok {
		return ProfileView{}, apierror.NotFound("connect profile", "")
	}
	system, err := s.settings.System()
	if err != nil {
		return ProfileView{}, apierror.Internal(err)
	}
	base := strings.TrimRight(strings.TrimSpace(system.ServerURL), "/")
	if base == "" {
		return ProfileView{}, apierror.FailedPrecondition(apierror.ReasonPreconditionFailed,
			"server_url is not configured")
	}
	logoURL := ""
	if system.LogoFile != "" {
		logoURL = base + "/files/" + system.LogoFile + "/content"
	}
	return ProfileView{
		Protocol:   protocolV1,
		InstanceID: instanceID,
		URL:        base,
		Name:       system.ServerName,
		Title:      system.SiteTitle,
		LogoURL:    logoURL,
		Version:    version.Get().Version,
		Locale:     system.Locale,
	}, nil
}

func (s *Service) List(ctx context.Context, actor authz.Actor) ([]entity.ConnectPeer, error) {
	if err := authz.Authorize(actor, authz.ConnectRead, authz.Resource{}); err != nil {
		return nil, err
	}
	peers, err := s.peers.List(ctx)
	if err != nil {
		return nil, apierror.Internal(err)
	}
	return peers, nil
}

// Add validates the URL, reads the peer profile, and stores the peer. A peer
// is identified by instance_id; the URL is only its locator.
func (s *Service) Add(ctx context.Context, actor authz.Actor, rawURL string) (entity.ConnectPeer, error) {
	if err := authz.Authorize(actor, authz.ConnectCreate, authz.Resource{}); err != nil {
		return entity.ConnectPeer{}, err
	}
	base, err := s.normalizeURL(rawURL)
	if err != nil {
		return entity.ConnectPeer{}, err
	}
	if err := s.egress.ValidateURL(ctx, base); err != nil {
		return entity.ConnectPeer{}, apierror.InvalidField("url", err.Error())
	}
	profile, err := s.fetchVerifiedProfile(ctx, base)
	if err != nil {
		return entity.ConnectPeer{}, err
	}
	now := s.now().UTC()

	existing, err := s.peers.GetByInstanceID(ctx, profile.InstanceID)
	switch {
	case err == nil:
		return s.movePeer(ctx, existing, base, profile, now)
	case !errors.Is(err, entity.ErrNotFound):
		return entity.ConnectPeer{}, apierror.Internal(err)
	}

	if _, err := s.peers.GetByURL(ctx, base); err == nil {
		s.markIdentityChanged(ctx, base, now)
		return entity.ConnectPeer{}, apierror.Aborted(apierror.ReasonConflict,
			"url already belongs to a different instance_id; delete and re-add the peer after confirming")
	} else if !errors.Is(err, entity.ErrNotFound) {
		return entity.ConnectPeer{}, apierror.Internal(err)
	}

	peer := entity.ConnectPeer{
		Mutable:     entity.NewMutable(entity.NewConnectPeerID(), now),
		InstanceID:  profile.InstanceID,
		URL:         base,
		Name:        profile.Name,
		Description: profile.Description,
		LogoURL:     profile.LogoURL,
		Version:     profile.Version,
		Locale:      profile.Locale,
		Status:      entity.ConnectPeerOK,
		Enabled:     true,
		LastProbeAt: &now,
	}
	if err := s.peers.Create(ctx, peer); err != nil {
		if errors.Is(err, entity.ErrDuplicate) {
			return entity.ConnectPeer{}, apierror.AlreadyExists("connect peer", base)
		}
		return entity.ConnectPeer{}, apierror.Internal(err)
	}
	return peer, nil
}

// Delete removes the local subscription. There is no remote content to delete.
func (s *Service) Delete(ctx context.Context, actor authz.Actor, id entity.ConnectPeerID) error {
	if err := authz.Authorize(actor, authz.ConnectDelete, authz.Resource{}); err != nil {
		return err
	}
	if err := s.peers.Delete(ctx, id); err != nil {
		return peerRepoError(err, id)
	}
	return nil
}

// Probe refreshes the stored snapshot. A failed fetch is reported on the peer,
// not as an RPC error.
func (s *Service) Probe(ctx context.Context, actor authz.Actor, id entity.ConnectPeerID) (entity.ConnectPeer, error) {
	if err := authz.Authorize(actor, authz.ConnectProbe, authz.Resource{}); err != nil {
		return entity.ConnectPeer{}, err
	}
	current, err := s.peers.Get(ctx, id)
	if err != nil {
		return entity.ConnectPeer{}, peerRepoError(err, id)
	}
	now := s.now().UTC()
	if err := s.egress.ValidateURL(ctx, current.URL); err != nil {
		return s.recordProbe(ctx, current, entity.ConnectPeerError, err.Error(), now)
	}
	profile, err := s.profiles.FetchProfile(ctx, current.URL)
	if err != nil {
		return s.recordProbe(ctx, current, entity.ConnectPeerError, "profile fetch failed", now)
	}
	switch {
	case profile.Protocol != protocolV1:
		return s.recordProbe(ctx, current, entity.ConnectPeerError, "unsupported connect protocol", now)
	case profile.InstanceID != current.InstanceID:
		return s.recordProbe(ctx, current, entity.ConnectPeerIdentityChanged, "instance_id changed", now)
	}
	profileURL, err := s.normalizeURL(profile.URL)
	if err != nil || profileURL != current.URL {
		return s.recordProbe(ctx, current, entity.ConnectPeerError, "profile url does not match the stored url", now)
	}
	current.Name = profile.Name
	current.Description = profile.Description
	current.LogoURL = profile.LogoURL
	current.Version = profile.Version
	current.Locale = profile.Locale
	current.Status = entity.ConnectPeerOK
	current.LastError = ""
	current.LastProbeAt = &now
	current.UpdatedAt = now
	if err := s.peers.UpdateProfile(ctx, current); err != nil {
		return entity.ConnectPeer{}, peerRepoError(err, id)
	}
	return current, nil
}

func (s *Service) movePeer(ctx context.Context, existing entity.ConnectPeer, base string, profile PeerProfile, now time.Time) (entity.ConnectPeer, error) {
	if existing.URL != base {
		existing.URL = base
	}
	existing.Name = profile.Name
	existing.Description = profile.Description
	existing.LogoURL = profile.LogoURL
	existing.Version = profile.Version
	existing.Locale = profile.Locale
	existing.Status = entity.ConnectPeerOK
	existing.LastError = ""
	existing.LastProbeAt = &now
	existing.UpdatedAt = now
	if err := s.peers.UpdateProfile(ctx, existing); err != nil {
		if errors.Is(err, entity.ErrDuplicate) {
			return entity.ConnectPeer{}, apierror.AlreadyExists("connect peer", base)
		}
		return entity.ConnectPeer{}, peerRepoError(err, existing.ID)
	}
	return existing, nil
}

func (s *Service) markIdentityChanged(ctx context.Context, url string, now time.Time) {
	existing, err := s.peers.GetByURL(ctx, url)
	if err != nil {
		return
	}
	_ = s.peers.UpdateStatus(ctx, existing.ID, entity.ConnectPeerIdentityChanged,
		"a different instance_id now answers at this url", now)
}

func (s *Service) recordProbe(ctx context.Context, peer entity.ConnectPeer, status entity.ConnectPeerStatus, message string, now time.Time) (entity.ConnectPeer, error) {
	message = shortError(message)
	peer.Status = status
	peer.LastError = message
	peer.LastProbeAt = &now
	peer.UpdatedAt = now
	if err := s.peers.UpdateStatus(ctx, peer.ID, status, message, now); err != nil {
		if errors.Is(err, entity.ErrNotFound) {
			return entity.ConnectPeer{}, apierror.NotFound("connect peer", peer.ID.Format())
		}
		return entity.ConnectPeer{}, apierror.Internal(err)
	}
	return peer, nil
}

func (s *Service) normalizeURL(raw string) (string, error) {
	base, err := setting.NormalizeServerURL(raw)
	if err != nil {
		return "", apierror.InvalidField("url", err.Error())
	}
	return base, nil
}

func (s *Service) fetchVerifiedProfile(ctx context.Context, base string) (PeerProfile, error) {
	profile, err := s.profiles.FetchProfile(ctx, base)
	if err != nil {
		return PeerProfile{}, apierror.InvalidField("url", "could not read the peer profile")
	}
	if profile.Protocol != protocolV1 {
		return PeerProfile{}, apierror.InvalidField("url", "peer does not speak ech0-connect/1")
	}
	profile.InstanceID = strings.TrimSpace(profile.InstanceID)
	if profile.InstanceID == "" || len(profile.InstanceID) > 128 {
		return PeerProfile{}, apierror.InvalidField("url", "peer profile has no valid instance_id")
	}
	profileURL, err := s.normalizeURL(profile.URL)
	if err != nil || profileURL != base {
		return PeerProfile{}, apierror.InvalidField("url", "peer profile url does not match the fetched base")
	}
	return profile, nil
}

func shortError(message string) string {
	message = strings.TrimSpace(message)
	if len(message) > 200 {
		message = message[:200]
	}
	return message
}

func peerRepoError(err error, id entity.ConnectPeerID) error {
	switch {
	case errors.Is(err, entity.ErrNotFound):
		return apierror.NotFound("connect peer", id.Format())
	case errors.Is(err, entity.ErrDuplicate):
		return apierror.AlreadyExists("connect peer", id.Format())
	default:
		return apierror.Internal(fmt.Errorf("connect: peer %s: %w", id.Format(), err))
	}
}
