package files

import (
	"context"
	"errors"
	"net/http"
	"slices"

	"github.com/lin-snow/ech0/internal/apierror"
	"github.com/lin-snow/ech0/internal/authz"
	"github.com/lin-snow/ech0/internal/entity"
	"github.com/lin-snow/ech0/internal/service"
)

func (h *Handler) uploadMultipart(w http.ResponseWriter, r *http.Request) {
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

	storageID := r.FormValue("storage_id")

	files := make([]fileResponse, 0, len(headers))
	committed := make([]entity.File, 0, len(headers))
	rollback := func(ctx context.Context) {
		for _, file := range slices.Backward(committed) {
			_ = h.svc.Delete(ctx, principal, file.ID)
		}
	}
	for _, header := range headers {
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

		file, err := h.svc.Upload(ctx, principal, service.UploadInput{
			StorageID:   storageID,
			Name:        header.Filename,
			Size:        header.Size,
			ContentType: header.Header.Get("Content-Type"),
			Body:        part,
		})
		_ = part.Close()
		if err != nil {
			rollback(ctx)
			apierror.Write(w, r, err)
			return
		}

		committed = append(committed, file)
		files = append(files, toFileResponse(file))
	}

	writeJSON(w, http.StatusCreated, uploadListResponse{Files: files})
}
