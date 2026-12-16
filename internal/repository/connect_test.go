package repository_test

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/lin-snow/ech0/internal/entity"
)

func newTestConnectPeer(t *testing.T, instanceID, url string) entity.ConnectPeer {
	t.Helper()
	now := time.Now().UTC().Truncate(time.Microsecond)
	return entity.ConnectPeer{
		Mutable:     entity.NewMutable(entity.NewConnectPeerID(), now),
		InstanceID:  instanceID,
		URL:         url,
		Name:        "peer",
		Status:      entity.ConnectPeerOK,
		Enabled:     true,
		LastProbeAt: &now,
	}
}

func TestConnectPeerCRUD(t *testing.T) {
	store := newTestStore(t)
	ctx := context.Background()

	peer := newTestConnectPeer(t, "ins_a", "https://a.test")
	if err := store.ConnectPeers.Create(ctx, peer); err != nil {
		t.Fatalf("create: %v", err)
	}
	if err := store.ConnectPeers.Create(ctx, newTestConnectPeer(t, "ins_a", "https://b.test")); !errors.Is(err, entity.ErrDuplicate) {
		t.Fatalf("duplicate instance_id = %v", err)
	}
	if err := store.ConnectPeers.Create(ctx, newTestConnectPeer(t, "ins_b", "https://a.test")); !errors.Is(err, entity.ErrDuplicate) {
		t.Fatalf("duplicate url = %v", err)
	}

	got, err := store.ConnectPeers.GetByInstanceID(ctx, "ins_a")
	if err != nil || got.ID != peer.ID {
		t.Fatalf("by instance = %v, %v", got.ID, err)
	}
	got, err = store.ConnectPeers.GetByURL(ctx, "https://a.test")
	if err != nil || got.ID != peer.ID {
		t.Fatalf("by url = %v, %v", got.ID, err)
	}

	peer.URL = "https://a2.test"
	peer.Name = "moved"
	peer.LastProbeAt = nil
	if err := store.ConnectPeers.UpdateProfile(ctx, peer); err != nil {
		t.Fatalf("update profile: %v", err)
	}
	got, _ = store.ConnectPeers.Get(ctx, peer.ID)
	if got.URL != "https://a2.test" || got.Name != "moved" || got.LastProbeAt != nil {
		t.Fatalf("updated peer = %+v", got)
	}

	at := time.Now().UTC()
	if err := store.ConnectPeers.UpdateStatus(ctx, peer.ID, entity.ConnectPeerError, "boom", at); err != nil {
		t.Fatalf("update status: %v", err)
	}
	got, _ = store.ConnectPeers.Get(ctx, peer.ID)
	if got.Status != entity.ConnectPeerError || got.LastError != "boom" {
		t.Fatalf("status = %q/%q", got.Status, got.LastError)
	}

	enabled, err := store.ConnectPeers.ListEnabled(ctx)
	if err != nil || len(enabled) != 1 {
		t.Fatalf("list enabled = %d, %v", len(enabled), err)
	}

	if err := store.ConnectPeers.Delete(ctx, peer.ID); err != nil {
		t.Fatalf("delete: %v", err)
	}
	if _, err := store.ConnectPeers.Get(ctx, peer.ID); !errors.Is(err, entity.ErrNotFound) {
		t.Fatalf("get after delete = %v", err)
	}
	if err := store.ConnectPeers.Delete(ctx, peer.ID); !errors.Is(err, entity.ErrNotFound) {
		t.Fatalf("second delete = %v", err)
	}
}
