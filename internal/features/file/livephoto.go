package file

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"io"
	"time"

	"github.com/lin-snow/ech0/internal/apierror"
	"github.com/lin-snow/ech0/internal/auth/authz"
	"github.com/lin-snow/ech0/internal/entity"
	"github.com/lin-snow/ech0/internal/storage"
	"github.com/lin-snow/ech0/pkg/livephoto"
)

// Rejection reasons are stable wire values: a caller renders the reason, not
// the package error.
const (
	reasonNoEmbeddedVideo    = "no_embedded_video"
	reasonIdentifierMissing  = "missing_identifier"
	reasonIdentifierMismatch = "identifier_mismatch"
	reasonWrongKind          = "wrong_kind"
)

// AnalyzeInput is one Live Photo candidate: the shape the caller expects and
// the stored files that should form it.
type AnalyzeInput struct {
	Family string
	IDs    []entity.FileID
}

// LivePhotoFile is one analyzed file and what the bytes say it contributes.
type LivePhotoFile struct {
	File   entity.File
	Role   entity.MotionRole
	Motion entity.MotionMeta
}

// LivePhotoResult is the verdict. A negative verdict is a successful call:
// nothing was written and the files stay ordinary images and videos.
type LivePhotoResult struct {
	Detected bool
	Reason   string
	GroupID  string
	Files    []LivePhotoFile
}

// analyzeReadBytes is the window the storage adapter keeps: the package reads
// sequentially around each offset, so one cached block answers a burst of
// header reads with a single ranged GET.
const analyzeReadBytes = 256 << 10

// AnalyzeLivePhoto identifies one Live Photo from files that are already
// stored. It accepts exactly one Android file or exactly two Apple files, and
// commits the motion metadata only after the package proved the shape.
func (s *FileService) AnalyzeLivePhoto(ctx context.Context, actor authz.Actor, in AnalyzeInput) (LivePhotoResult, error) {
	family, err := analyzeFamily(in.Family)
	if err != nil {
		return LivePhotoResult{}, err
	}
	if err := analyzeCount(family, in.IDs); err != nil {
		return LivePhotoResult{}, err
	}

	files := make([]entity.File, len(in.IDs))
	readers := make([]*objectReader, len(in.IDs))
	for i, id := range in.IDs {
		f, err := s.active(ctx, id)
		if err != nil {
			return LivePhotoResult{}, err
		}
		if err := authz.Authorize(actor, authz.FileUpdate, authz.FileResource(f)); err != nil {
			// Another user's file is indistinguishable from a missing one.
			return LivePhotoResult{}, notFound()
		}
		if f.Kind != entity.FileKindManaged || f.Size <= 0 {
			return LivePhotoResult{Reason: rejectReason(family, livephoto.ErrWrongKind)}, nil
		}
		files[i] = f
		readers[i] = s.readerFor(ctx, f)
	}

	sources := make([]livephoto.Source, len(files))
	for i := range files {
		sources[i] = livephoto.Source{R: readers[i], Size: files[i].Size}
	}
	found, err := livephoto.Analyze(family, sources...)
	if err != nil {
		for _, r := range readers {
			if r.err != nil {
				return LivePhotoResult{}, apierror.Internal(r.err)
			}
		}
		return LivePhotoResult{Reason: rejectReason(family, err)}, nil
	}

	groupID := ""
	if family == livephoto.FamilyPair {
		for _, file := range found.Files {
			if file.PairID != "" {
				groupID = livePhotoGroup(file.PairID)
				break
			}
		}
	}

	now := time.Now()
	out := LivePhotoResult{Detected: true, GroupID: groupID}
	metas := make([]entity.FileMeta, 0, len(files))
	out.Files = make([]LivePhotoFile, 0, len(files))
	for i, file := range found.Files {
		role := entity.MotionRole(file.Role)
		motion := entity.MotionMeta{
			Family: entity.MotionFamily(family),
			Role:   role,
		}
		switch family {
		case livephoto.FamilySingle:
			if !fitsFile(files[i].Size, file.Motion.VideoOffset, file.Motion.VideoLength) {
				return LivePhotoResult{Reason: reasonNoEmbeddedVideo}, nil
			}
			motion.VideoOffset = file.Motion.VideoOffset
			motion.VideoLength = file.Motion.VideoLength
			motion.VideoFormat = "video/mp4"
			if file.Motion.HasTimestamp {
				motion.PresentationTimestampUS = file.Motion.TimestampUS
			}
		case livephoto.FamilyPair:
			motion.GroupID = groupID
			if role == entity.MotionRoleVideo {
				motion.VideoFormat = "video/quicktime"
			}
		}
		kind, payload := payloadWithMotion(files[i].Meta, role, &motion)
		meta, err := entity.NewFileMeta(files[i].ID, kind, payload, now)
		if err != nil {
			return LivePhotoResult{}, apierror.Internal(err)
		}
		metas = append(metas, *meta)
		out.Files = append(out.Files, LivePhotoFile{File: files[i], Role: role, Motion: motion})
	}
	if err := s.repo.SetMetadataMany(ctx, metas, now); err != nil {
		return LivePhotoResult{}, s.mapError(err)
	}
	s.invalidateDisplay()
	return out, nil
}

func analyzeFamily(name string) (livephoto.Family, error) {
	switch name {
	case "android":
		return livephoto.FamilySingle, nil
	case "apple":
		return livephoto.FamilyPair, nil
	default:
		return "", apierror.InvalidField("family", `must be "apple" or "android"`)
	}
}

func analyzeCount(family livephoto.Family, ids []entity.FileID) error {
	want := 1
	if family == livephoto.FamilyPair {
		want = 2
	}
	if len(ids) != want {
		return apierror.InvalidField("files", "one id for android, two for apple")
	}
	seen := make(map[entity.FileID]struct{}, len(ids))
	for _, id := range ids {
		if _, duplicate := seen[id]; duplicate {
			return apierror.InvalidField("files", "files must be distinct")
		}
		seen[id] = struct{}{}
	}
	return nil
}

func rejectReason(family livephoto.Family, err error) string {
	switch {
	case errors.Is(err, livephoto.ErrIdentifierMismatch):
		return reasonIdentifierMismatch
	case errors.Is(err, livephoto.ErrIdentifierMissing):
		return reasonIdentifierMissing
	case errors.Is(err, livephoto.ErrWrongKind):
		return reasonWrongKind
	case errors.Is(err, livephoto.ErrNoVideo):
		return reasonNoEmbeddedVideo
	case family == livephoto.FamilyPair:
		return reasonWrongKind
	default:
		return reasonNoEmbeddedVideo
	}
}

// livePhotoGroup turns the proved identifier into a stored group id: an
// identifier already inside the clamp alphabet is kept, anything else is
// hashed to the same fixed length.
func livePhotoGroup(id string) string {
	if fitsGroupID(id) {
		return id
	}
	sum := sha256.Sum256([]byte(id))
	return hex.EncodeToString(sum[:8])
}

func fitsGroupID(id string) bool {
	if id == "" || len(id) > 128 {
		return false
	}
	for i := range len(id) {
		c := id[i]
		if c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' || c >= '0' && c <= '9' || c == '-' || c == '_' {
			continue
		}
		return false
	}
	return true
}

func fitsFile(size, offset, length int64) bool {
	return offset >= 0 && length > 0 && offset <= size && length <= size-offset
}

// payloadWithMotion keeps the measured payload and replaces only its motion
// block. A file without a usable payload gets the smallest one that can carry
// motion, which clamping accepts.
func payloadWithMotion(meta *entity.FileMeta, role entity.MotionRole, motion *entity.MotionMeta) (entity.MetaKind, any) {
	kind := entity.MetaKindImage
	if role == entity.MotionRoleVideo {
		kind = entity.MetaKindVideo
	}
	if meta != nil {
		if decoded, err := meta.DecodePayload(); err == nil {
			switch p := decoded.(type) {
			case *entity.ImageMeta:
				if kind == entity.MetaKindImage {
					p.Motion = motion
					return kind, p
				}
			case *entity.VideoMeta:
				if kind == entity.MetaKindVideo {
					p.Motion = motion
					return kind, p
				}
			}
		}
	}
	if kind == entity.MetaKindVideo {
		return kind, &entity.VideoMeta{Motion: motion}
	}
	return kind, &entity.ImageMeta{Motion: motion}
}

// objectReader is an io.ReaderAt over one stored object. The first transport
// error is remembered so the endpoint can answer 500 instead of turning a
// storage failure into a negative verdict.
type objectReader struct {
	size int64
	open func(int64, int64) (io.ReadCloser, error)

	base int64
	buf  []byte
	err  error
}

func (s *FileService) readerFor(ctx context.Context, file entity.File) *objectReader {
	return &objectReader{
		size: file.Size,
		open: func(off, n int64) (io.ReadCloser, error) {
			obj, err := s.Open(ctx, file, &storage.Range{Offset: off, Length: n})
			if err != nil {
				return nil, err
			}
			if obj.Body == nil {
				return nil, errors.New("service: file has no bytes")
			}
			return obj.Body, nil
		},
	}
}

func (r *objectReader) ReadAt(p []byte, off int64) (int, error) {
	if off < 0 {
		return 0, errors.New("service: negative read offset")
	}
	if len(p) == 0 {
		return 0, nil
	}
	if off >= r.size {
		return 0, io.EOF
	}
	n := min(int64(len(p)), r.size-off)
	short := n < int64(len(p))
	if n > analyzeReadBytes {
		if err := r.read(off, p[:n]); err != nil {
			return 0, err
		}
		return int(n), eof(short)
	}
	if r.buf != nil && off >= r.base && off+n <= r.base+int64(len(r.buf)) {
		copy(p[:n], r.buf[off-r.base:off-r.base+n])
		return int(n), eof(short)
	}
	// The cached block must cover the whole request: a 64 KiB read near the
	// tail of an aligned 256 KiB block straddles the boundary, and slicing the
	// block past its end panics.
	base := off - off%analyzeReadBytes
	size := min(max(analyzeReadBytes, off-base+n), r.size-base)
	buf := make([]byte, size)
	if err := r.read(base, buf); err != nil {
		return 0, err
	}
	r.base, r.buf = base, buf
	copy(p[:n], buf[off-base:off-base+n])
	return int(n), eof(short)
}

func (r *objectReader) read(off int64, dst []byte) error {
	body, err := r.open(off, int64(len(dst)))
	if err != nil {
		r.err = err
		return err
	}
	defer func() { _ = body.Close() }()
	if _, err := io.ReadFull(body, dst); err != nil {
		r.err = err
		return err
	}
	return nil
}

func eof(short bool) error {
	if short {
		return io.EOF
	}
	return nil
}
