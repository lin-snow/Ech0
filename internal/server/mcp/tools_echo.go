package mcp

import (
	"context"
	"fmt"
	"strings"

	sdkmcp "github.com/modelcontextprotocol/go-sdk/mcp"
	"google.golang.org/protobuf/types/known/structpb"

	"github.com/lin-snow/ech0/internal/apierror"
	apipb "github.com/lin-snow/ech0/proto/gen/api"
)

type attachmentIn struct {
	FileID   string `json:"file_id" jsonschema:"file id returned by the upload surface"`
	Position int32  `json:"position,omitempty" jsonschema:"render order; defaults to list order"`
}

type extensionIn struct {
	Type          string         `json:"type" jsonschema:"rich card type understood by the web client"`
	SchemaVersion int32          `json:"schema_version,omitempty" jsonschema:"payload schema version"`
	Payload       map[string]any `json:"payload,omitempty" jsonschema:"opaque JSON the web client renders"`
}

type postsSearchIn struct {
	Query      string   `json:"query,omitempty" jsonschema:"substring matched against post content"`
	TagIDs     []string `json:"tag_ids,omitempty" jsonschema:"keep posts carrying at least one of these tag ids"`
	SortBy     string   `json:"sort_by,omitempty" jsonschema:"only created_at is supported"`
	SortOrder  string   `json:"sort_order,omitempty" jsonschema:"asc or desc; defaults to desc"`
	DateFrom   string   `json:"date_from,omitempty" jsonschema:"RFC 3339 lower bound on created_at"`
	DateTo     string   `json:"date_to,omitempty" jsonschema:"RFC 3339 upper bound on created_at"`
	Visibility string   `json:"visibility,omitempty" jsonschema:"public, protected or private"`
	Mine       bool     `json:"mine,omitempty" jsonschema:"keep only posts authored by the caller"`
	PageSize   int32    `json:"page_size,omitempty" jsonschema:"1-100; defaults to 20"`
	PageToken  string   `json:"page_token,omitempty" jsonschema:"opaque cursor from next_page_token"`
}

type postsGetIn struct {
	ID string `json:"id" jsonschema:"post id"`
}

type postsRandomIn struct{}

type postsCreateIn struct {
	Content     string         `json:"content" jsonschema:"post content"`
	Layout      string         `json:"layout,omitempty" jsonschema:"waterfall, grid, horizontal, carousel, stack or none"`
	Visibility  string         `json:"visibility,omitempty" jsonschema:"public, protected or private; defaults to public"`
	TagIDs      []string       `json:"tag_ids,omitempty" jsonschema:"existing tag ids"`
	Attachments []attachmentIn `json:"attachments,omitempty" jsonschema:"file attachments in render order"`
	CreatedAt   string         `json:"created_at,omitempty" jsonschema:"RFC 3339 publish time; defaults to now"`
	Extension   *extensionIn   `json:"extension,omitempty" jsonschema:"optional rich card"`
}

type postsUpdateIn struct {
	ID              string         `json:"id" jsonschema:"post id"`
	Content         string         `json:"content" jsonschema:"complete replacement content"`
	Layout          string         `json:"layout,omitempty" jsonschema:"waterfall, grid, horizontal, carousel, stack or none"`
	Visibility      string         `json:"visibility,omitempty" jsonschema:"public, protected or private"`
	TagIDs          []string       `json:"tag_ids,omitempty" jsonschema:"complete tag id set; omitted clears tags"`
	Attachments     []attachmentIn `json:"attachments,omitempty" jsonschema:"complete attachment set; omitted clears attachments"`
	CreatedAt       string         `json:"created_at,omitempty" jsonschema:"RFC 3339 publish time"`
	Extension       *extensionIn   `json:"extension,omitempty" jsonschema:"optional rich card"`
	ExpectedVersion *uint64        `json:"expected_version,omitempty" jsonschema:"version from posts_get; rejects a stale write"`
}

type postsDeleteIn struct {
	ID string `json:"id" jsonschema:"post id"`
}

type postsReactIn struct {
	ID     string `json:"id" jsonschema:"post id"`
	Type   string `json:"type" jsonschema:"reaction key from posts_get, for example like or heart"`
	Action string `json:"action" jsonschema:"add or remove"`
}

type tagsCreateIn struct {
	Name string `json:"name" jsonschema:"tag name; an existing tag with the same name is reused"`
}

type tagsDeleteIn struct {
	ID string `json:"id" jsonschema:"tag id"`
}

func (s *Server) postsSearch(ctx context.Context, _ *sdkmcp.CallToolRequest, in postsSearchIn) (*sdkmcp.CallToolResult, map[string]any, error) {
	ctx, cancel := toolContext(ctx)
	defer cancel()
	from, err := timestamp("date_from", in.DateFrom)
	if err != nil {
		return s.fail(err)
	}
	to, err := timestamp("date_to", in.DateTo)
	if err != nil {
		return s.fail(err)
	}
	resp, err := s.api.ListEchos(ctx, &apipb.ListEchosRequest{
		PageSize: in.PageSize, PageToken: in.PageToken, Search: in.Query,
		TagIds: in.TagIDs, SortBy: in.SortBy, SortOrder: in.SortOrder,
		DateFrom: from, DateTo: to, Visibility: in.Visibility, Mine: in.Mine,
	})
	if err != nil {
		return s.fail(err)
	}
	return s.result(resp)
}

func (s *Server) postsGet(ctx context.Context, _ *sdkmcp.CallToolRequest, in postsGetIn) (*sdkmcp.CallToolResult, map[string]any, error) {
	ctx, cancel := toolContext(ctx)
	defer cancel()
	resp, err := s.api.GetEcho(ctx, &apipb.GetEchoRequest{Id: in.ID})
	if err != nil {
		return s.fail(err)
	}
	return s.result(resp)
}

func (s *Server) postsRandom(ctx context.Context, _ *sdkmcp.CallToolRequest, _ postsRandomIn) (*sdkmcp.CallToolResult, map[string]any, error) {
	ctx, cancel := toolContext(ctx)
	defer cancel()
	resp, err := s.api.GetRandomEcho(ctx, &apipb.GetRandomEchoRequest{})
	if err != nil {
		return s.fail(err)
	}
	return s.result(resp)
}

func (s *Server) postsCreate(ctx context.Context, _ *sdkmcp.CallToolRequest, in postsCreateIn) (*sdkmcp.CallToolResult, map[string]any, error) {
	ctx, cancel := toolContext(ctx)
	defer cancel()
	input, err := echoInput(in.Content, in.Layout, in.Visibility, in.TagIDs, in.Attachments, in.CreatedAt, in.Extension)
	if err != nil {
		return s.fail(err)
	}
	resp, err := s.api.CreateEcho(ctx, &apipb.CreateEchoRequest{Echo: input})
	if err != nil {
		return s.fail(err)
	}
	return s.result(resp)
}

func (s *Server) postsUpdate(ctx context.Context, _ *sdkmcp.CallToolRequest, in postsUpdateIn) (*sdkmcp.CallToolResult, map[string]any, error) {
	ctx, cancel := toolContext(ctx)
	defer cancel()
	input, err := echoInput(in.Content, in.Layout, in.Visibility, in.TagIDs, in.Attachments, in.CreatedAt, in.Extension)
	if err != nil {
		return s.fail(err)
	}
	resp, err := s.api.UpdateEcho(ctx, &apipb.UpdateEchoRequest{
		Id: in.ID, Echo: input, ExpectedVersion: in.ExpectedVersion,
	})
	if err != nil {
		return s.fail(err)
	}
	return s.result(resp)
}

func (s *Server) postsDelete(ctx context.Context, _ *sdkmcp.CallToolRequest, in postsDeleteIn) (*sdkmcp.CallToolResult, map[string]any, error) {
	ctx, cancel := toolContext(ctx)
	defer cancel()
	if _, err := s.api.DeleteEcho(ctx, &apipb.DeleteEchoRequest{Id: in.ID}); err != nil {
		return s.fail(err)
	}
	return s.ok()
}

func (s *Server) postsReact(ctx context.Context, _ *sdkmcp.CallToolRequest, in postsReactIn) (*sdkmcp.CallToolResult, map[string]any, error) {
	ctx, cancel := toolContext(ctx)
	defer cancel()
	switch strings.ToLower(in.Action) {
	case "add":
		resp, err := s.api.AddReaction(ctx, &apipb.AddReactionRequest{Id: in.ID, Type: in.Type})
		if err != nil {
			return s.fail(err)
		}
		return s.result(resp)
	case "remove":
		resp, err := s.api.RemoveReaction(ctx, &apipb.RemoveReactionRequest{Id: in.ID, Type: in.Type})
		if err != nil {
			return s.fail(err)
		}
		return s.result(resp)
	default:
		return s.fail(apierror.InvalidField("action", "must be add or remove"))
	}
}

func (s *Server) tagsList(ctx context.Context, _ *sdkmcp.CallToolRequest, _ postsRandomIn) (*sdkmcp.CallToolResult, map[string]any, error) {
	ctx, cancel := toolContext(ctx)
	defer cancel()
	resp, err := s.api.ListTags(ctx, &apipb.ListTagsRequest{})
	if err != nil {
		return s.fail(err)
	}
	return s.result(resp)
}

func (s *Server) tagsCreate(ctx context.Context, _ *sdkmcp.CallToolRequest, in tagsCreateIn) (*sdkmcp.CallToolResult, map[string]any, error) {
	ctx, cancel := toolContext(ctx)
	defer cancel()
	resp, err := s.api.CreateTag(ctx, &apipb.CreateTagRequest{Name: in.Name})
	if err != nil {
		return s.fail(err)
	}
	return s.result(resp)
}

func (s *Server) tagsDelete(ctx context.Context, _ *sdkmcp.CallToolRequest, in tagsDeleteIn) (*sdkmcp.CallToolResult, map[string]any, error) {
	ctx, cancel := toolContext(ctx)
	defer cancel()
	if _, err := s.api.DeleteTag(ctx, &apipb.DeleteTagRequest{Id: in.ID}); err != nil {
		return s.fail(err)
	}
	return s.ok()
}

func addPostsSearch(server *sdkmcp.Server, s *Server, def *sdkmcp.Tool) {
	sdkmcp.AddTool(server, def, s.postsSearch)
}

func addPostsGet(server *sdkmcp.Server, s *Server, def *sdkmcp.Tool) {
	sdkmcp.AddTool(server, def, s.postsGet)
}

func addPostsRandom(server *sdkmcp.Server, s *Server, def *sdkmcp.Tool) {
	sdkmcp.AddTool(server, def, s.postsRandom)
}

func addPostsCreate(server *sdkmcp.Server, s *Server, def *sdkmcp.Tool) {
	sdkmcp.AddTool(server, def, s.postsCreate)
}

func addPostsUpdate(server *sdkmcp.Server, s *Server, def *sdkmcp.Tool) {
	sdkmcp.AddTool(server, def, s.postsUpdate)
}

func addPostsDelete(server *sdkmcp.Server, s *Server, def *sdkmcp.Tool) {
	sdkmcp.AddTool(server, def, s.postsDelete)
}

func addPostsReact(server *sdkmcp.Server, s *Server, def *sdkmcp.Tool) {
	sdkmcp.AddTool(server, def, s.postsReact)
}

func addTagsList(server *sdkmcp.Server, s *Server, def *sdkmcp.Tool) {
	sdkmcp.AddTool(server, def, s.tagsList)
}

func addTagsCreate(server *sdkmcp.Server, s *Server, def *sdkmcp.Tool) {
	sdkmcp.AddTool(server, def, s.tagsCreate)
}

func addTagsDelete(server *sdkmcp.Server, s *Server, def *sdkmcp.Tool) {
	sdkmcp.AddTool(server, def, s.tagsDelete)
}

func invalidAction(value, allowed string) error {
	return apierror.InvalidField("action", fmt.Sprintf("%q is not valid; must be %s", value, allowed))
}

func echoInput(
	content, layout, visibility string,
	tagIDs []string,
	attachments []attachmentIn,
	createdAt string,
	extension *extensionIn,
) (*apipb.EchoInput, error) {
	input := &apipb.EchoInput{
		Content: content, Layout: layout, Visibility: visibility, TagIds: tagIDs,
	}
	for index, attachment := range attachments {
		position := attachment.Position
		if position == 0 {
			position = int32(index)
		}
		input.EchoFiles = append(input.EchoFiles, &apipb.EchoFileInput{
			FileId: attachment.FileID, Position: position,
		})
	}
	at, err := timestamp("created_at", createdAt)
	if err != nil {
		return nil, err
	}
	input.CreatedAt = at
	if extension != nil {
		payload, err := structpb.NewStruct(extension.Payload)
		if err != nil {
			return nil, apierror.InvalidField("extension.payload", "must be a JSON object")
		}
		input.Extension = &apipb.EchoExtensionInput{
			Type: extension.Type, SchemaVersion: extension.SchemaVersion, Payload: payload,
		}
	}
	return input, nil
}
