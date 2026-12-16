package file

import (
	"context"
	"errors"
	"io"

	"github.com/lin-snow/ech0/internal/auth/authz"
	"github.com/lin-snow/ech0/internal/entity"
	"github.com/lin-snow/ech0/internal/ratelimit"
	"github.com/lin-snow/ech0/internal/storage"
)

// Limits is the HTTP transport budget. Byte ownership stays with
// UploadLimits; this type only governs request parsing.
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

// Transport is the file surface this transport needs. Upload sessions live in
// their own interface so handlers cannot reach them accidentally.
type Transport interface {
	Upload(ctx context.Context, actor authz.Actor, in UploadInput) (entity.File, error)
	Delete(ctx context.Context, actor authz.Actor, id entity.FileID) error
	Get(ctx context.Context, actor authz.Actor, id entity.FileID) (entity.File, error)
	Open(ctx context.Context, f entity.File, rng *storage.Range) (*storage.Object, error)
	SetMeta(ctx context.Context, actor authz.Actor, id entity.FileID, kind entity.MetaKind, payload any) (entity.File, error)
	AnalyzeLivePhoto(ctx context.Context, actor authz.Actor, in AnalyzeInput) (LivePhotoResult, error)
	Storages(ctx context.Context, actor authz.Actor) ([]storage.Mount, error)
	UploadStorages(ctx context.Context, actor authz.Actor) ([]storage.Mount, error)
	DefaultStorage() string
}

type UploadSessions interface {
	BeginUpload(ctx context.Context, actor authz.Actor, in BeginUploadInput) (UploadSession, error)
	UploadStatus(ctx context.Context, actor authz.Actor, id string) (UploadSession, error)
	AppendUpload(ctx context.Context, actor authz.Actor, id string, offset int64, body io.Reader) (UploadSession, error)
	CompleteUpload(ctx context.Context, actor authz.Actor, id string) (entity.File, error)
	AbortUpload(ctx context.Context, actor authz.Actor, id string) error
}

// RouteSet carries the two service ports and the transport limits the file
// routes need. Both services are required.
type RouteSet struct {
	Files   Transport
	Uploads UploadSessions
	Limits  Limits
}

func NewServer(module RouteSet, limiter ratelimit.Limiter) *Server {
	return &Server{handler: NewFileRoutes(module.Files, module.Uploads, module.Limits, limiter)}
}
