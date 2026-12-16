package file

import (
	"context"
	"errors"
	"io"
	"net/http"
	"strings"
	"syscall"
	"time"

	"google.golang.org/grpc/codes"

	"github.com/lin-snow/ech0/internal/apierror"
	"github.com/lin-snow/ech0/internal/auth/authz"
	"github.com/lin-snow/ech0/internal/entity"
)

// UploadService owns resumable sessions. It never writes File rows itself;
// CompleteUpload hands the assembled temp file to FileService.
type UploadService struct {
	files  *FileService
	store  *uploadStore
	limits UploadLimits
}

func NewUploadService(files *FileService, uploadDir string, limits UploadLimits) *UploadService {
	if files == nil {
		panic("service: nil file service")
	}
	if limits.MaxChunkBytes <= 0 ||
		limits.SessionTTL <= 0 ||
		limits.SessionsPerUser <= 0 ||
		limits.ReservedBytesPerUser <= 0 ||
		limits.ReservedBytesTotal <= 0 ||
		limits.ReservedBytesPerUser > limits.ReservedBytesTotal {
		panic("service: invalid upload limits")
	}
	return &UploadService{
		files:  files,
		store:  newUploadStore(uploadDir, limits),
		limits: limits,
	}
}

func (s *UploadService) BeginUpload(ctx context.Context, actor authz.Actor, in BeginUploadInput) (UploadSession, error) {
	if err := authz.Authorize(actor, authz.FileCreate, authz.Resource{}); err != nil {
		return UploadSession{}, err
	}
	name := strings.TrimSpace(in.Name)
	if name == "" {
		return UploadSession{}, apierror.InvalidField("name", "required")
	}
	if in.Size <= 0 {
		return UploadSession{}, apierror.InvalidField("size", "must be positive")
	}
	if in.Size > s.files.maxObjectBytes {
		return UploadSession{}, uploadTooLarge()
	}
	desc, err := s.files.writable(in.StorageID, in.Size)
	if err != nil {
		return UploadSession{}, err
	}
	session, err := s.store.begin(actor.UserID(), desc.ID, name, in.Size, in.ContentType, in.Meta)
	switch {
	case errors.Is(err, errUploadQuota):
		return UploadSession{}, uploadQuota()
	case errors.Is(err, syscall.ENOSPC):
		return UploadSession{}, uploadStorageFull()
	case err != nil:
		return UploadSession{}, apierror.Internal(err)
	}
	return s.sessionView(session), nil
}

func (s *UploadService) UploadStatus(ctx context.Context, actor authz.Actor, id string) (UploadSession, error) {
	if err := authz.Authorize(actor, authz.FileCreate, authz.Resource{}); err != nil {
		return UploadSession{}, err
	}
	session, err := s.store.lookup(strings.TrimSpace(id))
	if err != nil {
		return UploadSession{}, uploadNotFound(id)
	}
	session.mu.Lock()
	defer session.mu.Unlock()
	now := s.store.now()
	if err := checkUploadSession(actor, session, now); err != nil {
		return UploadSession{}, err
	}
	return s.sessionView(session), nil
}

func (s *UploadService) AppendUpload(ctx context.Context, actor authz.Actor, id string, offset int64, body io.Reader) (UploadSession, error) {
	if err := authz.Authorize(actor, authz.FileCreate, authz.Resource{}); err != nil {
		return UploadSession{}, err
	}
	session, err := s.store.lookup(strings.TrimSpace(id))
	if err != nil {
		return UploadSession{}, uploadNotFound(id)
	}
	session.mu.Lock()
	defer session.mu.Unlock()
	now := s.store.now()
	if err := checkUploadSession(actor, session, now); err != nil {
		return UploadSession{}, err
	}
	if offset != session.offset {
		return UploadSession{}, uploadOffset()
	}
	if body == nil {
		return UploadSession{}, apierror.InvalidField("body", "required")
	}
	if _, err := session.append(body, now); err != nil {
		var maxErr *http.MaxBytesError
		switch {
		case errors.As(err, &maxErr), errors.Is(err, errUploadTooLarge):
			return UploadSession{}, uploadTooLarge()
		case errors.Is(err, errUploadNotFound):
			return UploadSession{}, uploadNotFound(id)
		case errors.Is(err, errUploadOffset):
			return UploadSession{}, uploadOffset()
		case errors.Is(err, errUploadEmpty):
			return UploadSession{}, apierror.InvalidField("body", "empty chunk")
		case errors.Is(err, errUploadComplete):
			return UploadSession{}, uploadComplete()
		case errors.Is(err, syscall.ENOSPC):
			return UploadSession{}, uploadStorageFull()
		default:
			return UploadSession{}, apierror.Internal(err)
		}
	}
	return s.sessionView(session), nil
}

func (s *UploadService) CompleteUpload(ctx context.Context, actor authz.Actor, id string) (entity.File, error) {
	if err := authz.Authorize(actor, authz.FileCreate, authz.Resource{}); err != nil {
		return entity.File{}, err
	}
	session, err := s.store.lookup(strings.TrimSpace(id))
	if err != nil {
		return entity.File{}, uploadNotFound(id)
	}
	session.mu.Lock()
	now := s.store.now()
	if err := checkUploadSession(actor, session, now); err != nil {
		session.mu.Unlock()
		return entity.File{}, err
	}
	if session.completed {
		fileID := session.fileID
		session.mu.Unlock()
		return s.files.active(ctx, fileID)
	}
	if session.offset != session.size {
		session.mu.Unlock()
		return entity.File{}, uploadIncomplete()
	}
	if session.file == nil {
		session.mu.Unlock()
		return entity.File{}, uploadNotFound(id)
	}
	if _, err := session.file.Seek(0, io.SeekStart); err != nil {
		session.mu.Unlock()
		return entity.File{}, apierror.Internal(err)
	}
	file, err := s.files.createManaged(ctx, actor, UploadInput{
		StorageID:   session.storageID,
		Name:        session.name,
		Size:        session.size,
		ContentType: session.contentType,
		Body:        session.file,
		Meta:        session.meta,
	})
	if err != nil {
		session.mu.Unlock()
		return entity.File{}, err
	}
	session.completed = true
	session.fileID = file.ID
	session.expires = now.Add(s.limits.SessionTTL)
	session.closeLocked()
	session.mu.Unlock()
	s.store.release(session)
	return file, nil
}

func (s *UploadService) AbortUpload(ctx context.Context, actor authz.Actor, id string) error {
	if err := authz.Authorize(actor, authz.FileCreate, authz.Resource{}); err != nil {
		return err
	}
	err := s.store.abort(strings.TrimSpace(id), actor.UserID(), s.store.now())
	switch {
	case errors.Is(err, errUploadNotFound):
		return uploadNotFound(id)
	case errors.Is(err, errUploadExpired):
		return uploadExpired()
	case errors.Is(err, errUploadComplete):
		return uploadComplete()
	case err != nil:
		return apierror.Internal(err)
	default:
		return nil
	}
}

func checkUploadSession(actor authz.Actor, session *uploadSession, now time.Time) error {
	if session.done || session.userID != actor.UserID() {
		return uploadNotFound(session.id)
	}
	if !now.Before(session.expires) {
		return uploadExpired()
	}
	return nil
}

func (s *UploadService) sessionView(session *uploadSession) UploadSession {
	out := UploadSession{
		ID:        session.id,
		Offset:    session.offset,
		Size:      session.size,
		ChunkSize: s.limits.MaxChunkBytes,
		ExpiresAt: session.expires.UTC(),
	}
	if session.completed {
		out.FileID = session.fileID.Format()
	}
	return out
}

func uploadNotFound(id string) *apierror.Error {
	return apierror.NotFound("upload", id)
}

func uploadExpired() *apierror.Error {
	return apierror.New(codes.FailedPrecondition, apierror.ReasonUploadExpired, "upload expired").
		WithHTTPStatus(http.StatusGone)
}

func uploadOffset() *apierror.Error {
	return apierror.Aborted(apierror.ReasonUploadOffset, "offset does not match committed size")
}

func uploadIncomplete() *apierror.Error {
	return apierror.Aborted(apierror.ReasonUploadIncomplete, "upload is not complete")
}

func uploadComplete() *apierror.Error {
	return apierror.Aborted(apierror.ReasonUploadComplete, "upload is already completed")
}

func uploadQuota() *apierror.Error {
	return apierror.New(codes.ResourceExhausted, apierror.ReasonQuotaExceeded, "upload quota exceeded").
		WithHTTPStatus(http.StatusTooManyRequests)
}

func uploadStorageFull() *apierror.Error {
	return apierror.New(codes.ResourceExhausted, apierror.ReasonStorageFull, "storage is full").
		WithHTTPStatus(http.StatusInsufficientStorage)
}

func uploadTooLarge() *apierror.Error {
	return apierror.New(codes.ResourceExhausted, apierror.ReasonPayloadTooLarge, "payload too large").
		WithHTTPStatus(http.StatusRequestEntityTooLarge)
}
