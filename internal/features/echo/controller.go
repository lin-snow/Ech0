package echo

import (
	"context"
	"strings"

	"google.golang.org/protobuf/types/known/emptypb"

	"github.com/lin-snow/ech0/internal/apierror"
	"github.com/lin-snow/ech0/internal/auth/authz"
	"github.com/lin-snow/ech0/internal/ratelimit"
	apipb "github.com/lin-snow/ech0/proto/gen/ech0/api/v1"
)

func (h *Handler) CreateEcho(ctx context.Context, req *apipb.CreateEchoRequest) (*apipb.Echo, error) {
	if err := ratelimit.Charge(ctx, h.limiter, ratelimit.ScopeWriteUser); err != nil {
		return nil, err
	}
	echo, err := h.svc.Create(ctx, authz.ActorFrom(ctx), fromProtoEcho(req.GetEcho()))
	if err != nil {
		return nil, err
	}
	return toProtoEcho(echo)
}

func (h *Handler) GetEcho(ctx context.Context, req *apipb.GetEchoRequest) (*apipb.Echo, error) {
	id, err := parseEchoID(req.GetId())
	if err != nil {
		return nil, err
	}
	echo, err := h.svc.Get(ctx, authz.ActorFrom(ctx), id)
	if err != nil {
		return nil, err
	}
	return toProtoEcho(echo)
}

func (h *Handler) UpdateEcho(ctx context.Context, req *apipb.UpdateEchoRequest) (*apipb.Echo, error) {
	if err := ratelimit.Charge(ctx, h.limiter, ratelimit.ScopeWriteUser); err != nil {
		return nil, err
	}
	id, err := parseEchoID(req.GetId())
	if err != nil {
		return nil, err
	}
	in := fromProtoEcho(req.GetEcho())
	in.Mask = req.GetUpdateMask().GetPaths()
	for _, path := range in.Mask {
		switch strings.TrimSpace(path) {
		case "kind", "status", "published_time", "create_time":
			return nil, apierror.InvalidField("update_mask", "field is not writable: "+path)
		}
	}
	echo, err := h.svc.Update(ctx, authz.ActorFrom(ctx), id, in, expectedVersion(versionPtr(req.GetEcho().GetVersion())))
	if err != nil {
		return nil, err
	}
	return toProtoEcho(echo)
}

func (h *Handler) AttachEchoFile(ctx context.Context, req *apipb.AttachEchoFileRequest) (*apipb.Echo, error) {
	if err := ratelimit.Charge(ctx, h.limiter, ratelimit.ScopeWriteUser); err != nil {
		return nil, err
	}
	id, err := parseEchoID(req.GetId())
	if err != nil {
		return nil, err
	}
	fileID, err := parseFileID(req.GetFileId())
	if err != nil {
		return nil, err
	}
	view, err := h.svc.PutAttachment(ctx, authz.ActorFrom(ctx), id, fileID, req.GetPosition(), expectedVersion(versionPtr(req.GetExpectedVersion())))
	if err != nil {
		return nil, err
	}
	return toProtoEcho(view)
}

func (h *Handler) DetachEchoFile(ctx context.Context, req *apipb.DetachEchoFileRequest) (*apipb.Echo, error) {
	if err := ratelimit.Charge(ctx, h.limiter, ratelimit.ScopeWriteUser); err != nil {
		return nil, err
	}
	id, err := parseEchoID(req.GetId())
	if err != nil {
		return nil, err
	}
	fileID, err := parseFileID(req.GetFileId())
	if err != nil {
		return nil, err
	}
	view, err := h.svc.DeleteAttachment(ctx, authz.ActorFrom(ctx), id, fileID, expectedVersion(versionPtr(req.GetExpectedVersion())))
	if err != nil {
		return nil, err
	}
	return toProtoEcho(view)
}

func (h *Handler) DeleteEcho(ctx context.Context, req *apipb.DeleteEchoRequest) (*emptypb.Empty, error) {
	if err := ratelimit.Charge(ctx, h.limiter, ratelimit.ScopeWriteUser); err != nil {
		return nil, err
	}
	id, err := parseEchoID(req.GetId())
	if err != nil {
		return nil, err
	}
	if err := h.svc.Delete(ctx, authz.ActorFrom(ctx), id); err != nil {
		return nil, err
	}
	return &emptypb.Empty{}, nil
}

func (h *Handler) PublishEcho(ctx context.Context, req *apipb.PublishEchoRequest) (*apipb.Echo, error) {
	if err := ratelimit.Charge(ctx, h.limiter, ratelimit.ScopeWriteUser); err != nil {
		return nil, err
	}
	id, err := parseEchoID(req.GetId())
	if err != nil {
		return nil, err
	}
	echo, err := h.svc.Publish(ctx, authz.ActorFrom(ctx), id)
	if err != nil {
		return nil, err
	}
	return toProtoEcho(echo)
}

func (h *Handler) UnpublishEcho(ctx context.Context, req *apipb.UnpublishEchoRequest) (*apipb.Echo, error) {
	if err := ratelimit.Charge(ctx, h.limiter, ratelimit.ScopeWriteUser); err != nil {
		return nil, err
	}
	id, err := parseEchoID(req.GetId())
	if err != nil {
		return nil, err
	}
	echo, err := h.svc.Unpublish(ctx, authz.ActorFrom(ctx), id)
	if err != nil {
		return nil, err
	}
	return toProtoEcho(echo)
}

func (h *Handler) SetEchoCover(ctx context.Context, req *apipb.SetEchoCoverRequest) (*apipb.Echo, error) {
	if err := ratelimit.Charge(ctx, h.limiter, ratelimit.ScopeWriteUser); err != nil {
		return nil, err
	}
	id, err := parseEchoID(req.GetId())
	if err != nil {
		return nil, err
	}
	fileID := ""
	if raw := strings.TrimSpace(req.GetFileId()); raw != "" {
		parsed, err := parseFileID(raw)
		if err != nil {
			return nil, err
		}
		fileID = parsed
	}
	echo, err := h.svc.SetCover(ctx, authz.ActorFrom(ctx), id, fileID)
	if err != nil {
		return nil, err
	}
	return toProtoEcho(echo)
}

func (h *Handler) ListEchoes(ctx context.Context, req *apipb.ListEchoesRequest) (*apipb.ListEchoesResponse, error) {
	tagIDs := make([]string, 0, len(req.GetTagIds()))
	for _, name := range req.GetTagIds() {
		id, err := parseTagID(name)
		if err != nil {
			return nil, err
		}
		tagIDs = append(tagIDs, id)
	}
	sortBy, sortOrder := parseEchoOrder(req.GetOrder())
	page, err := h.svc.List(ctx, authz.ActorFrom(ctx), EchoListInput{
		PageSize:       req.GetPageSize(),
		PageToken:      req.GetPageToken(),
		Search:         req.GetSearch(),
		TagIDs:         tagIDs,
		SortBy:         sortBy,
		SortOrder:      sortOrder,
		DateFrom:       timePtr(req.GetStartTime()),
		DateTo:         timePtr(req.GetEndTime()),
		Visibility:     req.GetVisibility(),
		Mine:           req.GetMine(),
		AuthorUsername: req.GetAuthorUsername(),
		Kind:           req.GetKind(),
		Status:         req.GetStatus(),
	})
	if err != nil {
		return nil, err
	}
	return h.echoPage(page)
}

// parseEchoOrder maps the AIP-132 order_by string onto the cursor key the
// store understands.
func parseEchoOrder(order string) (string, string) {
	fields := strings.Fields(strings.ToLower(order))
	if len(fields) == 0 {
		return "", ""
	}
	sortBy := fields[0]
	if sortBy == "create_time" {
		sortBy = "created_at" // wire name in the contract, column name below
	}
	sortOrder := "desc"
	if len(fields) > 1 {
		sortOrder = fields[1]
	}
	return sortBy, sortOrder
}

func (h *Handler) echoPage(page EchoPage) (*apipb.ListEchoesResponse, error) {
	items, err := echoViews(page.Items)
	if err != nil {
		return nil, err
	}
	return &apipb.ListEchoesResponse{Echoes: items, NextPageToken: page.NextPageToken}, nil
}

func echoViews(items []EchoView) ([]*apipb.Echo, error) {
	out := make([]*apipb.Echo, 0, len(items))
	for _, item := range items {
		view, err := toProtoEcho(item)
		if err != nil {
			return nil, err
		}
		out = append(out, view)
	}
	return out, nil
}

func (h *Handler) SampleEcho(ctx context.Context, req *apipb.SampleEchoRequest) (*apipb.SampleEchoResponse, error) {
	echo, err := h.svc.Random(ctx, authz.ActorFrom(ctx))
	if err != nil {
		return nil, err
	}
	view, err := toProtoEcho(echo)
	if err != nil {
		return nil, err
	}
	return &apipb.SampleEchoResponse{Echo: view}, nil
}

func (h *Handler) AddReaction(ctx context.Context, req *apipb.AddReactionRequest) (*apipb.Echo, error) {
	if err := h.chargeSocialWrite(ctx); err != nil {
		return nil, err
	}
	id, err := parseEchoID(req.GetId())
	if err != nil {
		return nil, err
	}
	if _, err := h.svc.AddReaction(ctx, authz.ActorFrom(ctx), id, req.GetReaction()); err != nil {
		return nil, err
	}
	echo, err := h.svc.Get(ctx, authz.ActorFrom(ctx), id)
	if err != nil {
		return nil, err
	}
	return toProtoEcho(echo)
}

func (h *Handler) RemoveReaction(ctx context.Context, req *apipb.RemoveReactionRequest) (*apipb.Echo, error) {
	if err := h.chargeSocialWrite(ctx); err != nil {
		return nil, err
	}
	id, err := parseEchoID(req.GetId())
	if err != nil {
		return nil, err
	}
	if _, err := h.svc.RemoveReaction(ctx, authz.ActorFrom(ctx), id, req.GetReaction()); err != nil {
		return nil, err
	}
	echo, err := h.svc.Get(ctx, authz.ActorFrom(ctx), id)
	if err != nil {
		return nil, err
	}
	return toProtoEcho(echo)
}

func (h *Handler) LikeEcho(ctx context.Context, req *apipb.LikeEchoRequest) (*apipb.Echo, error) {
	if err := h.chargeSocialWrite(ctx); err != nil {
		return nil, err
	}
	id, err := parseEchoID(req.GetId())
	if err != nil {
		return nil, err
	}
	view, err := h.svc.Like(ctx, authz.ActorFrom(ctx), id)
	if err != nil {
		return nil, err
	}
	return toProtoEcho(view)
}

func (h *Handler) UnlikeEcho(ctx context.Context, req *apipb.UnlikeEchoRequest) (*apipb.Echo, error) {
	if err := h.chargeSocialWrite(ctx); err != nil {
		return nil, err
	}
	id, err := parseEchoID(req.GetId())
	if err != nil {
		return nil, err
	}
	view, err := h.svc.Unlike(ctx, authz.ActorFrom(ctx), id)
	if err != nil {
		return nil, err
	}
	return toProtoEcho(view)
}

func (h *Handler) ListEchoLikes(ctx context.Context, req *apipb.ListEchoLikesRequest) (*apipb.ListEchoLikesResponse, error) {
	id, err := parseEchoID(req.GetId())
	if err != nil {
		return nil, err
	}
	page, err := h.svc.ListLikes(ctx, authz.ActorFrom(ctx), id, req.GetPageSize(), req.GetPageToken())
	if err != nil {
		return nil, err
	}
	actors := make([]*apipb.LikeActor, 0, len(page.Actors))
	for _, actor := range page.Actors {
		actors = append(actors, toProtoLikeActor(actor))
	}
	return &apipb.ListEchoLikesResponse{
		Actors:        actors,
		VisitorCount:  int32(page.VisitorCount),
		NextPageToken: page.NextPageToken,
	}, nil
}
