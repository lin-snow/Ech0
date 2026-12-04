package mcp

import (
	"context"

	sdkmcp "github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/lin-snow/ech0/internal/apierror"
	"github.com/lin-snow/ech0/internal/setting"
	apipb "github.com/lin-snow/ech0/proto/gen/api"
)

type usersListIn struct {
	PageSize  int32  `json:"page_size,omitempty" jsonschema:"1-100; defaults to 20"`
	PageToken string `json:"page_token,omitempty" jsonschema:"opaque cursor from next_page_token"`
}

type usersMeIn struct {
	Username        string  `json:"username" jsonschema:"display name; empty clears it"`
	Email           string  `json:"email" jsonschema:"email address; empty clears it"`
	AvatarFileID    string  `json:"avatar_file_id,omitempty" jsonschema:"avatar file id; empty clears it"`
	Locale          string  `json:"locale,omitempty" jsonschema:"locale such as zh-CN or en"`
	Timezone        string  `json:"timezone,omitempty" jsonschema:"IANA time zone name; empty uses the instance default"`
	ExpectedVersion *uint64 `json:"expected_version,omitempty" jsonschema:"version from users_list; rejects a stale write"`
}

type webhookTestIn struct {
	ID string `json:"id" jsonschema:"webhook id"`
}

type noArgsIn struct{}

func (s *Server) usersList(ctx context.Context, _ *sdkmcp.CallToolRequest, in usersListIn) (*sdkmcp.CallToolResult, map[string]any, error) {
	ctx, cancel := toolContext(ctx)
	defer cancel()
	resp, err := s.api.ListUsers(ctx, &apipb.ListUsersRequest{
		PageSize: in.PageSize, PageToken: in.PageToken,
	})
	if err != nil {
		return s.fail(err)
	}
	return s.result(resp)
}

func (s *Server) usersMe(ctx context.Context, _ *sdkmcp.CallToolRequest, in usersMeIn) (*sdkmcp.CallToolResult, map[string]any, error) {
	ctx, cancel := toolContext(ctx)
	defer cancel()
	resp, err := s.api.UpdateCurrentUser(ctx, &apipb.UpdateCurrentUserRequest{
		Username: in.Username, Email: in.Email, AvatarFileId: in.AvatarFileID,
		Locale: in.Locale, Timezone: in.Timezone, ExpectedVersion: in.ExpectedVersion,
	})
	if err != nil {
		return s.fail(err)
	}
	return s.result(resp)
}

func (s *Server) webhooksList(ctx context.Context, _ *sdkmcp.CallToolRequest, _ noArgsIn) (*sdkmcp.CallToolResult, map[string]any, error) {
	ctx, cancel := toolContext(ctx)
	defer cancel()
	resp, err := s.api.ListWebhooks(ctx, &apipb.ListWebhooksRequest{})
	if err != nil {
		return s.fail(err)
	}
	return s.result(resp)
}

func (s *Server) webhooksTest(ctx context.Context, _ *sdkmcp.CallToolRequest, in webhookTestIn) (*sdkmcp.CallToolResult, map[string]any, error) {
	ctx, cancel := toolContext(ctx)
	defer cancel()
	resp, err := s.api.TestWebhook(ctx, &apipb.TestWebhookRequest{Id: in.ID})
	if err != nil {
		return s.fail(err)
	}
	return s.result(resp)
}

func (s *Server) instanceInfo(ctx context.Context, _ *sdkmcp.CallToolRequest, _ noArgsIn) (*sdkmcp.CallToolResult, map[string]any, error) {
	if s.settings == nil {
		return s.fail(apierror.Unimplemented("settings are not configured"))
	}
	value, err := s.settings.Public()
	if err != nil {
		return s.fail(err)
	}
	system, ok := value.(setting.System)
	if !ok {
		return s.fail(apierror.Internal(nil))
	}
	return nil, map[string]any{
		"site_title":     system.SiteTitle,
		"server_name":    system.ServerName,
		"server_url":     system.ServerURL,
		"locale":         system.Locale,
		"allow_register": system.AllowRegister,
	}, nil
}

func addUsersList(server *sdkmcp.Server, s *Server, def *sdkmcp.Tool) {
	sdkmcp.AddTool(server, def, s.usersList)
}

func addUsersMe(server *sdkmcp.Server, s *Server, def *sdkmcp.Tool) {
	sdkmcp.AddTool(server, def, s.usersMe)
}

func addWebhooksList(server *sdkmcp.Server, s *Server, def *sdkmcp.Tool) {
	sdkmcp.AddTool(server, def, s.webhooksList)
}

func addWebhooksTest(server *sdkmcp.Server, s *Server, def *sdkmcp.Tool) {
	sdkmcp.AddTool(server, def, s.webhooksTest)
}

func addInstanceInfo(server *sdkmcp.Server, s *Server, def *sdkmcp.Tool) {
	sdkmcp.AddTool(server, def, s.instanceInfo)
}
