package repository

import (
	"context"
	"fmt"
	"time"

	"github.com/lin-snow/ech0/internal/db/sqlcgen"
	"github.com/lin-snow/ech0/internal/entity"
)

// ConnectPeers is the subscription list. It stores the remote profile
// snapshot and probe state; peer Echoes are never stored.
type ConnectPeers struct{ kernel }

func (r *ConnectPeers) Create(ctx context.Context, peer entity.ConnectPeer) error {
	return wrap(r.q.CreateConnectPeer(ctx, sqlcgen.CreateConnectPeerParams{
		ID:          peer.ID.String(),
		InstanceID:  peer.InstanceID,
		Url:         peer.URL,
		Name:        peer.Name,
		Description: peer.Description,
		LogoUrl:     peer.LogoURL,
		Version:     peer.Version,
		Locale:      peer.Locale,
		Status:      string(peer.Status),
		LastError:   peer.LastError,
		Enabled:     boolInt(peer.Enabled),
		LastProbeAt: millis(peer.LastProbeAt),
		CreatedAt:   peer.CreatedAt.UnixMilli(),
		UpdatedAt:   peer.UpdatedAt.UnixMilli(),
	}))
}

func (r *ConnectPeers) Get(ctx context.Context, id entity.ConnectPeerID) (entity.ConnectPeer, error) {
	row, err := r.q.GetConnectPeer(ctx, id.String())
	if err != nil {
		return entity.ConnectPeer{}, wrap(err)
	}
	return connectPeerFromRow(row)
}

func (r *ConnectPeers) GetByURL(ctx context.Context, url string) (entity.ConnectPeer, error) {
	row, err := r.q.GetConnectPeerByURL(ctx, url)
	if err != nil {
		return entity.ConnectPeer{}, wrap(err)
	}
	return connectPeerFromRow(row)
}

func (r *ConnectPeers) GetByInstanceID(ctx context.Context, instanceID string) (entity.ConnectPeer, error) {
	row, err := r.q.GetConnectPeerByInstanceID(ctx, instanceID)
	if err != nil {
		return entity.ConnectPeer{}, wrap(err)
	}
	return connectPeerFromRow(row)
}

func (r *ConnectPeers) List(ctx context.Context) ([]entity.ConnectPeer, error) {
	rows, err := r.q.ListConnectPeers(ctx)
	if err != nil {
		return nil, wrap(err)
	}
	return connectPeersFromRows(rows)
}

func (r *ConnectPeers) ListEnabled(ctx context.Context) ([]entity.ConnectPeer, error) {
	rows, err := r.q.ListEnabledConnectPeers(ctx)
	if err != nil {
		return nil, wrap(err)
	}
	return connectPeersFromRows(rows)
}

func (r *ConnectPeers) UpdateProfile(ctx context.Context, peer entity.ConnectPeer) error {
	rows, err := r.q.UpdateConnectPeerProfile(ctx, sqlcgen.UpdateConnectPeerProfileParams{
		Url:         peer.URL,
		Name:        peer.Name,
		Description: peer.Description,
		LogoUrl:     peer.LogoURL,
		Version:     peer.Version,
		Locale:      peer.Locale,
		Status:      string(peer.Status),
		LastError:   peer.LastError,
		LastProbeAt: millis(peer.LastProbeAt),
		UpdatedAt:   peer.UpdatedAt.UnixMilli(),
		ID:          peer.ID.String(),
	})
	if err != nil {
		return wrap(err)
	}
	if rows == 0 {
		return entity.ErrNotFound
	}
	return nil
}

func (r *ConnectPeers) UpdateStatus(ctx context.Context, id entity.ConnectPeerID, status entity.ConnectPeerStatus, lastError string, at time.Time) error {
	rows, err := r.q.UpdateConnectPeerStatus(ctx, sqlcgen.UpdateConnectPeerStatusParams{
		Status:      string(status),
		LastError:   lastError,
		LastProbeAt: millis(&at),
		UpdatedAt:   at.UnixMilli(),
		ID:          id.String(),
	})
	if err != nil {
		return wrap(err)
	}
	if rows == 0 {
		return entity.ErrNotFound
	}
	return nil
}

func (r *ConnectPeers) Delete(ctx context.Context, id entity.ConnectPeerID) error {
	rows, err := r.q.DeleteConnectPeer(ctx, id.String())
	if err != nil {
		return wrap(err)
	}
	if rows == 0 {
		return entity.ErrNotFound
	}
	return nil
}

func connectPeersFromRows(rows []sqlcgen.ConnectPeer) ([]entity.ConnectPeer, error) {
	out := make([]entity.ConnectPeer, 0, len(rows))
	for _, row := range rows {
		peer, err := connectPeerFromRow(row)
		if err != nil {
			return nil, err
		}
		out = append(out, peer)
	}
	return out, nil
}

func connectPeerFromRow(row sqlcgen.ConnectPeer) (entity.ConnectPeer, error) {
	id, ok := entity.ParseConnectPeerID(row.ID)
	if !ok {
		return entity.ConnectPeer{}, fmt.Errorf("connect: invalid stored id %q", row.ID)
	}
	status := entity.ConnectPeerStatus(row.Status)
	if !status.Valid() {
		return entity.ConnectPeer{}, fmt.Errorf("connect: invalid stored status %q", row.Status)
	}
	return entity.ConnectPeer{
		Mutable: entity.Mutable[entity.ConnectPeerID]{
			Base:      entity.Base[entity.ConnectPeerID]{ID: id, CreatedAt: time.UnixMilli(row.CreatedAt).UTC()},
			UpdatedAt: time.UnixMilli(row.UpdatedAt).UTC(),
			Version:   1,
		},
		InstanceID:  row.InstanceID,
		URL:         row.Url,
		Name:        row.Name,
		Description: row.Description,
		LogoURL:     row.LogoUrl,
		Version:     row.Version,
		Locale:      row.Locale,
		Status:      status,
		LastError:   row.LastError,
		Enabled:     row.Enabled != 0,
		LastProbeAt: timeOf(row.LastProbeAt),
	}, nil
}
