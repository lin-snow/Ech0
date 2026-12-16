package mcp

import (
	"context"

	sdkmcp "github.com/modelcontextprotocol/go-sdk/mcp"
	"google.golang.org/protobuf/types/known/fieldmaskpb"

	apipb "github.com/lin-snow/ech0/proto/gen/ech0/api/v1"
)

type commentsListIn struct {
	EchoID string `json:"echo_id" jsonschema:"echo name"`
}

type commentsFormIn struct {
	EchoID string `json:"echo_id" jsonschema:"echo name"`
}

type commentsCreateIn struct {
	EchoID        string `json:"echo_id" jsonschema:"echo name"`
	ParentID      string `json:"parent_id,omitempty" jsonschema:"reply target comment id"`
	Content       string `json:"content" jsonschema:"comment body"`
	FormToken     string `json:"form_token" jsonschema:"token from comments_form"`
	AuthorName    string `json:"author_name,omitempty" jsonschema:"guest display name; ignored for members"`
	AuthorEmail   string `json:"author_email,omitempty" jsonschema:"guest email; ignored for members"`
	AuthorWebsite string `json:"author_website,omitempty" jsonschema:"guest website; ignored for members"`
}

type commentsAdminListIn struct {
	PageSize  int32  `json:"page_size,omitempty" jsonschema:"1-100; defaults to 20"`
	PageToken string `json:"page_token,omitempty" jsonschema:"opaque cursor from next_page_token"`
	Status    string `json:"status,omitempty" jsonschema:"pending, approved, rejected or spam"`
	EchoID    string `json:"echo_id,omitempty" jsonschema:"keep comments on one post"`
	Query     string `json:"query,omitempty" jsonschema:"substring matched against comment content"`
	Pinned    *bool  `json:"pinned,omitempty" jsonschema:"filter pinned or unpinned comments"`
}

type commentsReviewIn struct {
	ID              string `json:"id" jsonschema:"comment id"`
	Action          string `json:"action" jsonschema:"approve, reject, pin or unpin"`
	ExpectedVersion *int64 `json:"expected_version,omitempty" jsonschema:"version from comments_admin_list"`
}

type commentsDeleteIn struct {
	ID string `json:"id" jsonschema:"comment id"`
}

func (s *Server) commentsList(ctx context.Context, _ *sdkmcp.CallToolRequest, in commentsListIn) (*sdkmcp.CallToolResult, map[string]any, error) {
	ctx, cancel := toolContext(ctx)
	defer cancel()
	resp, err := s.h.Comment.ListComments(ctx, &apipb.ListCommentsRequest{EchoId: in.EchoID})
	if err != nil {
		return s.fail(err)
	}
	return s.result(resp)
}

func (s *Server) commentsForm(ctx context.Context, _ *sdkmcp.CallToolRequest, in commentsFormIn) (*sdkmcp.CallToolResult, map[string]any, error) {
	ctx, cancel := toolContext(ctx)
	defer cancel()
	resp, err := s.h.Comment.IssueCommentForm(ctx, &apipb.IssueCommentFormRequest{EchoId: in.EchoID})
	if err != nil {
		return s.fail(err)
	}
	return s.result(resp)
}

func (s *Server) commentsCreate(ctx context.Context, _ *sdkmcp.CallToolRequest, in commentsCreateIn) (*sdkmcp.CallToolResult, map[string]any, error) {
	ctx, cancel := toolContext(ctx)
	defer cancel()
	comment := &apipb.Comment{
		EchoId: in.EchoID, Content: in.Content,
		AuthorName: in.AuthorName, AuthorWebsite: in.AuthorWebsite,
	}
	if in.ParentID != "" {
		comment.ParentId = in.ParentID
	}
	resp, err := s.h.Comment.SubmitComment(ctx, &apipb.SubmitCommentRequest{
		Comment: comment, FormToken: in.FormToken, AuthorEmail: in.AuthorEmail,
	})
	if err != nil {
		return s.fail(err)
	}
	return s.result(resp)
}

func (s *Server) commentsAdminList(ctx context.Context, _ *sdkmcp.CallToolRequest, in commentsAdminListIn) (*sdkmcp.CallToolResult, map[string]any, error) {
	ctx, cancel := toolContext(ctx)
	defer cancel()
	req := &apipb.QueryCommentsRequest{
		PageSize: in.PageSize, PageToken: in.PageToken, Status: in.Status,
		Search: in.Query, Pinned: in.Pinned,
	}
	if in.EchoID != "" {
		req.EchoId = in.EchoID
	}
	resp, err := s.h.Comment.QueryComments(ctx, req)
	if err != nil {
		return s.fail(err)
	}
	return s.result(resp)
}

func (s *Server) commentsReview(ctx context.Context, _ *sdkmcp.CallToolRequest, in commentsReviewIn) (*sdkmcp.CallToolResult, map[string]any, error) {
	ctx, cancel := toolContext(ctx)
	defer cancel()
	comment := &apipb.Comment{Id: in.ID}
	mask := &fieldmaskpb.FieldMask{}
	status := ""
	if in.ExpectedVersion != nil {
		comment.Version = *in.ExpectedVersion
	}
	switch in.Action {
	case "approve", "reject":
		status = in.Action
		mask.Paths = []string{"status"}
	case "pin", "unpin":
		comment.Pinned = in.Action == "pin"
		mask.Paths = []string{"pinned"}
	default:
		return s.fail(invalidAction(in.Action, "approve, reject, pin or unpin"))
	}
	resp, err := s.h.Comment.UpdateComment(ctx, &apipb.UpdateCommentRequest{
		Comment: comment, UpdateMask: mask, Status: status,
	})
	if err != nil {
		return s.fail(err)
	}
	return s.result(resp)
}

func (s *Server) commentsDelete(ctx context.Context, _ *sdkmcp.CallToolRequest, in commentsDeleteIn) (*sdkmcp.CallToolResult, map[string]any, error) {
	ctx, cancel := toolContext(ctx)
	defer cancel()
	if _, err := s.h.Comment.DeleteComment(ctx, &apipb.DeleteCommentRequest{Id: in.ID}); err != nil {
		return s.fail(err)
	}
	return s.ok()
}

func addCommentsList(server *sdkmcp.Server, s *Server, def *sdkmcp.Tool) {
	sdkmcp.AddTool(server, def, s.commentsList)
}

func addCommentsForm(server *sdkmcp.Server, s *Server, def *sdkmcp.Tool) {
	sdkmcp.AddTool(server, def, s.commentsForm)
}

func addCommentsCreate(server *sdkmcp.Server, s *Server, def *sdkmcp.Tool) {
	sdkmcp.AddTool(server, def, s.commentsCreate)
}

func addCommentsAdminList(server *sdkmcp.Server, s *Server, def *sdkmcp.Tool) {
	sdkmcp.AddTool(server, def, s.commentsAdminList)
}

func addCommentsReview(server *sdkmcp.Server, s *Server, def *sdkmcp.Tool) {
	sdkmcp.AddTool(server, def, s.commentsReview)
}

func addCommentsDelete(server *sdkmcp.Server, s *Server, def *sdkmcp.Tool) {
	sdkmcp.AddTool(server, def, s.commentsDelete)
}
