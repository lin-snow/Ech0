package mcp

import (
	"context"

	sdkmcp "github.com/modelcontextprotocol/go-sdk/mcp"

	apipb "github.com/lin-snow/ech0/proto/gen/api"
)

type commentsListIn struct {
	EchoID string `json:"echo_id" jsonschema:"post id"`
}

type commentsFormIn struct {
	EchoID string `json:"echo_id" jsonschema:"post id"`
}

type commentsCreateIn struct {
	EchoID        string `json:"echo_id" jsonschema:"post id"`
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
	Hot       *bool  `json:"hot,omitempty" jsonschema:"filter pinned or unpinned comments"`
}

type commentsReviewIn struct {
	ID              string  `json:"id" jsonschema:"comment id"`
	Action          string  `json:"action" jsonschema:"approve, reject, pin or unpin"`
	ExpectedVersion *uint64 `json:"expected_version,omitempty" jsonschema:"version from comments_admin_list"`
}

type commentsDeleteIn struct {
	ID string `json:"id" jsonschema:"comment id"`
}

func (s *Server) commentsList(ctx context.Context, _ *sdkmcp.CallToolRequest, in commentsListIn) (*sdkmcp.CallToolResult, map[string]any, error) {
	ctx, cancel := toolContext(ctx)
	defer cancel()
	resp, err := s.api.ListEchoComments(ctx, &apipb.ListEchoCommentsRequest{EchoId: in.EchoID})
	if err != nil {
		return s.fail(err)
	}
	return s.result(resp)
}

func (s *Server) commentsForm(ctx context.Context, _ *sdkmcp.CallToolRequest, in commentsFormIn) (*sdkmcp.CallToolResult, map[string]any, error) {
	ctx, cancel := toolContext(ctx)
	defer cancel()
	resp, err := s.api.GetCommentForm(ctx, &apipb.GetCommentFormRequest{EchoId: in.EchoID})
	if err != nil {
		return s.fail(err)
	}
	return s.result(resp)
}

func (s *Server) commentsCreate(ctx context.Context, _ *sdkmcp.CallToolRequest, in commentsCreateIn) (*sdkmcp.CallToolResult, map[string]any, error) {
	ctx, cancel := toolContext(ctx)
	defer cancel()
	resp, err := s.api.CreateComment(ctx, &apipb.CreateCommentRequest{
		Comment: &apipb.CommentInput{
			EchoId: in.EchoID, ParentId: in.ParentID, Content: in.Content,
			FormToken: in.FormToken, AuthorName: in.AuthorName,
			AuthorEmail: in.AuthorEmail, AuthorWebsite: in.AuthorWebsite,
		},
	})
	if err != nil {
		return s.fail(err)
	}
	return s.result(resp)
}

func (s *Server) commentsAdminList(ctx context.Context, _ *sdkmcp.CallToolRequest, in commentsAdminListIn) (*sdkmcp.CallToolResult, map[string]any, error) {
	ctx, cancel := toolContext(ctx)
	defer cancel()
	resp, err := s.api.ListAdminComments(ctx, &apipb.ListAdminCommentsRequest{
		PageSize: in.PageSize, PageToken: in.PageToken, Status: in.Status,
		EchoId: in.EchoID, Search: in.Query, Hot: in.Hot,
	})
	if err != nil {
		return s.fail(err)
	}
	return s.result(resp)
}

func (s *Server) commentsReview(ctx context.Context, _ *sdkmcp.CallToolRequest, in commentsReviewIn) (*sdkmcp.CallToolResult, map[string]any, error) {
	ctx, cancel := toolContext(ctx)
	defer cancel()
	switch in.Action {
	case "approve", "reject":
		resp, err := s.api.UpdateCommentStatus(ctx, &apipb.UpdateCommentStatusRequest{
			Id: in.ID, Status: in.Action, ExpectedVersion: in.ExpectedVersion,
		})
		if err != nil {
			return s.fail(err)
		}
		return s.result(resp)
	case "pin", "unpin":
		resp, err := s.api.UpdateCommentHot(ctx, &apipb.UpdateCommentHotRequest{
			Id: in.ID, Hot: in.Action == "pin", ExpectedVersion: in.ExpectedVersion,
		})
		if err != nil {
			return s.fail(err)
		}
		return s.result(resp)
	default:
		return s.fail(invalidAction(in.Action, "approve, reject, pin or unpin"))
	}
}

func (s *Server) commentsDelete(ctx context.Context, _ *sdkmcp.CallToolRequest, in commentsDeleteIn) (*sdkmcp.CallToolResult, map[string]any, error) {
	ctx, cancel := toolContext(ctx)
	defer cancel()
	if _, err := s.api.DeleteComment(ctx, &apipb.DeleteCommentRequest{Id: in.ID}); err != nil {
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
