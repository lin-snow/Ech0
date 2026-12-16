package echo

import (
	"context"

	"google.golang.org/protobuf/types/known/emptypb"

	"github.com/lin-snow/ech0/internal/auth/authz"
	"github.com/lin-snow/ech0/internal/ratelimit"
	apipb "github.com/lin-snow/ech0/proto/gen/ech0/api/v1"
)

// TagHandler adapts TagService. The tag set is owned by the echo domain, so it
// shares that service; the RPC surface is its own.
type TagHandler struct {
	apipb.UnimplementedTagServiceServer
	svc     *EchoService
	limiter ratelimit.Limiter
}

func NewTagHandler(svc *EchoService, limiter ratelimit.Limiter) *TagHandler {
	return &TagHandler{svc: svc, limiter: limiter}
}

func (h *TagHandler) ListTags(ctx context.Context, _ *apipb.ListTagsRequest) (*apipb.ListTagsResponse, error) {
	tags, err := h.svc.ListTags(ctx, authz.ActorFrom(ctx))
	if err != nil {
		return nil, err
	}
	items := make([]*apipb.Tag, 0, len(tags))
	for _, tag := range tags {
		items = append(items, toProtoTag(tag))
	}
	return &apipb.ListTagsResponse{Tags: items}, nil
}

func (h *TagHandler) GetTag(ctx context.Context, req *apipb.GetTagRequest) (*apipb.Tag, error) {
	id, err := parseTagID(req.GetId())
	if err != nil {
		return nil, err
	}
	tag, err := h.svc.GetTag(ctx, authz.ActorFrom(ctx), id)
	if err != nil {
		return nil, err
	}
	return toProtoTag(tag), nil
}

func (h *TagHandler) CreateTag(ctx context.Context, req *apipb.CreateTagRequest) (*apipb.Tag, error) {
	if err := ratelimit.Charge(ctx, h.limiter, ratelimit.ScopeWriteUser); err != nil {
		return nil, err
	}
	tag, err := h.svc.CreateTag(ctx, authz.ActorFrom(ctx), req.GetTag().GetLabel())
	if err != nil {
		return nil, err
	}
	return toProtoTag(tag), nil
}

func (h *TagHandler) DeleteTag(ctx context.Context, req *apipb.DeleteTagRequest) (*emptypb.Empty, error) {
	if err := ratelimit.Charge(ctx, h.limiter, ratelimit.ScopeWriteUser); err != nil {
		return nil, err
	}
	id, err := parseTagID(req.GetId())
	if err != nil {
		return nil, err
	}
	if err := h.svc.DeleteTag(ctx, authz.ActorFrom(ctx), id); err != nil {
		return nil, err
	}
	return &emptypb.Empty{}, nil
}
