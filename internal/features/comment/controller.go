package comment

import (
	"context"
	"strings"
	"time"

	"google.golang.org/grpc/metadata"
	"google.golang.org/protobuf/types/known/durationpb"
	"google.golang.org/protobuf/types/known/emptypb"

	"github.com/lin-snow/ech0/internal/apierror"
	"github.com/lin-snow/ech0/internal/auth/authz"
	"github.com/lin-snow/ech0/internal/clientip"
	"github.com/lin-snow/ech0/internal/entity"
	"github.com/lin-snow/ech0/internal/ratelimit"
	apipb "github.com/lin-snow/ech0/proto/gen/ech0/api/v1"
)

func (h *Handler) ListComments(ctx context.Context, req *apipb.ListCommentsRequest) (*apipb.ListCommentsResponse, error) {
	id, err := parseEchoID(req.GetEchoId())
	if err != nil {
		return nil, err
	}
	comments, err := h.svc.ListEcho(ctx, authz.ActorFrom(ctx), id)
	if err != nil {
		return nil, err
	}
	out := make([]*apipb.Comment, 0, len(comments))
	for _, comment := range comments {
		out = append(out, toProtoComment(comment))
	}
	return &apipb.ListCommentsResponse{Comments: out}, nil
}

func (h *Handler) GetComment(ctx context.Context, req *apipb.GetCommentRequest) (*apipb.Comment, error) {
	id, err := parseCommentID(req.GetId())
	if err != nil {
		return nil, err
	}
	comment, err := h.svc.Get(ctx, authz.ActorFrom(ctx), id)
	if err != nil {
		return nil, err
	}
	return toProtoComment(comment), nil
}

func (h *Handler) QueryComments(ctx context.Context, req *apipb.QueryCommentsRequest) (*apipb.QueryCommentsResponse, error) {
	actor := authz.ActorFrom(ctx)
	echoID := ""
	if req.GetEchoId() != "" {
		id, err := parseEchoID(req.GetEchoId())
		if err != nil {
			return nil, err
		}
		echoID = id
	}

	// The moderation projection is the moderator's list view: it carries every
	// status, so the page sees pending comments before any filter is chosen. The
	// service admits it only for a moderator.
	if req.GetModeration() || req.GetStatus() != "" || req.GetSearch() != "" || req.Pinned != nil {
		page, err := h.svc.ListAdmin(ctx, actor, CommentListInput{
			PageSize:  req.GetPageSize(),
			PageToken: req.GetPageToken(),
			Status:    req.GetStatus(),
			EchoID:    echoID,
			Search:    req.GetSearch(),
			Pinned:    req.Pinned,
		})
		if err != nil {
			return nil, err
		}
		out := make([]*apipb.Comment, 0, len(page.Items))
		for _, comment := range page.Items {
			out = append(out, toProtoModerationComment(comment))
		}
		return &apipb.QueryCommentsResponse{Comments: out, NextPageToken: page.NextPageToken}, nil
	}

	if echoID != "" {
		comments, err := h.svc.ListEcho(ctx, actor, echoID)
		if err != nil {
			return nil, err
		}
		out := make([]*apipb.Comment, 0, len(comments))
		for _, comment := range comments {
			out = append(out, toProtoComment(comment))
		}
		return &apipb.QueryCommentsResponse{Comments: out}, nil
	}

	page, err := h.svc.List(ctx, actor, req.GetPageSize(), req.GetPageToken())
	if err != nil {
		return nil, err
	}
	out := make([]*apipb.Comment, 0, len(page.Items))
	for _, comment := range page.Items {
		out = append(out, toProtoComment(comment))
	}
	return &apipb.QueryCommentsResponse{Comments: out, NextPageToken: page.NextPageToken}, nil
}

func (h *Handler) IssueCommentForm(ctx context.Context, req *apipb.IssueCommentFormRequest) (*apipb.IssueCommentFormResponse, error) {
	id, err := parseEchoID(req.GetEchoId())
	if err != nil {
		return nil, err
	}
	ip, _ := commentClient(ctx)
	form, err := h.svc.Form(ctx, authz.ActorFrom(ctx), id, ip)
	if err != nil {
		return nil, err
	}
	return &apipb.IssueCommentFormResponse{Form: &apipb.CommentForm{
		EchoId:          form.EchoID,
		Enabled:         form.Enabled,
		RequireApproval: form.RequireApproval,
		CaptchaEnabled:  form.CaptchaEnabled,
		FormToken:       form.FormToken,
		MinSubmitDelay:  durationpb.New(time.Duration(form.MinSubmitMS) * time.Millisecond),
		MaxAge:          durationpb.New(time.Duration(form.MaxAgeSeconds) * time.Second),
	}}, nil
}

func (h *Handler) SubmitComment(ctx context.Context, req *apipb.SubmitCommentRequest) (*apipb.SubmitCommentResponse, error) {
	if err := ratelimit.Charge(ctx, h.limiter, ratelimit.ScopeWriteUser); err != nil {
		return nil, err
	}
	in := req.GetComment()
	if in == nil {
		return nil, apierror.InvalidField("comment", "is required")
	}
	echoID, err := parseEchoID(in.GetEchoId())
	if err != nil {
		return nil, err
	}
	parentID := ""
	if in.GetParentId() != "" {
		id, err := parseCommentID(in.GetParentId())
		if err != nil {
			return nil, err
		}
		parentID = id
	}
	ip, userAgent := commentClient(ctx)
	comment, err := h.svc.Create(ctx, authz.ActorFrom(ctx), CommentCreateInput{
		EchoID:        echoID,
		ParentID:      parentID,
		AuthorName:    in.GetAuthorName(),
		AuthorEmail:   req.GetAuthorEmail(),
		AuthorWebsite: in.GetAuthorWebsite(),
		Content:       in.GetContent(),
		FormToken:     req.GetFormToken(),
		Honeypot:      req.GetHoneypot(),
		CaptchaToken:  req.GetCaptchaToken(),
		ClientIP:      ip,
		UserAgent:     userAgent,
	})
	if err != nil {
		return nil, err
	}
	return &apipb.SubmitCommentResponse{Comment: toProtoComment(comment)}, nil
}

func (h *Handler) UpdateComment(ctx context.Context, req *apipb.UpdateCommentRequest) (*apipb.Comment, error) {
	if err := ratelimit.Charge(ctx, h.limiter, ratelimit.ScopeWriteUser); err != nil {
		return nil, err
	}
	in := req.GetComment()
	if in == nil {
		return nil, apierror.InvalidField("comment", "is required")
	}
	id, err := parseCommentID(req.GetId())
	if err != nil {
		return nil, err
	}
	paths, _ := maskPaths(req.GetUpdateMask(), "id", "version")
	if len(paths) != 1 {
		return nil, apierror.InvalidField("update_mask", "must name exactly one of status or pinned")
	}
	var comment entity.Comment
	switch paths[0] {
	case "status":
		comment, err = h.svc.UpdateStatus(ctx, authz.ActorFrom(ctx), id, req.GetStatus(), versionOf(in.GetVersion()))
	case "pinned":
		comment, err = h.svc.UpdatePinned(ctx, authz.ActorFrom(ctx), id, in.GetPinned(), versionOf(in.GetVersion()))
	default:
		return nil, apierror.InvalidField("update_mask", "must name exactly one of status or pinned")
	}
	if err != nil {
		return nil, err
	}
	return toProtoModerationComment(comment), nil
}

func (h *Handler) DeleteComment(ctx context.Context, req *apipb.DeleteCommentRequest) (*emptypb.Empty, error) {
	if err := ratelimit.Charge(ctx, h.limiter, ratelimit.ScopeWriteUser); err != nil {
		return nil, err
	}
	id, err := parseCommentID(req.GetId())
	if err != nil {
		return nil, err
	}
	if err := h.svc.Delete(ctx, authz.ActorFrom(ctx), id); err != nil {
		return nil, err
	}
	return &emptypb.Empty{}, nil
}

func (h *Handler) ModerateComments(ctx context.Context, req *apipb.ModerateCommentsRequest) (*apipb.ModerateCommentsResponse, error) {
	if err := ratelimit.Charge(ctx, h.limiter, ratelimit.ScopeWriteUser); err != nil {
		return nil, err
	}
	ids := make([]string, 0, len(req.GetIds()))
	for _, raw := range req.GetIds() {
		id, err := parseCommentID(raw)
		if err != nil {
			return nil, err
		}
		ids = append(ids, id)
	}
	comments, err := h.svc.BatchModerate(ctx, authz.ActorFrom(ctx), req.GetAction(), ids)
	if err != nil {
		return nil, err
	}
	out := make([]*apipb.Comment, 0, len(comments))
	for _, comment := range comments {
		out = append(out, toProtoModerationComment(comment))
	}
	return &apipb.ModerateCommentsResponse{Comments: out}, nil
}

// versionOf turns a resource version into an expected-version guard; zero means
// the caller did not ask for one.
func versionOf(version int64) *uint64 {
	if version <= 0 {
		return nil
	}
	expected := uint64(version)
	return &expected
}

func commentClient(ctx context.Context) (string, string) {
	ip := ""
	if addr, ok := clientip.FromContext(ctx); ok {
		ip = addr.String()
	}
	userAgent := ""
	if md, ok := metadata.FromIncomingContext(ctx); ok {
		for _, key := range []string{"grpcgateway-user-agent", "user-agent"} {
			if values := md.Get(key); len(values) > 0 && strings.TrimSpace(values[0]) != "" {
				userAgent = values[0]
				break
			}
		}
	}
	return ip, userAgent
}
