package file

import (
	"context"

	"google.golang.org/protobuf/types/known/emptypb"

	"github.com/lin-snow/ech0/internal/apierror"
	"github.com/lin-snow/ech0/internal/auth/authz"
	"github.com/lin-snow/ech0/internal/entity"
	apipb "github.com/lin-snow/ech0/proto/gen/ech0/api/v1"
)

func (h *Handler) ListFiles(ctx context.Context, req *apipb.ListFilesRequest) (*apipb.ListFilesResponse, error) {
	page, err := h.svc.List(ctx, authz.ActorFrom(ctx), FileListInput{
		PageSize:  req.GetPageSize(),
		PageToken: req.GetPageToken(),
	})
	if err != nil {
		return nil, err
	}
	return filePage(page)
}

func (h *Handler) QueryFiles(ctx context.Context, req *apipb.QueryFilesRequest) (*apipb.QueryFilesResponse, error) {
	uploaderID := ""
	if req.GetUploaderId() != "" {
		id, ok := entity.ParseUserID(req.GetUploaderId())
		if !ok {
			return nil, apierror.InvalidField("uploader_id", "must be a user id such as \"user_<uuid>\"")
		}
		uploaderID = id.String()
	}
	page, err := h.svc.List(ctx, authz.ActorFrom(ctx), FileListInput{
		PageSize:   req.GetPageSize(),
		PageToken:  req.GetPageToken(),
		Search:     req.GetSearch(),
		Status:     req.GetStatus(),
		UploaderID: uploaderID,
	})
	if err != nil {
		return nil, err
	}
	views := fileViews(page.Items)
	return &apipb.QueryFilesResponse{Files: views, NextPageToken: page.NextPageToken}, nil
}

func (h *Handler) GetFile(ctx context.Context, req *apipb.GetFileRequest) (*apipb.File, error) {
	fileID, idErr := parseFileID(req.GetId())
	if idErr != nil {
		return nil, idErr
	}
	file, err := h.svc.Get(ctx, authz.ActorFrom(ctx), fileID)
	if err != nil {
		return nil, err
	}
	return toProtoFile(file), nil
}

func (h *Handler) CreateFile(ctx context.Context, req *apipb.CreateFileRequest) (*apipb.File, error) {
	in := req.GetFile()
	file, err := h.svc.CreateLink(ctx, authz.ActorFrom(ctx), LinkInput{
		URL:         in.GetExternalUrl(),
		Name:        in.GetLabel(),
		ContentType: in.GetMimeType(),
		Alt:         in.GetAlt(),
	})
	if err != nil {
		return nil, err
	}
	return toProtoFile(file), nil
}

// UpdateFile writes label, alt, and meta. The mask is optional and defaults to
// all three, matching the previous rename/describe/meta split without
// reintroducing three verbs.
func (h *Handler) UpdateFile(ctx context.Context, req *apipb.UpdateFileRequest) (*apipb.File, error) {
	actor := authz.ActorFrom(ctx)
	in := req.GetFile()
	id, idErr := parseFileID(req.GetId())
	if idErr != nil {
		return nil, idErr
	}

	paths, hadMask := maskPaths(req.GetUpdateMask(), "id", "version")
	if !hadMask {
		paths = []string{"label", "alt", "meta"}
	}
	if len(paths) == 0 {
		return nil, apierror.InvalidField("update_mask", "no writable fields")
	}
	writeLabel, writeAlt, writeMeta := false, false, false
	for _, path := range paths {
		switch path {
		case "label":
			writeLabel = true
		case "alt":
			writeAlt = true
		case "meta":
			writeMeta = true
		default:
			return nil, apierror.InvalidField("update_mask", "unsupported path "+path)
		}
	}

	out := in
	if writeLabel {
		file, err := h.svc.Rename(ctx, actor, id, in.GetLabel())
		if err != nil {
			return nil, err
		}
		out = toProtoFile(file)
	}
	if writeAlt {
		file, err := h.svc.SetAlt(ctx, actor, id, in.GetAlt())
		if err != nil {
			return nil, err
		}
		out = toProtoFile(file)
	}
	if writeMeta {
		kind, payload := fromProtoFileMeta(in.GetMeta())
		if payload == nil {
			return nil, apierror.InvalidField("meta", "one kind is required")
		}
		file, err := h.svc.SetMeta(ctx, actor, id, kind, payload)
		if err != nil {
			return nil, err
		}
		out = toProtoFile(file)
	}
	return out, nil
}

func (h *Handler) DeleteFile(ctx context.Context, req *apipb.DeleteFileRequest) (*emptypb.Empty, error) {
	id, idErr := parseFileID(req.GetId())
	if idErr != nil {
		return nil, idErr
	}
	if err := h.svc.Delete(ctx, authz.ActorFrom(ctx), id); err != nil {
		return nil, err
	}
	return &emptypb.Empty{}, nil
}

func filePage(page FilePage) (*apipb.ListFilesResponse, error) {
	views := fileViews(page.Items)
	return &apipb.ListFilesResponse{Files: views, NextPageToken: page.NextPageToken}, nil
}

func fileViews(items []entity.File) []*apipb.File {
	views := make([]*apipb.File, 0, len(items))
	for _, item := range items {
		views = append(views, toProtoFile(item))
	}
	return views
}
