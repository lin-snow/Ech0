package mcp

import (
	"context"

	sdkmcp "github.com/modelcontextprotocol/go-sdk/mcp"

	apipb "github.com/lin-snow/ech0/proto/gen/api"
)

type filesListIn struct {
	Query     string `json:"query,omitempty" jsonschema:"substring matched against the file name"`
	Status    string `json:"status,omitempty" jsonschema:"active or deleting"`
	PageSize  int32  `json:"page_size,omitempty" jsonschema:"1-100; defaults to 20"`
	PageToken string `json:"page_token,omitempty" jsonschema:"opaque cursor from next_page_token"`
}

type filesGetIn struct {
	ID string `json:"id" jsonschema:"file id"`
}

type filesDeleteIn struct {
	ID string `json:"id" jsonschema:"file id"`
}

func (s *Server) filesList(ctx context.Context, _ *sdkmcp.CallToolRequest, in filesListIn) (*sdkmcp.CallToolResult, map[string]any, error) {
	ctx, cancel := toolContext(ctx)
	defer cancel()
	resp, err := s.api.ListFiles(ctx, &apipb.ListFilesRequest{
		PageSize: in.PageSize, PageToken: in.PageToken, Search: in.Query,
		Status: in.Status,
	})
	if err != nil {
		return s.fail(err)
	}
	return s.resultWithoutStorage(resp)
}

func (s *Server) filesGet(ctx context.Context, _ *sdkmcp.CallToolRequest, in filesGetIn) (*sdkmcp.CallToolResult, map[string]any, error) {
	ctx, cancel := toolContext(ctx)
	defer cancel()
	resp, err := s.api.GetFile(ctx, &apipb.GetFileRequest{Id: in.ID})
	if err != nil {
		return s.fail(err)
	}
	return s.resultWithoutStorage(resp)
}

func (s *Server) filesDelete(ctx context.Context, _ *sdkmcp.CallToolRequest, in filesDeleteIn) (*sdkmcp.CallToolResult, map[string]any, error) {
	ctx, cancel := toolContext(ctx)
	defer cancel()
	if _, err := s.api.DeleteFile(ctx, &apipb.DeleteFileRequest{Id: in.ID}); err != nil {
		return s.fail(err)
	}
	return s.ok()
}

func addFilesList(server *sdkmcp.Server, s *Server, def *sdkmcp.Tool) {
	sdkmcp.AddTool(server, def, s.filesList)
}

func addFilesGet(server *sdkmcp.Server, s *Server, def *sdkmcp.Tool) {
	sdkmcp.AddTool(server, def, s.filesGet)
}

func addFilesDelete(server *sdkmcp.Server, s *Server, def *sdkmcp.Tool) {
	sdkmcp.AddTool(server, def, s.filesDelete)
}
