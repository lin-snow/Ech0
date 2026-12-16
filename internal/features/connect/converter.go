package connect

import (
	"google.golang.org/protobuf/types/known/timestamppb"

	"github.com/lin-snow/ech0/internal/apierror"
	"github.com/lin-snow/ech0/internal/entity"
	apipb "github.com/lin-snow/ech0/proto/gen/ech0/api/v1"
)

func parseConnectPeerID(raw string) (entity.ConnectPeerID, error) {
	id, ok := entity.ParseConnectPeerID(raw)
	if !ok {
		return entity.ConnectPeerID{}, apierror.InvalidField("id", "must be a connect peer id")
	}
	return id, nil
}

func toProtoProfile(view ProfileView) *apipb.ConnectProfile {
	return &apipb.ConnectProfile{
		Protocol:    view.Protocol,
		InstanceId:  view.InstanceID,
		Url:         view.URL,
		Name:        view.Name,
		Title:       view.Title,
		Description: view.Description,
		LogoUrl:     view.LogoURL,
		Version:     view.Version,
		Locale:      view.Locale,
	}
}

func toProtoPeer(peer entity.ConnectPeer) *apipb.ConnectPeer {
	out := &apipb.ConnectPeer{
		Id:          peer.ID.Format(),
		InstanceId:  peer.InstanceID,
		Url:         peer.URL,
		Name:        peer.Name,
		Description: peer.Description,
		LogoUrl:     peer.LogoURL,
		Version:     peer.Version,
		Locale:      peer.Locale,
		Enabled:     peer.Enabled,
		Status:      string(peer.Status),
		LastError:   peer.LastError,
		CreateTime:  timestamppb.New(peer.CreatedAt),
	}
	if peer.LastProbeAt != nil {
		out.LastProbeAt = timestamppb.New(*peer.LastProbeAt)
	}
	return out
}
