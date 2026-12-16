package file

import (
	"context"
	"errors"
	"net/http"
	"slices"

	"github.com/lin-snow/ech0/internal/apierror"
	"github.com/lin-snow/ech0/internal/auth/authz"
	"github.com/lin-snow/ech0/internal/entity"
	apipb "github.com/lin-snow/ech0/proto/gen/ech0/api/v1"
)

func (h *FileRoutes) uploadMultipart(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	principal, err := require(ctx, authz.FileCreate)
	if err != nil {
		apierror.Write(w, r, err)
		return
	}
	if _, ok := h.limitUpload(w, r, principal); !ok {
		return
	}
	r.Body = http.MaxBytesReader(w, r.Body, h.limits.MaxMultipartBytes)
	if err := r.ParseMultipartForm(h.limits.MultipartMemoryBytes); err != nil {
		if _, ok := errors.AsType[*http.MaxBytesError](err); ok {
			apierror.Write(w, r, payloadTooLarge())
			return
		}
		apierror.Write(w, r, apierror.InvalidField("body", "invalid multipart body"))
		return
	}

	headers := r.MultipartForm.File["file"]
	if len(headers) == 0 {
		apierror.Write(w, r, apierror.InvalidField("file", "required"))
		return
	}

	storageID := r.FormValue("storage")
	metas, apiErr := decodeMetaList(r.FormValue("meta"), len(headers))
	if apiErr != nil {
		apierror.Write(w, r, apiErr)
		return
	}

	files := make([]*apipb.File, 0, len(headers))
	committed := make([]entity.File, 0, len(headers))
	rollback := func(ctx context.Context) {
		for _, file := range slices.Backward(committed) {
			_ = h.svc.Delete(ctx, principal, file.ID)
		}
	}
	for i, header := range headers {
		if header.Filename == "" {
			rollback(ctx)
			apierror.Write(w, r, apierror.InvalidField("file", "filename required"))
			return
		}

		part, err := header.Open()
		if err != nil {
			rollback(ctx)
			apierror.Write(w, r, apierror.Internal(err))
			return
		}

		file, err := h.svc.Upload(ctx, principal, UploadInput{
			StorageID:   storageID,
			Name:        header.Filename,
			Size:        header.Size,
			ContentType: header.Header.Get("Content-Type"),
			Body:        part,
			Meta:        metas[i],
		})
		_ = part.Close()
		if err != nil {
			rollback(ctx)
			apierror.Write(w, r, err)
			return
		}

		committed = append(committed, file)
		files = append(files, toProtoFile(file))
	}

	writeProto(w, r, http.StatusCreated, &apipb.UploadFilesResponse{Files: files})
}
