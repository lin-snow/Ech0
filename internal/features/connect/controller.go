package connect

import (
	"context"

	"google.golang.org/protobuf/types/known/emptypb"

	"github.com/lin-snow/ech0/internal/auth/authz"
	"github.com/lin-snow/ech0/internal/ratelimit"
	apipb "github.com/lin-snow/ech0/proto/gen/ech0/api/v1"
)

func (h *Handler) GetConnectProfile(ctx context.Context, _ *apipb.GetConnectProfileRequest) (*apipb.ConnectProfile, error) {
	view, err := h.svc.Profile(ctx)
	if err != nil {
		return nil, err
	}
	// The gateway adds Cache-Control when it sees a ConnectProfile; see server/api.
	return toProtoProfile(view), nil
}

func (h *Handler) ListConnectPeers(ctx context.Context, _ *apipb.ListConnectPeersRequest) (*apipb.ListConnectPeersResponse, error) {
	peers, err := h.svc.List(ctx, authz.ActorFrom(ctx))
	if err != nil {
		return nil, err
	}
	views := make([]*apipb.ConnectPeer, 0, len(peers))
	for _, peer := range peers {
		views = append(views, toProtoPeer(peer))
	}
	return &apipb.ListConnectPeersResponse{Peers: views}, nil
}

func (h *Handler) AddConnectPeer(ctx context.Context, req *apipb.AddConnectPeerRequest) (*apipb.ConnectPeer, error) {
	if err := ratelimit.Charge(ctx, h.limiter, ratelimit.ScopeConnectUser); err != nil {
		return nil, err
	}
	peer, err := h.svc.Add(ctx, authz.ActorFrom(ctx), req.GetUrl())
	if err != nil {
		return nil, err
	}
	return toProtoPeer(peer), nil
}

func (h *Handler) DeleteConnectPeer(ctx context.Context, req *apipb.DeleteConnectPeerRequest) (*emptypb.Empty, error) {
	id, err := parseConnectPeerID(req.GetId())
	if err != nil {
		return nil, err
	}
	if err := h.svc.Delete(ctx, authz.ActorFrom(ctx), id); err != nil {
		return nil, err
	}
	return &emptypb.Empty{}, nil
}

func (h *Handler) ProbeConnectPeer(ctx context.Context, req *apipb.ProbeConnectPeerRequest) (*apipb.ConnectPeer, error) {
	if err := ratelimit.Charge(ctx, h.limiter, ratelimit.ScopeConnectUser); err != nil {
		return nil, err
	}
	id, err := parseConnectPeerID(req.GetId())
	if err != nil {
		return nil, err
	}
	peer, err := h.svc.Probe(ctx, authz.ActorFrom(ctx), id)
	if err != nil {
		return nil, err
	}
	return toProtoPeer(peer), nil
}
