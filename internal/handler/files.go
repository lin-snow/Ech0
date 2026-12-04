package handler

import (
	"context"

	"google.golang.org/protobuf/types/known/emptypb"
	"google.golang.org/protobuf/types/known/timestamppb"

	"github.com/lin-snow/ech0/internal/apierror"
	"github.com/lin-snow/ech0/internal/entity"
	"github.com/lin-snow/ech0/internal/service"
	apipb "github.com/lin-snow/ech0/proto/gen/api"
)

func (h *APIHandler) ListFiles(ctx context.Context, req *apipb.ListFilesRequest) (*apipb.ListFilesResponse, error) {
	files := h.svc.Files()
	if files == nil {
		return nil, apierror.Unimplemented("file service is not configured")
	}
	page, err := files.List(ctx, actorFrom(ctx), service.FileListInput{
		PageSize:   req.GetPageSize(),
		PageToken:  req.GetPageToken(),
		Search:     req.GetSearch(),
		Status:     req.GetStatus(),
		StorageID:  req.GetStorageId(),
		UploaderID: req.GetUploaderId(),
	})
	if err != nil {
		return nil, err
	}
	out := &apipb.ListFilesResponse{
		Items:         make([]*apipb.File, 0, len(page.Items)),
		NextPageToken: page.NextPageToken,
	}
	for _, file := range page.Items {
		out.Items = append(out.Items, fileView(file))
	}
	return out, nil
}

func fileView(file entity.File) *apipb.File {
	out := &apipb.File{
		Kind:        string(file.Kind),
		Status:      string(file.Status()),
		Id:          file.ID.Format(),
		StorageId:   file.StorageID,
		StorageKey:  file.StorageKey,
		Url:         file.URL,
		Name:        file.Name,
		ContentType: file.MIMEType,
		Size:        file.Size,
		Checksum:    file.Checksum,
		Version:     file.Version,
		CreatedAt:   timestamppb.New(file.CreatedAt),
		UpdatedAt:   timestamppb.New(file.UpdatedAt),
	}
	if file.UploaderID != (entity.UserID{}) {
		out.UploaderId = file.UploaderID.Format()
	}
	if file.DeletingAt != nil {
		out.DeletingAt = timestamppb.New(*file.DeletingAt)
	}
	if file.PurgeAt != nil {
		out.PurgeAt = timestamppb.New(*file.PurgeAt)
	}
	if file.GCLeaseUntil != nil {
		out.GcLeaseUntil = timestamppb.New(*file.GCLeaseUntil)
	}
	return out
}

func (h *APIHandler) CreateFileLink(ctx context.Context, req *apipb.CreateFileLinkRequest) (*apipb.CreateFileLinkResponse, error) {
	files := h.svc.Files()
	if files == nil {
		return nil, apierror.Unimplemented("file service is not configured")
	}
	file, err := files.CreateLink(ctx, actorFrom(ctx), service.LinkInput{
		URL:         req.GetUrl(),
		Name:        req.GetName(),
		ContentType: req.GetContentType(),
	})
	if err != nil {
		return nil, err
	}
	return &apipb.CreateFileLinkResponse{File: fileView(file)}, nil
}

func (h *APIHandler) GetFile(ctx context.Context, req *apipb.GetFileRequest) (*apipb.GetFileResponse, error) {
	files := h.svc.Files()
	if files == nil {
		return nil, apierror.Unimplemented("file service is not configured")
	}
	id, apiErr := parseFileID(req.GetId())
	if apiErr != nil {
		return nil, apiErr
	}
	file, err := files.Get(ctx, actorFrom(ctx), id)
	if err != nil {
		return nil, err
	}
	return &apipb.GetFileResponse{File: fileView(file)}, nil
}

func (h *APIHandler) RenameFile(ctx context.Context, req *apipb.RenameFileRequest) (*apipb.RenameFileResponse, error) {
	files := h.svc.Files()
	if files == nil {
		return nil, apierror.Unimplemented("file service is not configured")
	}
	id, apiErr := parseFileID(req.GetId())
	if apiErr != nil {
		return nil, apiErr
	}
	file, err := files.Rename(ctx, actorFrom(ctx), id, req.GetName())
	if err != nil {
		return nil, err
	}
	return &apipb.RenameFileResponse{File: fileView(file)}, nil
}

func (h *APIHandler) DeleteFile(ctx context.Context, req *apipb.DeleteFileRequest) (*emptypb.Empty, error) {
	files := h.svc.Files()
	if files == nil {
		return nil, apierror.Unimplemented("file service is not configured")
	}
	id, apiErr := parseFileID(req.GetId())
	if apiErr != nil {
		return nil, apiErr
	}
	if err := files.Delete(ctx, actorFrom(ctx), id); err != nil {
		return nil, err
	}
	return &emptypb.Empty{}, nil
}

func parseFileID(value string) (entity.FileID, *apierror.Error) {
	id, ok := entity.ParseFileID(value)
	if !ok {
		return entity.FileID{}, apierror.InvalidField("id", "invalid file id")
	}
	return id, nil
}
