package connect

import (
	"context"
	"errors"
	"net/http"
	"testing"
	"time"

	"github.com/lin-snow/ech0/internal/auth"
	"github.com/lin-snow/ech0/internal/auth/authz"
	"github.com/lin-snow/ech0/internal/egress"
	"github.com/lin-snow/ech0/internal/entity"
	"github.com/lin-snow/ech0/internal/setting"
)

type fakePeerStore struct {
	items  map[entity.ConnectPeerID]entity.ConnectPeer
	create error
}

func newFakePeerStore(peers ...entity.ConnectPeer) *fakePeerStore {
	store := &fakePeerStore{items: make(map[entity.ConnectPeerID]entity.ConnectPeer)}
	for _, peer := range peers {
		store.items[peer.ID] = peer
	}
	return store
}

func (s *fakePeerStore) Create(_ context.Context, peer entity.ConnectPeer) error {
	if s.create != nil {
		return s.create
	}
	if _, ok := s.items[peer.ID]; ok {
		return entity.ErrDuplicate
	}
	s.items[peer.ID] = peer
	return nil
}

func (s *fakePeerStore) Get(_ context.Context, id entity.ConnectPeerID) (entity.ConnectPeer, error) {
	peer, ok := s.items[id]
	if !ok {
		return entity.ConnectPeer{}, entity.ErrNotFound
	}
	return peer, nil
}

func (s *fakePeerStore) GetByURL(_ context.Context, url string) (entity.ConnectPeer, error) {
	for _, peer := range s.items {
		if peer.URL == url {
			return peer, nil
		}
	}
	return entity.ConnectPeer{}, entity.ErrNotFound
}

func (s *fakePeerStore) GetByInstanceID(_ context.Context, instanceID string) (entity.ConnectPeer, error) {
	for _, peer := range s.items {
		if peer.InstanceID == instanceID {
			return peer, nil
		}
	}
	return entity.ConnectPeer{}, entity.ErrNotFound
}

func (s *fakePeerStore) List(context.Context) ([]entity.ConnectPeer, error) {
	out := make([]entity.ConnectPeer, 0, len(s.items))
	for _, peer := range s.items {
		out = append(out, peer)
	}
	return out, nil
}

func (s *fakePeerStore) ListEnabled(context.Context) ([]entity.ConnectPeer, error) {
	out := make([]entity.ConnectPeer, 0, len(s.items))
	for _, peer := range s.items {
		if peer.Enabled {
			out = append(out, peer)
		}
	}
	return out, nil
}

func (s *fakePeerStore) UpdateProfile(_ context.Context, peer entity.ConnectPeer) error {
	if _, ok := s.items[peer.ID]; !ok {
		return entity.ErrNotFound
	}
	s.items[peer.ID] = peer
	return nil
}

func (s *fakePeerStore) UpdateStatus(_ context.Context, id entity.ConnectPeerID, status entity.ConnectPeerStatus, lastError string, at time.Time) error {
	peer, ok := s.items[id]
	if !ok {
		return entity.ErrNotFound
	}
	peer.Status = status
	peer.LastError = lastError
	peer.LastProbeAt = &at
	s.items[id] = peer
	return nil
}

func (s *fakePeerStore) Delete(_ context.Context, id entity.ConnectPeerID) error {
	if _, ok := s.items[id]; !ok {
		return entity.ErrNotFound
	}
	delete(s.items, id)
	return nil
}

type fakeInstances struct {
	id string
	ok bool
}

func (f fakeInstances) InstanceID(context.Context, time.Time) (string, bool, error) {
	return f.id, f.ok, nil
}

type fakeSite struct {
	system setting.System
	err    error
}

func (f fakeSite) System() (setting.System, error) { return f.system, f.err }

type fakeEgress struct {
	client *http.Client
	err    error
}

func (f fakeEgress) Client(egress.Profile) *http.Client { return f.client }

func (f fakeEgress) ValidateURL(context.Context, string) error { return f.err }

type fakeProfiles struct {
	profile PeerProfile
	err     error
}

func (f fakeProfiles) FetchProfile(context.Context, string) (PeerProfile, error) {
	return f.profile, f.err
}

func adminActor() authz.Actor {
	return authz.NewActor(auth.IdentityFromCredential(entity.CredentialRecord{
		Credential: entity.Credential{
			UserID:   entity.UserID{1},
			Kind:     entity.CredentialKindSession,
			Audience: "web",
		},
		Role:   entity.UserRoleAdmin,
		Status: entity.UserStatusActive,
	}))
}

func testService(peers *fakePeerStore, instances fakeInstances, site fakeSite, profiles fakeProfiles) *Service {
	return NewService(peers, instances, site, fakeEgress{client: http.DefaultClient}, profiles)
}

func TestProfileComposesInstanceIdentity(t *testing.T) {
	svc := testService(newFakePeerStore(), fakeInstances{id: "ins_abc", ok: true}, fakeSite{
		system: setting.System{
			SiteTitle:  "Site",
			ServerName: "Peer",
			ServerURL:  "https://peer.test/",
			LogoFile:   "file_1",
			Locale:     "zh-CN",
		},
	}, fakeProfiles{})

	view, err := svc.Profile(context.Background())
	if err != nil {
		t.Fatalf("profile: %v", err)
	}
	if view.Protocol != protocolV1 || view.InstanceID != "ins_abc" {
		t.Fatalf("protocol/instance = %q/%q", view.Protocol, view.InstanceID)
	}
	if view.URL != "https://peer.test" {
		t.Fatalf("url = %q", view.URL)
	}
	if view.LogoURL != "https://peer.test/files/file_1/content" {
		t.Fatalf("logo = %q", view.LogoURL)
	}
	if view.Name != "Peer" || view.Title != "Site" || view.Locale != "zh-CN" {
		t.Fatalf("identity = %+v", view)
	}
}

func TestProfileRequiresSetupAndServerURL(t *testing.T) {
	svc := testService(newFakePeerStore(), fakeInstances{}, fakeSite{system: setting.System{ServerURL: "https://peer.test"}}, fakeProfiles{})
	if _, err := svc.Profile(context.Background()); err == nil {
		t.Fatal("profile without instance id should fail")
	}

	svc = testService(newFakePeerStore(), fakeInstances{id: "ins_abc", ok: true}, fakeSite{}, fakeProfiles{})
	if _, err := svc.Profile(context.Background()); err == nil {
		t.Fatal("profile without server_url should fail")
	}
}

func TestAddRejectsUnknownProtocolAndURLMismatch(t *testing.T) {
	peers := newFakePeerStore()
	base := "https://peer.test"
	svc := testService(peers, fakeInstances{}, fakeSite{}, fakeProfiles{profile: PeerProfile{
		Protocol: "other/1", InstanceID: "ins_remote", URL: base,
	}})
	if _, err := svc.Add(context.Background(), adminActor(), base); err == nil {
		t.Fatal("unknown protocol should be rejected")
	}

	svc = testService(peers, fakeInstances{}, fakeSite{}, fakeProfiles{profile: PeerProfile{
		Protocol: protocolV1, InstanceID: "ins_remote", URL: "https://other.test",
	}})
	if _, err := svc.Add(context.Background(), adminActor(), base); err == nil {
		t.Fatal("url mismatch should be rejected")
	}
}

func TestAddMovesSameInstanceAndRefusesNewIdentityAtSameURL(t *testing.T) {
	base := "https://peer.test"
	peers := newFakePeerStore()
	profiles := fakeProfiles{profile: PeerProfile{
		Protocol: protocolV1, InstanceID: "ins_remote", URL: base, Name: "A",
	}}
	svc := testService(peers, fakeInstances{}, fakeSite{}, profiles)

	first, err := svc.Add(context.Background(), adminActor(), base)
	if err != nil {
		t.Fatalf("add: %v", err)
	}

	moved := "https://peer.test/new"
	profiles = fakeProfiles{profile: PeerProfile{
		Protocol: protocolV1, InstanceID: "ins_remote", URL: moved, Name: "B",
	}}
	svc = testService(peers, fakeInstances{}, fakeSite{}, profiles)
	updated, err := svc.Add(context.Background(), adminActor(), moved)
	if err != nil {
		t.Fatalf("move: %v", err)
	}
	if updated.ID != first.ID || updated.URL != moved || updated.Name != "B" {
		t.Fatalf("moved peer = %+v", updated)
	}

	profiles = fakeProfiles{profile: PeerProfile{
		Protocol: protocolV1, InstanceID: "ins_other", URL: moved, Name: "C",
	}}
	svc = testService(peers, fakeInstances{}, fakeSite{}, profiles)
	if _, err := svc.Add(context.Background(), adminActor(), moved); err == nil {
		t.Fatal("a new instance at the same url must be refused")
	}
	stored, _ := peers.Get(context.Background(), first.ID)
	if stored.Status != entity.ConnectPeerIdentityChanged {
		t.Fatalf("status = %q", stored.Status)
	}
}

func TestProbeFailureIsReportedOnThePeer(t *testing.T) {
	peer := entity.ConnectPeer{
		Mutable:    entity.NewMutable(entity.NewConnectPeerID(), time.Now().UTC()),
		InstanceID: "ins_remote",
		URL:        "https://peer.test",
		Status:     entity.ConnectPeerOK,
		Enabled:    true,
	}
	peers := newFakePeerStore(peer)
	svc := testService(peers, fakeInstances{}, fakeSite{}, fakeProfiles{err: errors.New("boom")})

	got, err := svc.Probe(context.Background(), adminActor(), peer.ID)
	if err != nil {
		t.Fatalf("probe: %v", err)
	}
	if got.Status != entity.ConnectPeerError || got.LastError == "" {
		t.Fatalf("probe result = %+v", got)
	}
	stored, _ := peers.Get(context.Background(), peer.ID)
	if stored.Status != entity.ConnectPeerError {
		t.Fatalf("stored status = %q", stored.Status)
	}
}
