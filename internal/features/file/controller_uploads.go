package file

import (
	"mime"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/lin-snow/ech0/internal/apierror"
	"github.com/lin-snow/ech0/internal/auth/authz"
	"github.com/lin-snow/ech0/internal/entity"
)

type beginUploadRequest struct {
	StorageID   string    `json:"storageId"`
	Name        string    `json:"label"`
	Size        int64     `json:"sizeBytes"`
	ContentType string    `json:"mimeType,omitempty"`
	Meta        *metaBody `json:"meta,omitempty"`
}

type uploadSessionResponse struct {
	UploadID  string `json:"uploadId"`
	Offset    int64  `json:"offset"`
	Size      int64  `json:"sizeBytes"`
	ChunkSize int64  `json:"chunkSizeBytes"`
	ExpiresAt string `json:"expiresAt"`
	FileID    string `json:"fileId,omitempty"`
}

func (h *FileRoutes) createUpload(w http.ResponseWriter, r *http.Request) {
	principal, err := require(r.Context(), authz.FileCreate)
	if err != nil {
		apierror.Write(w, r, err)
		return
	}
	if _, ok := h.limitUpload(w, r, principal); !ok {
		return
	}
	var req beginUploadRequest
	if apiErr := decodeJSON(w, r, &req); apiErr != nil {
		apierror.Write(w, r, apiErr)
		return
	}
	session, svcErr := h.uploads.BeginUpload(r.Context(), principal, BeginUploadInput{
		StorageID:   req.StorageID,
		Name:        req.Name,
		Size:        req.Size,
		ContentType: req.ContentType,
		Meta:        req.Meta.entity(),
	})
	if svcErr != nil {
		apierror.Write(w, r, svcErr)
		return
	}
	w.Header().Set("Location", "/files/uploads/"+session.ID+"/status")
	writeJSON(w, http.StatusCreated, toUploadSessionResponse(session))
}

func (h *FileRoutes) uploadStatus(w http.ResponseWriter, r *http.Request) {
	principal, err := require(r.Context(), authz.FileCreate)
	if err != nil {
		apierror.Write(w, r, err)
		return
	}
	session, svcErr := h.uploads.UploadStatus(r.Context(), principal, r.PathValue("id"))
	if svcErr != nil {
		apierror.Write(w, r, svcErr)
		return
	}
	w.Header().Set("Upload-Offset", strconv.FormatInt(session.Offset, 10))
	writeJSON(w, http.StatusOK, toUploadSessionResponse(session))
}

func (h *FileRoutes) appendUpload(w http.ResponseWriter, r *http.Request) {
	principal, err := require(r.Context(), authz.FileCreate)
	if err != nil {
		apierror.Write(w, r, err)
		return
	}
	mediaType, _, err := mime.ParseMediaType(r.Header.Get("Content-Type"))
	if err != nil || mediaType != "application/octet-stream" {
		apierror.Write(w, r, apierror.InvalidField("Content-Type", "must be application/octet-stream"))
		return
	}
	offset, apiErr := parseUploadOffset(r)
	if apiErr != nil {
		apierror.Write(w, r, apiErr)
		return
	}
	if r.ContentLength == 0 {
		apierror.Write(w, r, apierror.InvalidField("body", "empty chunk"))
		return
	}
	if r.ContentLength > h.limits.MaxChunkBytes {
		apierror.Write(w, r, payloadTooLarge())
		return
	}
	r.Body = http.MaxBytesReader(w, r.Body, h.limits.MaxChunkBytes)
	session, svcErr := h.uploads.AppendUpload(r.Context(), principal, r.PathValue("id"), offset, r.Body)
	if svcErr != nil {
		apierror.Write(w, r, svcErr)
		return
	}
	w.Header().Set("Upload-Offset", strconv.FormatInt(session.Offset, 10))
	writeJSON(w, http.StatusOK, toUploadSessionResponse(session))
}

func (h *FileRoutes) completeUpload(w http.ResponseWriter, r *http.Request) {
	principal, err := require(r.Context(), authz.FileCreate)
	if err != nil {
		apierror.Write(w, r, err)
		return
	}
	file, svcErr := h.uploads.CompleteUpload(r.Context(), principal, r.PathValue("id"))
	if svcErr != nil {
		apierror.Write(w, r, svcErr)
		return
	}
	writeProto(w, r, http.StatusCreated, toProtoFile(file))
}

func (h *FileRoutes) abortUpload(w http.ResponseWriter, r *http.Request) {
	principal, err := require(r.Context(), authz.FileCreate)
	if err != nil {
		apierror.Write(w, r, err)
		return
	}
	if svcErr := h.uploads.AbortUpload(r.Context(), principal, r.PathValue("id")); svcErr != nil {
		apierror.Write(w, r, svcErr)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func parseUploadOffset(r *http.Request) (int64, *apierror.Error) {
	raw := strings.TrimSpace(r.Header.Get("Upload-Offset"))
	if raw == "" {
		return 0, apierror.InvalidField("Upload-Offset", "required")
	}
	offset, err := strconv.ParseInt(raw, 10, 64)
	if err != nil || offset < 0 {
		return 0, apierror.InvalidField("Upload-Offset", "must be a non-negative integer")
	}
	return offset, nil
}

func toUploadSessionResponse(session UploadSession) uploadSessionResponse {
	out := uploadSessionResponse{
		UploadID:  session.ID,
		Offset:    session.Offset,
		Size:      session.Size,
		ChunkSize: session.ChunkSize,
		ExpiresAt: session.ExpiresAt.UTC().Format(time.RFC3339),
	}
	if session.FileID != "" {
		if id, ok := entity.ParseFileID(session.FileID); ok {
			out.FileID = id.Format()
		}
	}
	return out
}
