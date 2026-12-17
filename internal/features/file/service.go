package file

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"mime"
	"net/http"
	"net/url"
	"path"
	"slices"
	"strings"
	"time"
	"uuid"

	"google.golang.org/grpc/codes"

	"github.com/lin-snow/ech0/internal/apierror"
	"github.com/lin-snow/ech0/internal/auth/authz"
	"github.com/lin-snow/ech0/internal/entity"
	"github.com/lin-snow/ech0/internal/pagination"
	"github.com/lin-snow/ech0/internal/pagination/cursor"
	"github.com/lin-snow/ech0/internal/storage"
)

const (
	purgeRetention = 24 * time.Hour
	sweepLease     = 10 * time.Minute
	sniffSize      = 512
	sweepBatch     = 100
	localMountID   = "local"
)

// FileService is the file policy: mount choice, MIME, tombstones, and the
// sweep. It owns no bytes and no SQL beyond the ports.
type FileService struct {
	stg             *storage.Storage
	repo            FileStore
	echoes          EchoOwner
	view            *displayCache
	maxObjectBytes  int64
	orphanRetention time.Duration
	defaultStorage  func() string
}

func NewFileService(stg *storage.Storage, repo FileStore, echoes EchoOwner, maxObjectBytes int64, orphanRetention time.Duration) *FileService {
	if stg == nil || repo == nil || echoes == nil {
		panic("service: nil storage, files or echoes repository")
	}
	if maxObjectBytes <= 0 {
		panic("service: max object bytes must be positive")
	}
	if orphanRetention < 0 {
		panic("service: orphan retention must not be negative")
	}
	return &FileService{
		stg:             stg,
		repo:            repo,
		echoes:          echoes,
		view:            newDisplayCache(),
		maxObjectBytes:  maxObjectBytes,
		orphanRetention: orphanRetention,
	}
}

// SetDefaultStorage registers the setting that names the instance's default
// upload mount. It is expected during app construction and read-only afterward.
func (s *FileService) SetDefaultStorage(fn func() string) {
	s.defaultStorage = fn
}

// DefaultStorage is the mount the instance advertises for new attachments.
// Uploads still name their mount explicitly; this only feeds the uploader menu.
func (s *FileService) DefaultStorage() string {
	if s.defaultStorage == nil {
		return localMountID
	}
	if id := strings.TrimSpace(s.defaultStorage()); id != "" {
		return id
	}
	return localMountID
}

// Upload stores bytes and the row together. The mount assigns the key; a
// failed insert deletes the just-written object so no orphan survives.
func (s *FileService) Upload(ctx context.Context, actor authz.Actor, in UploadInput) (entity.File, error) {
	return s.createManaged(ctx, actor, in)
}

func (s *FileService) createManaged(ctx context.Context, actor authz.Actor, in UploadInput) (entity.File, error) {
	if err := authz.Authorize(actor, authz.FileCreate, authz.Resource{}); err != nil {
		return entity.File{}, err
	}
	if in.Size > s.maxObjectBytes {
		return entity.File{}, uploadTooLarge()
	}
	storageID := strings.TrimSpace(in.StorageID)
	if storageID == "" {
		return entity.File{}, apierror.InvalidField("storage", "is required")
	}
	desc, err := s.writable(storageID, in.Size)
	if err != nil {
		return entity.File{}, err
	}

	body, mimeType := sniffBody(in.Body, in.ContentType)
	meta := in.Meta
	info, err := s.stg.Put(ctx, storage.Put{
		StorageID:   desc.ID,
		Size:        in.Size,
		ContentType: mimeType,
		Body:        body,
	})
	if err != nil {
		return entity.File{}, s.mapError(err)
	}

	now := time.Now()
	f := entity.NewFile(entity.FileID(uuid.NewV7()), now)
	f.Kind = entity.FileKindManaged
	f.UploaderID = actor.UserID()
	f.Name = in.Name
	f.MIMEType = mimeType
	f.Size = info.Size
	f.Checksum = info.Checksum
	f.StorageID = desc.ID
	f.StorageKey = string(info.Key)
	if err := s.repo.CreateWithMetadata(ctx, f, meta); err != nil {
		_ = s.stg.Delete(ctx, desc.ID, info.Key)
		return entity.File{}, s.mapError(err)
	}
	if meta != nil {
		meta.FileID = f.ID
		f.Meta = meta
	}
	return f, nil
}

// CreateLink stores a URL as a linked file. It owns no bytes and never touches
// a mount: the row is the whole record.
func (s *FileService) CreateLink(ctx context.Context, actor authz.Actor, in LinkInput) (entity.File, error) {
	if err := authz.Authorize(actor, authz.FileCreate, authz.Resource{}); err != nil {
		return entity.File{}, err
	}
	raw := strings.TrimSpace(in.URL)
	u, err := url.Parse(raw)
	if err != nil || !u.IsAbs() || u.Host == "" || u.User != nil ||
		(u.Scheme != "http" && u.Scheme != "https") || len(raw) > 4096 {
		return entity.File{}, apierror.InvalidField("url", "must be an absolute http or https URL without credentials")
	}

	name := strings.TrimSpace(in.Name)
	if name == "" {
		name = linkName(u)
	}
	mimeType := in.ContentType
	if mimeType == "" {
		mimeType = mime.TypeByExtension(path.Ext(name))
		if mimeType == "" {
			mimeType = "text/uri-list"
		}
	}

	alt, apiErr := normalizeAlt(in.Alt)
	if apiErr != nil {
		return entity.File{}, apiErr
	}

	now := time.Now()
	f := entity.NewFile(entity.FileID(uuid.NewV7()), now)
	f.Kind = entity.FileKindLinked
	f.UploaderID = actor.UserID()
	f.Name = name
	f.Alt = alt
	f.MIMEType = mimeType
	f.URL = raw
	if err := s.repo.Create(ctx, f); err != nil {
		return entity.File{}, s.mapError(err)
	}
	return f, nil
}

// Open serves bytes for a File the caller already resolved and authorized
// through Get. It performs no lookup and no authorization of its own.
func (s *FileService) Open(ctx context.Context, f entity.File, rng *storage.Range) (*storage.Object, error) {
	if f.Kind == entity.FileKindLinked {
		return &storage.Object{URL: f.URL}, nil
	}
	obj, err := s.stg.Get(ctx, f.StorageID, storage.Key(f.StorageKey), rng)
	if err != nil {
		return nil, s.mapError(err)
	}
	return obj, nil
}

// ClaimSystem makes an unbound upload the instance logo. The settings handler
// has already checked the admin permission.
func (s *FileService) ClaimSystem(ctx context.Context, rawID string) error {
	id, ok := entity.ParseFileID(strings.TrimSpace(rawID))
	if !ok {
		return apierror.InvalidField("logoFileId", "must be a file id such as \"file_<uuid>\"")
	}
	f, err := s.active(ctx, id)
	if err != nil {
		return err
	}
	if f.UploaderID == (entity.UserID{}) {
		return apierror.InvalidField("logoFileId", "file has no uploader")
	}
	if f.Owner.Kind == entity.FileOwnerSystem && f.Owner.OwnerID == "logo" {
		return nil
	}
	if err := s.repo.ClaimPublicOwner(ctx, id, entity.FileOwnerSystem, "logo", time.Now().UTC()); err != nil {
		if errors.Is(err, entity.ErrFileOwnerConflict) {
			return apierror.Aborted(apierror.ReasonConflict, "file is already in use")
		}
		return apierror.Internal(err)
	}
	return nil
}

func (s *FileService) Get(ctx context.Context, actor authz.Actor, id entity.FileID) (entity.File, error) {
	f, err := s.display(ctx, id)
	if err != nil {
		return entity.File{}, err
	}
	if f.Status() != entity.StatusActive {
		return entity.File{}, notFound()
	}
	if err := s.authorizeOwner(ctx, actor, authz.FileRead, f); err != nil {
		return entity.File{}, err
	}
	return f, nil
}

// authorizeOwner applies the file's single parent policy. The action travels
// with the decision so a refusal names what was attempted, not just the file.
func (s *FileService) authorizeOwner(ctx context.Context, actor authz.Actor, action authz.Action, f entity.File) error {
	hidden := func() error {
		return &authz.DenialError{Action: action.Name(), Resource: authz.ResourceFile, Reason: authz.ReasonHidden}
	}
	owner := f.Owner
	switch owner.Kind {
	case entity.FileOwnerUpload:
		if !actor.Authenticated() || actor.UserID().String() != owner.OwnerID {
			return hidden()
		}
		return nil
	case entity.FileOwnerAvatar, entity.FileOwnerSystem:
		return nil
	case entity.FileOwnerEcho:
		echoID, ok := entity.ParseEchoID(owner.OwnerID)
		if !ok {
			return apierror.Internal(fmt.Errorf("service: bad echo id %q", owner.OwnerID))
		}
		e, err := s.echoes.GetAccess(ctx, echoID)
		if err != nil {
			if errors.Is(err, entity.ErrNotFound) {
				return hidden()
			}
			// The parent could not be loaded, so no decision was reached:
			// retryable, and never a claim about the caller.
			return &authz.IndeterminateError{Err: err}
		}
		return authz.Authorize(actor, authz.EchoRead, authz.EchoResource(e))
	default:
		return hidden()
	}
}

func (s *FileService) Rename(ctx context.Context, actor authz.Actor, id entity.FileID, name string) (entity.File, error) {
	current, err := s.active(ctx, id)
	if err != nil {
		return entity.File{}, err
	}
	if err := authz.Authorize(actor, authz.FileUpdate, authz.FileResource(current)); err != nil {
		return entity.File{}, err
	}
	f, err := s.repo.UpdateName(ctx, id, name, time.Now())
	if err != nil {
		return entity.File{}, s.mapError(err)
	}
	s.invalidateDisplay()
	return f, nil
}

// maxAltRunes bounds the authored description so a feed payload stays finite.
const maxAltRunes = 500

// normalizeAlt trims the authored description and bounds it. An empty value is
// valid: it means the author has not described the file.
func normalizeAlt(alt string) (string, *apierror.Error) {
	alt = strings.TrimSpace(alt)
	if len([]rune(alt)) > maxAltRunes {
		return "", apierror.InvalidField("alt", "must be at most 500 characters")
	}
	return alt, nil
}

// SetAlt stores the description assistive technology announces. It is read for
// accessibility and feeds, never for a layout or authorization decision.
func (s *FileService) SetAlt(ctx context.Context, actor authz.Actor, id entity.FileID, alt string) (entity.File, error) {
	current, err := s.active(ctx, id)
	if err != nil {
		return entity.File{}, err
	}
	if err := authz.Authorize(actor, authz.FileUpdate, authz.FileResource(current)); err != nil {
		return entity.File{}, err
	}
	normalized, apiErr := normalizeAlt(alt)
	if apiErr != nil {
		return entity.File{}, apiErr
	}
	f, err := s.repo.UpdateAlt(ctx, id, normalized, time.Now())
	if err != nil {
		return entity.File{}, s.mapError(err)
	}
	s.invalidateDisplay()
	return f, nil
}

// SetMeta stores the uploader's display metadata. It is display-only: it never
// affects authorization, quota, or the bytes a reader receives.
func (s *FileService) SetMeta(ctx context.Context, actor authz.Actor, id entity.FileID, kind entity.MetaKind, payload any) (entity.File, error) {
	current, err := s.active(ctx, id)
	if err != nil {
		return entity.File{}, err
	}
	if err := authz.Authorize(actor, authz.FileUpdate, authz.FileResource(current)); err != nil {
		return entity.File{}, err
	}
	// Motion is server-written: a client update keeps the block the analyzer
	// stored, so editing a width never un-groups a Live Photo.
	if current.Meta != nil {
		if stored := current.Meta.MotionMeta(); stored != nil {
			switch p := payload.(type) {
			case *entity.ImageMeta:
				p.Motion = stored
			case *entity.VideoMeta:
				p.Motion = stored
			}
		}
	}
	meta, err := entity.NewFileMeta(id, kind, payload, time.Now())
	if err != nil {
		return entity.File{}, apierror.InvalidField("meta", "dimensions and durations must be positive and within display bounds")
	}
	if err := s.repo.SetMetadata(ctx, id, *meta, time.Now()); err != nil {
		return entity.File{}, s.mapError(err)
	}
	s.invalidateDisplay()
	current.Meta = meta
	return current, nil
}

func (s *FileService) Delete(ctx context.Context, actor authz.Actor, id entity.FileID) error {
	current, err := s.active(ctx, id)
	if err != nil {
		return err
	}
	if err := authz.Authorize(actor, authz.FileDelete, authz.FileResource(current)); err != nil {
		return err
	}
	owner := current.Owner
	if owner.Kind != entity.FileOwnerUpload {
		return apierror.Aborted(apierror.ReasonConflict, "file is still in use")
	}
	if current.Kind == entity.FileKindLinked {
		if err := s.repo.DeleteNow(ctx, id); err != nil {
			return s.mapError(err)
		}
		s.invalidateDisplay()
		return nil
	}
	now := time.Now()
	if _, err := s.repo.Tombstone(ctx, id, now, now.Add(purgeRetention)); err != nil {
		return s.mapError(err)
	}
	s.invalidateDisplay()
	return nil
}

func (s *FileService) Storages(ctx context.Context, actor authz.Actor) ([]storage.Mount, error) {
	if err := authz.Authorize(actor, authz.FileManage, authz.Resource{}); err != nil {
		return nil, err
	}
	return s.stg.Mounts(), nil
}

// UploadStorages is the uploader-facing subset: enabled mounts that can accept
// new bytes. It deliberately hides disabled/read-only mounts.
func (s *FileService) UploadStorages(ctx context.Context, actor authz.Actor) ([]storage.Mount, error) {
	if err := authz.Authorize(actor, authz.FileCreate, authz.Resource{}); err != nil {
		return nil, err
	}
	mounts := s.stg.Mounts()
	out := make([]storage.Mount, 0, len(mounts))
	for _, mount := range mounts {
		if mount.Enabled && uploadable(mount) {
			out = append(out, mount)
		}
	}
	return out, nil
}

// CleanupOrphans tombstones files that no echo, avatar, or logo references and
// that have stayed unbound past the retention window. It only marks rows; the
// sweep deletes bytes after the usual purge grace period. A non-positive
// retention disables the pass.
func (s *FileService) CleanupOrphans(ctx context.Context, now time.Time) error {
	if s.orphanRetention <= 0 {
		return nil
	}
	n, err := s.repo.TombstoneOrphans(ctx, now.Add(-s.orphanRetention), now, now.Add(purgeRetention))
	if err != nil {
		return s.mapError(err)
	}
	if n > 0 {
		s.invalidateDisplay()
		slog.Info("files: tombstoned orphan files", "count", n, "retention", s.orphanRetention)
	}
	return nil
}

// Sweep destroys due tombstones: bytes first, row last, so a crash repeats
// the object delete instead of losing the address.
func (s *FileService) Sweep(ctx context.Context, now time.Time) error {
	leaseUntil := now.Add(sweepLease)
	items, err := s.repo.ClaimPurge(ctx, now, leaseUntil, sweepBatch)
	if err != nil {
		return err
	}
	if len(items) > 0 {
		defer s.invalidateDisplay()
	}

	var errs []error
	for _, item := range items {
		if item.StorageKey != "" {
			err := s.stg.Delete(ctx, item.StorageID, storage.Key(item.StorageKey))
			// A vanished mount or a provider that cannot delete still frees
			// the row: the bytes are unreachable either way.
			if err != nil &&
				!errors.Is(err, storage.ErrNotFound) &&
				!errors.Is(err, storage.ErrFSNotFound) &&
				!errors.Is(err, storage.ErrUnsupported) {
				errs = append(errs, err)
				continue
			}
		}
		if err := s.repo.Purge(ctx, item.ID, leaseUntil); err != nil {
			errs = append(errs, err)
		}
	}
	return errors.Join(errs...)
}

func (s *FileService) descriptor(id string, ok func(storage.Mount) bool) (storage.Descriptor, error) {
	if id == "" {
		return storage.Descriptor{}, apierror.InvalidField("storage_id", "is required")
	}
	mounts := s.stg.Mounts()
	if len(mounts) == 0 {
		return storage.Descriptor{}, apierror.New(codes.FailedPrecondition, apierror.ReasonNoStorage, "no storage configured")
	}
	i := slices.IndexFunc(mounts, func(m storage.Mount) bool { return m.ID == id })
	if i < 0 {
		return storage.Descriptor{}, apierror.InvalidField("storage_id", "unknown storage")
	}
	m := mounts[i]
	if !m.Enabled {
		return storage.Descriptor{}, apierror.New(codes.FailedPrecondition, apierror.ReasonStorageDisabled, "storage is disabled")
	}
	if !m.Ready {
		return storage.Descriptor{}, apierror.New(codes.FailedPrecondition, apierror.ReasonStorageUnavailable, "storage is not ready")
	}
	if !ok(m) {
		return storage.Descriptor{}, apierror.InvalidField("storage_id", "storage does not support this operation")
	}
	return m.Descriptor, nil
}

// writable resolves the mount and enforces both the process object limit and
// the provider's advisory limit. Every managed write goes through here.
func (s *FileService) writable(storageID string, size int64) (storage.Descriptor, error) {
	desc, err := s.descriptor(storageID, writable)
	if err != nil {
		return storage.Descriptor{}, err
	}
	if desc.MaxObjectSize > 0 && size > desc.MaxObjectSize {
		return storage.Descriptor{}, apierror.InvalidField("size", "exceeds the mount limit")
	}
	return desc, nil
}

func uploadable(m storage.Mount) bool {
	return m.Ready && m.Caps&storage.CapWrite != 0
}

func writable(m storage.Mount) bool {
	return m.Caps&storage.CapWrite != 0
}

func linkName(u *url.URL) string {
	if base := path.Base(u.Path); base != "." && base != "/" && base != "" {
		return base
	}
	if u.Host != "" {
		return u.Host
	}
	return "link"
}

func (s *FileService) active(ctx context.Context, id entity.FileID) (entity.File, error) {
	f, err := s.repo.Get(ctx, id)
	if err != nil {
		return entity.File{}, s.mapError(err)
	}
	if f.Status() != entity.StatusActive {
		// A deleted row is gone: it looks like absence to the API.
		return entity.File{}, notFound()
	}
	return f, nil
}

// sniffBody peeks at the first bytes without making a seekable body
// unseekable. Multipart parts support ReaderAt, which lets the S3 provider
// hash and rewind the original stream instead of spooling it to a temp file.
func sniffBody(body io.Reader, declared string) (io.Reader, string) {
	if ra, ok := body.(io.ReaderAt); ok {
		head := make([]byte, sniffSize)
		n, err := ra.ReadAt(head, 0)
		if err == nil || errors.Is(err, io.EOF) {
			return body, sniffBytes(head[:n], declared)
		}
	}
	br := bufio.NewReaderSize(body, sniffSize)
	return br, sniff(br, declared)
}

// sniff peeks without consuming: the peeked bytes are still in the reader the
// provider stores.
func sniff(br *bufio.Reader, declared string) string {
	head, _ := br.Peek(sniffSize)
	return sniffBytes(head, declared)
}

// sniffBytes fills a missing content type from the bytes. A declared type
// always wins: the client knows a MOV's `qt  ` brand or a HEIC container that
// the sniffer reports as application/octet-stream, and sniffing can only lose
// what the sender already knows.
func sniffBytes(head []byte, declared string) string {
	if declared != "" || len(head) == 0 {
		return declared
	}
	sniffed := http.DetectContentType(head)
	if sniffed == "application/octet-stream" {
		return ""
	}
	return sniffed
}

func notFound() *apierror.Error {
	return apierror.New(codes.NotFound, "FILE_NOT_FOUND", "file not found").
		WithHTTPStatus(http.StatusNotFound)
}

func (s *FileService) mapError(err error) error {
	if err == nil {
		return nil
	}
	if _, ok := errors.AsType[*apierror.Error](err); ok {
		return err
	}
	switch {
	case errors.Is(err, entity.ErrDuplicate), errors.Is(err, entity.ErrConflict):
		return apierror.New(codes.AlreadyExists, "FILE_CONFLICT", "file already exists").
			WithHTTPStatus(http.StatusConflict)
	case errors.Is(err, entity.ErrNotFound), errors.Is(err, storage.ErrNotFound):
		return notFound()
	case errors.Is(err, storage.ErrFSNotFound), errors.Is(err, storage.ErrInvalidKey):
		return apierror.InvalidField("storage_id", "unknown storage")
	case errors.Is(err, storage.ErrRangeNotSatisfiable):
		return apierror.New(codes.OutOfRange, "RANGE_NOT_SATISFIABLE", "range not satisfiable").
			WithHTTPStatus(http.StatusRequestedRangeNotSatisfiable)
	case errors.Is(err, storage.ErrInvalidRange):
		return apierror.InvalidField("range", "invalid range")
	default:
		return apierror.Internal(err)
	}
}

// FileListInput is one file-browser page request. The service owns page-size
// normalization, filter validation, and the opaque token.
type FileListInput struct {
	PageSize   int32
	PageToken  string
	Search     string
	Status     string
	StorageID  string
	UploaderID string
}

type FilePage struct {
	Items         []entity.File
	NextPageToken string
}

// List returns one keyset page: the caller's own uploads plus public
// avatar/system assets. File managers see all rows.
func (s *FileService) List(ctx context.Context, actor authz.Actor, in FileListInput) (FilePage, error) {
	if err := authz.Admit(actor, authz.FileRead); err != nil {
		return FilePage{}, err
	}
	limit, err := pagination.Limit(in.PageSize)
	if err != nil {
		return FilePage{}, apierror.InvalidField("page_size", "must not be negative")
	}
	search := strings.TrimSpace(in.Search)
	if len(search) > 128 {
		return FilePage{}, apierror.InvalidField("search", "must be at most 128 bytes")
	}
	status := entity.FileStatus(strings.ToLower(strings.TrimSpace(in.Status)))
	switch status {
	case "", entity.StatusActive, entity.StatusDeleting:
	default:
		return FilePage{}, apierror.InvalidField("status", "must be active or deleting")
	}
	uploaderID := strings.TrimSpace(in.UploaderID)
	var uploader *entity.UserID
	if uploaderID != "" {
		id, ok := entity.ParseUserID(uploaderID)
		if !ok {
			return FilePage{}, apierror.InvalidField("uploader_id", "must be a user id")
		}
		uploader = &id
	}
	storageID := strings.TrimSpace(in.StorageID)
	order := pagination.NormalizedSort{By: "created_at", Order: pagination.OrderDesc}
	hash := pagination.Hash(
		pagination.KindFile,
		order.TokenOrder(),
		search,
		string(status),
		storageID,
		uploaderText(uploader),
		actor.CursorKey(),
	)
	token, err := cursor.Decode(in.PageToken, pagination.KindFile, order.TokenOrder(), hash)
	if err != nil {
		return FilePage{}, apierror.InvalidField("page_token", "page_token does not match the request")
	}
	var statusFilter *entity.FileStatus
	if status != "" {
		statusFilter = &status
	}
	var viewer *entity.UserID
	if actor.Authenticated() {
		id := actor.UserID()
		viewer = &id
	}
	var storage *string
	if storageID != "" {
		storage = &storageID
	}
	page, err := s.repo.ListPage(ctx, FileList{
		ViewerID:   viewer,
		All:        actor.HasScope(authz.ScopeFileManage),
		Status:     statusFilter,
		StorageID:  storage,
		UploaderID: uploader,
		Search:     search,
		After:      token.After(),
		Limit:      limit,
	})
	if err != nil {
		return FilePage{}, s.mapError(err)
	}
	next := ""
	if page.Next != nil {
		next, err = cursor.Encode(pagination.Token{
			Version:    pagination.Version,
			Kind:       pagination.KindFile,
			Order:      order.TokenOrder(),
			Key:        *page.Next,
			FilterHash: hash,
		})
		if err != nil {
			return FilePage{}, apierror.Internal(err)
		}
	}
	return FilePage{Items: page.Items, NextPageToken: next}, nil
}

func uploaderText(id *entity.UserID) string {
	if id == nil {
		return ""
	}
	return id.String()
}
