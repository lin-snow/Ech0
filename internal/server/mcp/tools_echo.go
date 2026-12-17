package mcp

import (
	"context"
	"fmt"
	"strings"

	sdkmcp "github.com/modelcontextprotocol/go-sdk/mcp"
	"google.golang.org/protobuf/types/known/structpb"

	"github.com/lin-snow/ech0/internal/apierror"
	apipb "github.com/lin-snow/ech0/proto/gen/ech0/api/v1"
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

type echoesSearchIn struct {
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

type echoesGetIn struct {
	ID string `json:"id" jsonschema:"echo name"`
}

type echoesRandomIn struct{}

type echoesCreateIn struct {
	Content     string         `json:"content" jsonschema:"post content"`
	Layout      string         `json:"layout,omitempty" jsonschema:"waterfall, grid, horizontal, carousel, stack or none"`
	Visibility  string         `json:"visibility,omitempty" jsonschema:"public, protected or private; defaults to public"`
	TagIDs      []string       `json:"tag_ids,omitempty" jsonschema:"existing tag ids"`
	Attachments []attachmentIn `json:"attachments,omitempty" jsonschema:"file attachments in render order"`
	CreatedAt   string         `json:"created_at,omitempty" jsonschema:"RFC 3339 publish time; defaults to now"`
	Extension   *extensionIn   `json:"extension,omitempty" jsonschema:"optional rich card"`
}

type echoesUpdateIn struct {
	ID              string         `json:"id" jsonschema:"echo name"`
	Content         string         `json:"content" jsonschema:"complete replacement content"`
	Layout          string         `json:"layout,omitempty" jsonschema:"waterfall, grid, horizontal, carousel, stack or none"`
	Visibility      string         `json:"visibility,omitempty" jsonschema:"public, protected or private"`
	TagIDs          []string       `json:"tag_ids,omitempty" jsonschema:"complete tag id set; omitted clears tags"`
	Attachments     []attachmentIn `json:"attachments,omitempty" jsonschema:"complete attachment set; omitted clears attachments"`
	CreatedAt       string         `json:"created_at,omitempty" jsonschema:"RFC 3339 publish time"`
	Extension       *extensionIn   `json:"extension,omitempty" jsonschema:"optional rich card"`
	ExpectedVersion *int64         `json:"expected_version,omitempty" jsonschema:"version from echoes_get; rejects a stale write"`
}

type echoesDeleteIn struct {
	ID string `json:"id" jsonschema:"echo name"`
}

type echoesReactIn struct {
	ID       string `json:"id" jsonschema:"echo name"`
	Reaction string `json:"reaction" jsonschema:"reaction key from the catalog, for example haha or wow"`
	Action   string `json:"action" jsonschema:"add or remove"`
}

type echoesLikeIn struct {
	ID string `json:"id" jsonschema:"echo name"`
}

type tagsCreateIn struct {
	Name string `json:"name" jsonschema:"tag name; an existing tag with the same name is reused"`
}

type tagsDeleteIn struct {
	ID string `json:"id" jsonschema:"tag id"`
}

func (s *Server) echoesSearch(ctx context.Context, _ *sdkmcp.CallToolRequest, in echoesSearchIn) (*sdkmcp.CallToolResult, map[string]any, error) {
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
	tagIDs := append([]string(nil), in.TagIDs...)
	var order string
	if in.SortBy != "" {
		order = in.SortBy + " " + in.SortOrder
	}
	resp, err := s.h.Echo.ListEchoes(ctx, &apipb.ListEchoesRequest{
		PageSize: in.PageSize, PageToken: in.PageToken, Search: in.Query,
		TagIds: tagIDs, Order: order,
		StartTime: from, EndTime: to,
		Visibility: in.Visibility, Mine: in.Mine,
	})
	if err != nil {
		return s.fail(err)
	}
	return s.result(resp)
}

func (s *Server) echoesGet(ctx context.Context, _ *sdkmcp.CallToolRequest, in echoesGetIn) (*sdkmcp.CallToolResult, map[string]any, error) {
	ctx, cancel := toolContext(ctx)
	defer cancel()
	resp, err := s.h.Echo.GetEcho(ctx, &apipb.GetEchoRequest{Id: in.ID})
	if err != nil {
		return s.fail(err)
	}
	return s.result(resp)
}

func (s *Server) echoesRandom(ctx context.Context, _ *sdkmcp.CallToolRequest, _ echoesRandomIn) (*sdkmcp.CallToolResult, map[string]any, error) {
	ctx, cancel := toolContext(ctx)
	defer cancel()
	resp, err := s.h.Echo.SampleEcho(ctx, &apipb.SampleEchoRequest{})
	if err != nil {
		return s.fail(err)
	}
	return s.result(resp)
}

func (s *Server) echoesCreate(ctx context.Context, _ *sdkmcp.CallToolRequest, in echoesCreateIn) (*sdkmcp.CallToolResult, map[string]any, error) {
	ctx, cancel := toolContext(ctx)
	defer cancel()
	input, err := echoInput(in.Content, in.Layout, in.Visibility, in.TagIDs, in.Attachments, in.CreatedAt, in.Extension)
	if err != nil {
		return s.fail(err)
	}
	resp, err := s.h.Echo.CreateEcho(ctx, &apipb.CreateEchoRequest{Echo: input})
	if err != nil {
		return s.fail(err)
	}
	return s.result(resp)
}

func (s *Server) echoesUpdate(ctx context.Context, _ *sdkmcp.CallToolRequest, in echoesUpdateIn) (*sdkmcp.CallToolResult, map[string]any, error) {
	ctx, cancel := toolContext(ctx)
	defer cancel()
	input, err := echoInput(in.Content, in.Layout, in.Visibility, in.TagIDs, in.Attachments, in.CreatedAt, in.Extension)
	if err != nil {
		return s.fail(err)
	}
	input.Id = in.ID
	if in.ExpectedVersion != nil {
		input.Version = *in.ExpectedVersion
	}
	resp, err := s.h.Echo.UpdateEcho(ctx, &apipb.UpdateEchoRequest{Echo: input})
	if err != nil {
		return s.fail(err)
	}
	return s.result(resp)
}

func (s *Server) echoesDelete(ctx context.Context, _ *sdkmcp.CallToolRequest, in echoesDeleteIn) (*sdkmcp.CallToolResult, map[string]any, error) {
	ctx, cancel := toolContext(ctx)
	defer cancel()
	if _, err := s.h.Echo.DeleteEcho(ctx, &apipb.DeleteEchoRequest{Id: in.ID}); err != nil {
		return s.fail(err)
	}
	return s.ok()
}

func (s *Server) echoesReact(ctx context.Context, _ *sdkmcp.CallToolRequest, in echoesReactIn) (*sdkmcp.CallToolResult, map[string]any, error) {
	ctx, cancel := toolContext(ctx)
	defer cancel()
	switch strings.ToLower(in.Action) {
	case "add":
		resp, err := s.h.Echo.AddReaction(ctx, &apipb.AddReactionRequest{Id: in.ID, Reaction: in.Reaction})
		if err != nil {
			return s.fail(err)
		}
		return s.result(resp)
	case "remove":
		resp, err := s.h.Echo.RemoveReaction(ctx, &apipb.RemoveReactionRequest{Id: in.ID, Reaction: in.Reaction})
		if err != nil {
			return s.fail(err)
		}
		return s.result(resp)
	default:
		return s.fail(apierror.InvalidField("action", "must be add or remove"))
	}
}

func (s *Server) echoesLike(ctx context.Context, _ *sdkmcp.CallToolRequest, in echoesLikeIn) (*sdkmcp.CallToolResult, map[string]any, error) {
	ctx, cancel := toolContext(ctx)
	defer cancel()
	resp, err := s.h.Echo.LikeEcho(ctx, &apipb.LikeEchoRequest{Id: in.ID})
	if err != nil {
		return s.fail(err)
	}
	return s.result(resp)
}

func (s *Server) echoesUnlike(ctx context.Context, _ *sdkmcp.CallToolRequest, in echoesLikeIn) (*sdkmcp.CallToolResult, map[string]any, error) {
	ctx, cancel := toolContext(ctx)
	defer cancel()
	resp, err := s.h.Echo.UnlikeEcho(ctx, &apipb.UnlikeEchoRequest{Id: in.ID})
	if err != nil {
		return s.fail(err)
	}
	return s.result(resp)
}

func (s *Server) tagsList(ctx context.Context, _ *sdkmcp.CallToolRequest, _ echoesRandomIn) (*sdkmcp.CallToolResult, map[string]any, error) {
	ctx, cancel := toolContext(ctx)
	defer cancel()
	resp, err := s.h.Tag.ListTags(ctx, &apipb.ListTagsRequest{})
	if err != nil {
		return s.fail(err)
	}
	return s.result(resp)
}

func (s *Server) tagsCreate(ctx context.Context, _ *sdkmcp.CallToolRequest, in tagsCreateIn) (*sdkmcp.CallToolResult, map[string]any, error) {
	ctx, cancel := toolContext(ctx)
	defer cancel()
	resp, err := s.h.Tag.CreateTag(ctx, &apipb.CreateTagRequest{Tag: &apipb.Tag{Label: in.Name}})
	if err != nil {
		return s.fail(err)
	}
	return s.result(resp)
}

func (s *Server) tagsDelete(ctx context.Context, _ *sdkmcp.CallToolRequest, in tagsDeleteIn) (*sdkmcp.CallToolResult, map[string]any, error) {
	ctx, cancel := toolContext(ctx)
	defer cancel()
	if _, err := s.h.Tag.DeleteTag(ctx, &apipb.DeleteTagRequest{Id: in.ID}); err != nil {
		return s.fail(err)
	}
	return s.ok()
}

func addEchoesSearch(server *sdkmcp.Server, s *Server, def *sdkmcp.Tool) {
	sdkmcp.AddTool(server, def, s.echoesSearch)
}

func addEchoesGet(server *sdkmcp.Server, s *Server, def *sdkmcp.Tool) {
	sdkmcp.AddTool(server, def, s.echoesGet)
}

func addEchoesRandom(server *sdkmcp.Server, s *Server, def *sdkmcp.Tool) {
	sdkmcp.AddTool(server, def, s.echoesRandom)
}

func addEchoesCreate(server *sdkmcp.Server, s *Server, def *sdkmcp.Tool) {
	sdkmcp.AddTool(server, def, s.echoesCreate)
}

func addEchoesUpdate(server *sdkmcp.Server, s *Server, def *sdkmcp.Tool) {
	sdkmcp.AddTool(server, def, s.echoesUpdate)
}

func addEchoesDelete(server *sdkmcp.Server, s *Server, def *sdkmcp.Tool) {
	sdkmcp.AddTool(server, def, s.echoesDelete)
}

func addEchoesReact(server *sdkmcp.Server, s *Server, def *sdkmcp.Tool) {
	sdkmcp.AddTool(server, def, s.echoesReact)
}

func addEchoesLike(server *sdkmcp.Server, s *Server, def *sdkmcp.Tool) {
	sdkmcp.AddTool(server, def, s.echoesLike)
}

func addEchoesUnlike(server *sdkmcp.Server, s *Server, def *sdkmcp.Tool) {
	sdkmcp.AddTool(server, def, s.echoesUnlike)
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
) (*apipb.Echo, error) {
	input := &apipb.Echo{
		Kind: "echo", Content: content, Layout: layout, Visibility: visibility,
	}
	for _, id := range tagIDs {
		input.Tags = append(input.Tags, &apipb.TagRef{Id: id})
	}
	for index, attachment := range attachments {
		position := attachment.Position
		if position == 0 {
			position = int32(index)
		}
		input.Attachments = append(input.Attachments, &apipb.Attachment{
			File: &apipb.File{Id: attachment.FileID}, Position: position,
		})
	}
	at, err := timestamp("created_at", createdAt)
	if err != nil {
		return nil, err
	}
	input.CreateTime = at
	if extension != nil {
		payload, err := structpb.NewStruct(extension.Payload)
		if err != nil {
			return nil, apierror.InvalidField("extension.payload", "must be a JSON object")
		}
		input.Extension = &apipb.EchoExtension{
			Type: extension.Type, SchemaVersion: extension.SchemaVersion, Payload: payload,
		}
	}
	return input, nil
}
