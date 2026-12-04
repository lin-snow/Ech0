package files

import (
	"context"
	"errors"
	"io"

	"github.com/lin-snow/ech0/internal/authz"
	"github.com/lin-snow/ech0/internal/entity"
	"github.com/lin-snow/ech0/internal/ratelimit"
	"github.com/lin-snow/ech0/internal/service"
	"github.com/lin-snow/ech0/internal/storage"
)

// Limits is the HTTP transport budget. Byte ownership stays with
// service.UploadLimits; this type only governs request parsing.
type Limits struct {
	MaxMultipartBytes    int64
	MultipartMemoryBytes int64
	MaxChunkBytes        int64
}

func (l Limits) validate() error {
	switch {
	case l.MaxMultipartBytes <= 0:
		return errors.New("max multipart bytes must be positive")
	case l.MultipartMemoryBytes <= 0:
		return errors.New("multipart memory bytes must be positive")
	case l.MultipartMemoryBytes > l.MaxMultipartBytes:
		return errors.New("multipart memory must not exceed the multipart body")
	case l.MaxChunkBytes <= 0:
		return errors.New("max chunk bytes must be positive")
	default:
		return nil
	}
}

// Service is the file surface this transport needs. Upload sessions live in
// their own interface so handlers cannot reach them accidentally.
type Service interface {
	Upload(ctx context.Context, actor authz.Actor, in service.UploadInput) (entity.File, error)
	Delete(ctx context.Context, actor authz.Actor, id entity.FileID) error
	Get(ctx context.Context, actor authz.Actor, id entity.FileID) (entity.File, error)
	Content(ctx context.Context, actor authz.Actor, id entity.FileID, rng *storage.Range) (entity.File, *storage.Object, error)
	Storages(ctx context.Context, actor authz.Actor) ([]storage.Mount, error)
	UploadStorages(ctx context.Context, actor authz.Actor) ([]storage.Mount, error)
}

type UploadService interface {
	BeginUpload(ctx context.Context, actor authz.Actor, in service.BeginUploadInput) (service.UploadSession, error)
	UploadStatus(ctx context.Context, actor authz.Actor, id string) (service.UploadSession, error)
	AppendUpload(ctx context.Context, actor authz.Actor, id string, offset int64, body io.Reader) (service.UploadSession, error)
	CompleteUpload(ctx context.Context, actor authz.Actor, id string) (entity.File, error)
	AbortUpload(ctx context.Context, actor authz.Actor, id string) error
}

// Module carries the two service ports and the transport limits the file
// routes need. Both services are required.
type Module struct {
	Files   Service
	Uploads UploadService
	Limits  Limits
}

func NewModule(module Module, limiter ratelimit.Limiter) *Server {
	return &Server{handler: NewHandler(module.Files, module.Uploads, module.Limits, limiter)}
}
