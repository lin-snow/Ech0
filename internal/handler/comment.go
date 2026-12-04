package handler

import (
	"context"
	"strings"

	"google.golang.org/grpc/metadata"
	"google.golang.org/protobuf/types/known/emptypb"
	"google.golang.org/protobuf/types/known/timestamppb"

	"github.com/lin-snow/ech0/internal/apierror"
	"github.com/lin-snow/ech0/internal/clientip"
	"github.com/lin-snow/ech0/internal/entity"
	"github.com/lin-snow/ech0/internal/service"
	apipb "github.com/lin-snow/ech0/proto/gen/api"
)

func (h *APIHandler) ListEchoComments(ctx context.Context, req *apipb.ListEchoCommentsRequest) (*apipb.ListEchoCommentsResponse, error) {
	commentSvc, err := h.commentService()
	if err != nil {
		return nil, err
	}
	comments, err := commentSvc.ListEcho(ctx, actorFrom(ctx), req.GetEchoId())
	if err != nil {
		return nil, err
	}
	items := make([]*apipb.Comment, 0, len(comments))
	for _, comment := range comments {
		items = append(items, commentView(comment))
	}
	return &apipb.ListEchoCommentsResponse{Items: items}, nil
}

func (h *APIHandler) ListComments(ctx context.Context, req *apipb.ListCommentsRequest) (*apipb.ListCommentsResponse, error) {
	commentSvc, err := h.commentService()
	if err != nil {
		return nil, err
	}
	page, err := commentSvc.List(ctx, actorFrom(ctx), req.GetPageSize(), req.GetPageToken())
	if err != nil {
		return nil, err
	}
	items := make([]*apipb.Comment, 0, len(page.Items))
	for _, comment := range page.Items {
		items = append(items, commentView(comment))
	}
	return &apipb.ListCommentsResponse{Items: items, NextPageToken: page.NextPageToken}, nil
}

func (h *APIHandler) ListAdminComments(ctx context.Context, req *apipb.ListAdminCommentsRequest) (*apipb.ListAdminCommentsResponse, error) {
	commentSvc, err := h.commentService()
	if err != nil {
		return nil, err
	}
	page, err := commentSvc.ListAdmin(ctx, actorFrom(ctx), service.CommentListInput{
		PageSize:  req.GetPageSize(),
		PageToken: req.GetPageToken(),
		Status:    req.GetStatus(),
		EchoID:    req.GetEchoId(),
		Search:    req.GetSearch(),
		Hot:       req.Hot,
	})
	if err != nil {
		return nil, err
	}
	items := make([]*apipb.AdminComment, 0, len(page.Items))
	for _, comment := range page.Items {
		items = append(items, adminCommentView(comment))
	}
	return &apipb.ListAdminCommentsResponse{Items: items, NextPageToken: page.NextPageToken}, nil
}

func (h *APIHandler) GetCommentForm(ctx context.Context, req *apipb.GetCommentFormRequest) (*apipb.CommentForm, error) {
	commentSvc, err := h.commentService()
	if err != nil {
		return nil, err
	}
	ip, _ := commentClient(ctx)
	form, err := commentSvc.Form(ctx, actorFrom(ctx), req.GetEchoId(), ip)
	if err != nil {
		return nil, err
	}
	return &apipb.CommentForm{
		EchoId:          form.EchoID,
		Enabled:         form.Enabled,
		RequireApproval: form.RequireApproval,
		CaptchaEnabled:  form.CaptchaEnabled,
		FormToken:       form.FormToken,
		MinSubmitMs:     form.MinSubmitMS,
		MaxAgeSeconds:   form.MaxAgeSeconds,
	}, nil
}

func (h *APIHandler) CreateComment(ctx context.Context, req *apipb.CreateCommentRequest) (*apipb.CreateCommentResponse, error) {
	if err := h.limitWrite(ctx); err != nil {
		return nil, err
	}
	commentSvc, err := h.commentService()
	if err != nil {
		return nil, err
	}
	ip, userAgent := commentClient(ctx)
	in := req.GetComment()
	comment, err := commentSvc.Create(ctx, actorFrom(ctx), service.CommentCreateInput{
		EchoID:        in.GetEchoId(),
		ParentID:      in.GetParentId(),
		AuthorName:    in.GetAuthorName(),
		AuthorEmail:   in.GetAuthorEmail(),
		AuthorWebsite: in.GetAuthorWebsite(),
		Content:       in.GetContent(),
		FormToken:     in.GetFormToken(),
		Honeypot:      in.GetHoneypot(),
		CaptchaToken:  in.GetCaptchaToken(),
		ClientIP:      ip,
		UserAgent:     userAgent,
	})
	if err != nil {
		return nil, err
	}
	return &apipb.CreateCommentResponse{Comment: commentView(comment)}, nil
}

func (h *APIHandler) UpdateCommentStatus(ctx context.Context, req *apipb.UpdateCommentStatusRequest) (*apipb.UpdateCommentStatusResponse, error) {
	if err := h.limitWrite(ctx); err != nil {
		return nil, err
	}
	commentSvc, err := h.commentService()
	if err != nil {
		return nil, err
	}
	comment, err := commentSvc.UpdateStatus(ctx, actorFrom(ctx), req.GetId(), req.GetStatus(), req.ExpectedVersion)
	if err != nil {
		return nil, err
	}
	return &apipb.UpdateCommentStatusResponse{Comment: adminCommentView(comment)}, nil
}

func (h *APIHandler) UpdateCommentHot(ctx context.Context, req *apipb.UpdateCommentHotRequest) (*apipb.UpdateCommentHotResponse, error) {
	if err := h.limitWrite(ctx); err != nil {
		return nil, err
	}
	commentSvc, err := h.commentService()
	if err != nil {
		return nil, err
	}
	comment, err := commentSvc.UpdateHot(ctx, actorFrom(ctx), req.GetId(), req.GetHot(), req.ExpectedVersion)
	if err != nil {
		return nil, err
	}
	return &apipb.UpdateCommentHotResponse{Comment: commentView(comment)}, nil
}

func (h *APIHandler) DeleteComment(ctx context.Context, req *apipb.DeleteCommentRequest) (*emptypb.Empty, error) {
	if err := h.limitWrite(ctx); err != nil {
		return nil, err
	}
	commentSvc, err := h.commentService()
	if err != nil {
		return nil, err
	}
	if err := commentSvc.Delete(ctx, actorFrom(ctx), req.GetId()); err != nil {
		return nil, err
	}
	return &emptypb.Empty{}, nil
}

func (h *APIHandler) BatchUpdateComments(ctx context.Context, req *apipb.BatchUpdateCommentsRequest) (*emptypb.Empty, error) {
	if err := h.limitWrite(ctx); err != nil {
		return nil, err
	}
	commentSvc, err := h.commentService()
	if err != nil {
		return nil, err
	}
	if err := commentSvc.Batch(ctx, actorFrom(ctx), req.GetAction(), req.GetIds()); err != nil {
		return nil, err
	}
	return &emptypb.Empty{}, nil
}

func (h *APIHandler) commentService() (*service.CommentService, error) {
	svc := h.svc.Comment()
	if svc == nil {
		return nil, apierror.Unimplemented("comment service is not configured")
	}
	return svc, nil
}

func commentView(comment entity.Comment) *apipb.Comment {
	view := &apipb.Comment{
		Id:            comment.ID.Format(),
		EchoId:        comment.EchoID.Format(),
		AuthorName:    comment.AuthorName,
		AuthorWebsite: comment.AuthorWebsite,
		Content:       comment.Content,
		Source:        string(comment.Source),
		Hot:           comment.Hot,
		Deleted:       comment.Deleted(),
		CreatedAt:     timestamppb.New(comment.CreatedAt),
		UpdatedAt:     timestamppb.New(comment.UpdatedAt),
		Version:       comment.Version,
	}
	if comment.ParentID != nil {
		view.ParentId = comment.ParentID.Format()
	}
	return view
}

func adminCommentView(comment entity.Comment) *apipb.AdminComment {
	view := &apipb.AdminComment{
		Comment:     commentView(comment),
		Status:      string(comment.Status),
		AuthorEmail: comment.AuthorEmail,
		IpHash:      comment.IPHash,
		UserAgent:   comment.UserAgent,
	}
	if comment.AuthorID != nil {
		view.AuthorId = comment.AuthorID.Format()
	}
	return view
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
