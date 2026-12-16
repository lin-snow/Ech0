package file

import (
	"fmt"
	"net/http"

	"github.com/lin-snow/ech0/internal/ratelimit"
)

// Handler serves the file HTTP surface: uploads, content and storage menus.
// JSON metadata CRUD belongs to the proto API.
type FileRoutes struct {
	svc     Transport
	uploads UploadSessions
	limiter ratelimit.Limiter
	limits  Limits
}

// NewFileRoutes builds the file handlers. The caller registers them on the root
// mux.
func NewFileRoutes(svc Transport, uploads UploadSessions, limits Limits, limiter ratelimit.Limiter) *FileRoutes {
	if svc == nil {
		panic("files: nil Transport")
	}
	if uploads == nil {
		panic("files: nil UploadSessions")
	}
	if err := limits.validate(); err != nil {
		panic(fmt.Sprintf("files: invalid limits: %v", err))
	}
	return &FileRoutes{
		svc:     svc,
		uploads: uploads,
		limiter: limiter,
		limits:  limits,
	}
}

// Register adds the file routes to mux.
func (h *FileRoutes) Register(mux *http.ServeMux) {
	mux.HandleFunc("POST /files/upload", h.uploadMultipart)
	mux.HandleFunc("POST /files/livephoto", h.livePhoto)
	mux.HandleFunc("POST /files/uploads", h.createUpload)
	mux.HandleFunc("GET /files/uploads/{id}/status", h.uploadStatus)
	mux.HandleFunc("PATCH /files/uploads/{id}", h.appendUpload)
	mux.HandleFunc("POST /files/uploads/{id}/complete", h.completeUpload)
	mux.HandleFunc("DELETE /files/uploads/{id}", h.abortUpload)
	mux.HandleFunc("GET /files/{id}/content", h.content)
	mux.HandleFunc("HEAD /files/{id}/content", h.content)
	mux.HandleFunc("GET /files/storages", h.uploadStorages)
	mux.HandleFunc("GET /storages", h.storages)
}
