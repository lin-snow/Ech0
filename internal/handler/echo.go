package handler

import (
	"context"
	"encoding/json"
	"time"

	"google.golang.org/protobuf/types/known/emptypb"
	"google.golang.org/protobuf/types/known/structpb"
	"google.golang.org/protobuf/types/known/timestamppb"

	"github.com/lin-snow/ech0/internal/apierror"
	"github.com/lin-snow/ech0/internal/entity"
	"github.com/lin-snow/ech0/internal/service"
	apipb "github.com/lin-snow/ech0/proto/gen/api"
)

func (h *APIHandler) CreateEcho(ctx context.Context, req *apipb.CreateEchoRequest) (*apipb.CreateEchoResponse, error) {
	if err := h.limitWrite(ctx); err != nil {
		return nil, err
	}
	echoSvc, err := h.echoService()
	if err != nil {
		return nil, err
	}
	echo, err := echoSvc.Create(ctx, actorFrom(ctx), echoInput(req.GetEcho()))
	if err != nil {
		return nil, err
	}
	view, err := echoView(echo)
	if err != nil {
		return nil, err
	}
	return &apipb.CreateEchoResponse{Echo: view}, nil
}

func (h *APIHandler) GetEcho(ctx context.Context, req *apipb.GetEchoRequest) (*apipb.GetEchoResponse, error) {
	echoSvc, err := h.echoService()
	if err != nil {
		return nil, err
	}
	echo, err := echoSvc.Get(ctx, actorFrom(ctx), req.GetId())
	if err != nil {
		return nil, err
	}
	view, err := echoView(echo)
	if err != nil {
		return nil, err
	}
	return &apipb.GetEchoResponse{Echo: view}, nil
}

func (h *APIHandler) UpdateEcho(ctx context.Context, req *apipb.UpdateEchoRequest) (*apipb.UpdateEchoResponse, error) {
	if err := h.limitWrite(ctx); err != nil {
		return nil, err
	}
	echoSvc, err := h.echoService()
	if err != nil {
		return nil, err
	}
	echo, err := echoSvc.Update(ctx, actorFrom(ctx), req.GetId(), echoInput(req.GetEcho()), req.ExpectedVersion)
	if err != nil {
		return nil, err
	}
	view, err := echoView(echo)
	if err != nil {
		return nil, err
	}
	return &apipb.UpdateEchoResponse{Echo: view}, nil
}

func (h *APIHandler) PutEchoAttachment(ctx context.Context, req *apipb.PutEchoAttachmentRequest) (*apipb.PutEchoAttachmentResponse, error) {
	if err := h.limitWrite(ctx); err != nil {
		return nil, err
	}
	echoSvc, err := h.echoService()
	if err != nil {
		return nil, err
	}
	view, err := echoSvc.PutAttachment(ctx, actorFrom(ctx), req.GetEchoId(), req.GetFileId(), req.GetPosition(), req.ExpectedVersion)
	if err != nil {
		return nil, err
	}
	echo, err := echoView(view)
	if err != nil {
		return nil, err
	}
	return &apipb.PutEchoAttachmentResponse{Echo: echo}, nil
}

func (h *APIHandler) DeleteEchoAttachment(ctx context.Context, req *apipb.DeleteEchoAttachmentRequest) (*apipb.DeleteEchoAttachmentResponse, error) {
	if err := h.limitWrite(ctx); err != nil {
		return nil, err
	}
	echoSvc, err := h.echoService()
	if err != nil {
		return nil, err
	}
	view, err := echoSvc.DeleteAttachment(ctx, actorFrom(ctx), req.GetEchoId(), req.GetFileId(), req.ExpectedVersion)
	if err != nil {
		return nil, err
	}
	echo, err := echoView(view)
	if err != nil {
		return nil, err
	}
	return &apipb.DeleteEchoAttachmentResponse{Echo: echo}, nil
}

func (h *APIHandler) DeleteEcho(ctx context.Context, req *apipb.DeleteEchoRequest) (*emptypb.Empty, error) {
	if err := h.limitWrite(ctx); err != nil {
		return nil, err
	}
	echoSvc, err := h.echoService()
	if err != nil {
		return nil, err
	}
	if err := echoSvc.Delete(ctx, actorFrom(ctx), req.GetId()); err != nil {
		return nil, err
	}
	return &emptypb.Empty{}, nil
}

func (h *APIHandler) ListEchos(ctx context.Context, req *apipb.ListEchosRequest) (*apipb.ListEchosResponse, error) {
	echoSvc, err := h.echoService()
	if err != nil {
		return nil, err
	}
	page, err := echoSvc.List(ctx, actorFrom(ctx), service.EchoListInput{
		PageSize:   req.GetPageSize(),
		PageToken:  req.GetPageToken(),
		Search:     req.GetSearch(),
		TagIDs:     req.GetTagIds(),
		SortBy:     req.GetSortBy(),
		SortOrder:  req.GetSortOrder(),
		DateFrom:   timePtr(req.GetDateFrom()),
		DateTo:     timePtr(req.GetDateTo()),
		Visibility: req.GetVisibility(),
		Mine:       req.GetMine(),
	})
	if err != nil {
		return nil, err
	}
	items := make([]*apipb.Echo, 0, len(page.Items))
	for _, item := range page.Items {
		view, err := echoView(item)
		if err != nil {
			return nil, err
		}
		items = append(items, view)
	}
	return &apipb.ListEchosResponse{Items: items, NextPageToken: page.NextPageToken}, nil
}

func (h *APIHandler) GetRandomEcho(ctx context.Context, req *apipb.GetRandomEchoRequest) (*apipb.GetRandomEchoResponse, error) {
	echoSvc, err := h.echoService()
	if err != nil {
		return nil, err
	}
	echo, err := echoSvc.Random(ctx, actorFrom(ctx))
	if err != nil {
		return nil, err
	}
	view, err := echoView(echo)
	if err != nil {
		return nil, err
	}
	return &apipb.GetRandomEchoResponse{Echo: view}, nil
}

func (h *APIHandler) ListTags(ctx context.Context, req *apipb.ListTagsRequest) (*apipb.ListTagsResponse, error) {
	echoSvc, err := h.echoService()
	if err != nil {
		return nil, err
	}
	tags, err := echoSvc.ListTags(ctx, actorFrom(ctx))
	if err != nil {
		return nil, err
	}
	items := make([]*apipb.Tag, 0, len(tags))
	for _, tag := range tags {
		items = append(items, tagView(tag))
	}
	return &apipb.ListTagsResponse{Items: items}, nil
}

func (h *APIHandler) CreateTag(ctx context.Context, req *apipb.CreateTagRequest) (*apipb.CreateTagResponse, error) {
	if err := h.limitWrite(ctx); err != nil {
		return nil, err
	}
	echoSvc, err := h.echoService()
	if err != nil {
		return nil, err
	}
	tag, err := echoSvc.CreateTag(ctx, actorFrom(ctx), req.GetName())
	if err != nil {
		return nil, err
	}
	return &apipb.CreateTagResponse{Tag: tagView(tag)}, nil
}

func (h *APIHandler) DeleteTag(ctx context.Context, req *apipb.DeleteTagRequest) (*emptypb.Empty, error) {
	if err := h.limitWrite(ctx); err != nil {
		return nil, err
	}
	echoSvc, err := h.echoService()
	if err != nil {
		return nil, err
	}
	if err := echoSvc.DeleteTag(ctx, actorFrom(ctx), req.GetId()); err != nil {
		return nil, err
	}
	return &emptypb.Empty{}, nil
}

func (h *APIHandler) ListReactionCatalog(ctx context.Context, req *apipb.ListReactionCatalogRequest) (*apipb.ListReactionCatalogResponse, error) {
	echoSvc, err := h.echoService()
	if err != nil {
		return nil, err
	}
	catalog := echoSvc.ReactionCatalog()
	items := make([]*apipb.ReactionEmoji, 0, len(catalog))
	for _, item := range catalog {
		items = append(items, &apipb.ReactionEmoji{Type: string(item.Type), Emoji: item.Emoji})
	}
	return &apipb.ListReactionCatalogResponse{Items: items}, nil
}

func (h *APIHandler) AddReaction(ctx context.Context, req *apipb.AddReactionRequest) (*apipb.AddReactionResponse, error) {
	if err := h.limitWrite(ctx); err != nil {
		return nil, err
	}
	echoSvc, err := h.echoService()
	if err != nil {
		return nil, err
	}
	counts, err := echoSvc.AddReaction(ctx, actorFrom(ctx), req.GetId(), req.GetType())
	if err != nil {
		return nil, err
	}
	return &apipb.AddReactionResponse{Items: reactionViews(counts)}, nil
}

func (h *APIHandler) RemoveReaction(ctx context.Context, req *apipb.RemoveReactionRequest) (*apipb.RemoveReactionResponse, error) {
	if err := h.limitWrite(ctx); err != nil {
		return nil, err
	}
	echoSvc, err := h.echoService()
	if err != nil {
		return nil, err
	}
	counts, err := echoSvc.RemoveReaction(ctx, actorFrom(ctx), req.GetId(), req.GetType())
	if err != nil {
		return nil, err
	}
	return &apipb.RemoveReactionResponse{Items: reactionViews(counts)}, nil
}

func (h *APIHandler) echoService() (*service.EchoService, error) {
	if echo := h.svc.Echo(); echo != nil {
		return echo, nil
	}
	return nil, apierror.Unimplemented("echo service is not configured")
}

func echoInput(in *apipb.EchoInput) service.EchoInput {
	if in == nil {
		return service.EchoInput{}
	}
	out := service.EchoInput{
		Content:    in.GetContent(),
		Layout:     in.GetLayout(),
		Visibility: in.GetVisibility(),
		TagIDs:     in.GetTagIds(),
	}
	for _, item := range in.GetEchoFiles() {
		out.Attachments = append(out.Attachments, service.EchoAttachmentInput{
			FileID:   item.GetFileId(),
			Position: item.GetPosition(),
		})
	}
	if in.GetCreatedAt() != nil {
		t := in.GetCreatedAt().AsTime()
		out.CreatedAt = &t
	}
	if ext := in.GetExtension(); ext != nil {
		out.Extension = &service.EchoExtensionInput{
			Type:          ext.GetType(),
			SchemaVersion: ext.GetSchemaVersion(),
		}
		if ext.GetPayload() != nil {
			out.Extension.Payload = ext.GetPayload().AsMap()
		}
	}
	return out
}

func echoView(v service.EchoView) (*apipb.Echo, error) {
	e := v.Echo
	out := &apipb.Echo{
		Id:         e.ID.Format(),
		Content:    e.Content,
		Username:   v.Username,
		Layout:     string(e.Layout),
		Visibility: string(e.Visibility),
		AuthorId:   e.AuthorID.Format(),
		CreatedAt:  timestamppb.New(e.CreatedAt),
		UpdatedAt:  timestamppb.New(e.UpdatedAt),
		Version:    e.Version,
	}
	for i, file := range v.Files {
		out.EchoFiles = append(out.EchoFiles, &apipb.EchoFile{
			FileId:   file.ID.Format(),
			Position: int32(i),
			File:     echoFileView(file),
		})
	}
	for _, tag := range v.Tags {
		out.Tags = append(out.Tags, tagView(tag))
	}
	if e.Extension != nil {
		payload := map[string]any{}
		if len(e.Extension.Payload) > 0 {
			if err := json.Unmarshal(e.Extension.Payload, &payload); err != nil {
				return nil, apierror.Internal(err)
			}
		}
		value, err := structpb.NewStruct(payload)
		if err != nil {
			return nil, apierror.Internal(err)
		}
		out.Extension = &apipb.EchoExtension{
			Type:          string(e.Extension.Type),
			SchemaVersion: int32(e.Extension.SchemaVersion),
			Payload:       value,
		}
	}
	for _, reaction := range v.Reactions {
		out.Reactions = append(out.Reactions, &apipb.ReactionCount{
			Type:    string(reaction.Type),
			Emoji:   reaction.Emoji,
			Count:   int32(reaction.Count),
			Reacted: reaction.Reacted,
		})
	}
	return out, nil
}

// echoFileView keeps storage handles out of the shared timeline; the file's
// bytes are reached through the Echo, not through an internal storage key.
func echoFileView(file entity.File) *apipb.File {
	out := fileView(file)
	out.StorageId = ""
	out.StorageKey = ""
	return out
}

func tagView(tag service.TagView) *apipb.Tag {
	out := &apipb.Tag{
		Id:         tag.Tag.ID.Format(),
		Name:       tag.Tag.Name,
		Slug:       tag.Tag.Slug,
		UsageCount: int32(tag.UsageCount),
		Version:    tag.Tag.Version,
		CreatedAt:  timestamppb.New(tag.Tag.CreatedAt),
		UpdatedAt:  timestamppb.New(tag.Tag.UpdatedAt),
	}
	return out
}

func reactionViews(items []service.ReactionView) []*apipb.ReactionCount {
	out := make([]*apipb.ReactionCount, 0, len(items))
	for _, item := range items {
		out = append(out, &apipb.ReactionCount{
			Type:    string(item.Type),
			Emoji:   item.Emoji,
			Count:   int32(item.Count),
			Reacted: item.Reacted,
		})
	}
	return out
}

func timePtr(ts *timestamppb.Timestamp) *time.Time {
	if ts == nil {
		return nil
	}
	t := ts.AsTime()
	return &t
}
