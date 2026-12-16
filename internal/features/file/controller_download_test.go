package file

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
	"uuid"

	"github.com/lin-snow/ech0/internal/auth/authz"
	"github.com/lin-snow/ech0/internal/entity"
	"github.com/lin-snow/ech0/internal/storage"
)

type contentStub struct {
	Transport
	file  entity.File
	obj   *storage.Object
	last  *storage.Range
	opens int
}

func (s *contentStub) Get(context.Context, authz.Actor, entity.FileID) (entity.File, error) {
	return s.file, nil
}

func (s *contentStub) Open(_ context.Context, _ entity.File, rng *storage.Range) (*storage.Object, error) {
	s.opens++
	s.last = rng
	obj := *s.obj
	obj.Range = rng
	return &obj, nil
}

func newContentHandler(svc Transport) *FileRoutes {
	return NewFileRoutes(svc, uploadStub{}, Limits{
		MaxMultipartBytes:    64 << 20,
		MultipartMemoryBytes: 4 << 20,
		MaxChunkBytes:        8 << 20,
	}, nil)
}

func managedFile(checksum string) entity.File {
	file := entity.NewFile(entity.FileID(uuid.NewV7()), time.Now())
	file.Kind = entity.FileKindManaged
	file.Name = "a.txt"
	file.MIMEType = "text/plain"
	file.Size = 5
	file.Checksum = checksum
	return file
}

func contentRequest(t *testing.T, file entity.File) *http.Request {
	t.Helper()
	id := file.ID.Format()
	req := httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/files/"+id+"/content", nil)
	req.SetPathValue("id", id)
	return req
}

func TestContentServesChecksumEtag(t *testing.T) {
	file := managedFile("sha256:abc")
	stub := &contentStub{
		file: file,
		obj: &storage.Object{
			ObjectInfo:  storage.ObjectInfo{Size: 5},
			ContentType: "text/plain",
			Body:        io.NopCloser(strings.NewReader("hello")),
		},
	}
	h := newContentHandler(stub)

	rec := httptest.NewRecorder()
	h.content(rec, contentRequest(t, file))
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200", rec.Code)
	}
	if got := rec.Header().Get("ETag"); got != `"sha256:abc"` {
		t.Fatalf("etag = %q, want the quoted checksum", got)
	}
	if got := rec.Header().Get("Cache-Control"); got != "private, max-age=0, must-revalidate" {
		t.Fatalf("cache-control = %q", got)
	}
	if got := rec.Body.String(); got != "hello" {
		t.Fatalf("body = %q", got)
	}
	if stub.opens != 1 {
		t.Fatalf("opens = %d, want 1", stub.opens)
	}

	stub.opens = 0
	req := contentRequest(t, file)
	req.Header.Set("If-None-Match", `"sha256:abc"`)
	rec = httptest.NewRecorder()
	h.content(rec, req)
	if rec.Code != http.StatusNotModified {
		t.Fatalf("status = %d, want 304", rec.Code)
	}
	if stub.opens != 0 {
		t.Fatalf("opens = %d, want no mount read on 304", stub.opens)
	}
}

func TestContentServesRequestedRange(t *testing.T) {
	file := managedFile("sha256:abc")
	stub := &contentStub{
		file: file,
		obj: &storage.Object{
			ObjectInfo: storage.ObjectInfo{Size: 5},
			Body:       io.NopCloser(strings.NewReader("ll")),
		},
	}
	h := newContentHandler(stub)

	req := contentRequest(t, file)
	req.Header.Set("Range", "bytes=2-3")
	rec := httptest.NewRecorder()
	h.content(rec, req)

	if rec.Code != http.StatusPartialContent {
		t.Fatalf("status = %d, want 206", rec.Code)
	}
	if got := rec.Header().Get("Content-Range"); got != "bytes 2-3/5" {
		t.Fatalf("content-range = %q", got)
	}
	if got := rec.Body.String(); got != "ll" {
		t.Fatalf("body = %q", got)
	}
}

func TestContentRedirectsLinkedFile(t *testing.T) {
	file := entity.NewFile(entity.FileID(uuid.NewV7()), time.Now())
	file.Kind = entity.FileKindLinked
	file.Name = "link"
	file.URL = "https://example.com/pic.png"
	stub := &contentStub{file: file, obj: &storage.Object{URL: file.URL}}
	h := newContentHandler(stub)

	rec := httptest.NewRecorder()
	h.content(rec, contentRequest(t, file))
	if rec.Code != http.StatusFound {
		t.Fatalf("status = %d, want 302", rec.Code)
	}
	if got := rec.Header().Get("Location"); got != file.URL {
		t.Fatalf("location = %q", got)
	}
	if got := rec.Header().Get("ETag"); got != "" {
		t.Fatalf("etag = %q, want none for a linked file", got)
	}
}

func motionFile(t *testing.T) entity.File {
	t.Helper()
	file := entity.NewFile(entity.FileID(uuid.NewV7()), time.Now())
	file.Kind = entity.FileKindManaged
	file.Name = "live.jpg"
	file.MIMEType = "image/jpeg"
	file.Size = 1000
	file.Checksum = "sha256:abc"
	meta, err := entity.NewFileMeta(file.ID, entity.MetaKindImage, &entity.ImageMeta{
		Width: 4, Height: 3, Format: "jpeg",
		Motion: &entity.MotionMeta{
			Family: entity.MotionFamilySingle, Role: entity.MotionRoleMotion,
			VideoOffset: 600, VideoLength: 300, VideoFormat: "video/mp4",
		},
	}, time.Now())
	if err != nil {
		t.Fatalf("NewFileMeta: %v", err)
	}
	file.Meta = meta
	return file
}

func motionRequest(t *testing.T, file entity.File, method string) *http.Request {
	t.Helper()
	req := contentRequest(t, file)
	req.Method = method
	req.URL.RawQuery = "motion=true"
	return req
}

func TestContentMotionShiftsRange(t *testing.T) {
	file := motionFile(t)
	stub := &contentStub{
		file: file,
		obj: &storage.Object{
			ObjectInfo: storage.ObjectInfo{Size: 300},
			Body:       io.NopCloser(strings.NewReader("0123456789")),
		},
	}
	h := newContentHandler(stub)

	req := motionRequest(t, file, http.MethodGet)
	req.Header.Set("Range", "bytes=10-19")
	rec := httptest.NewRecorder()
	h.content(rec, req)

	if rec.Code != http.StatusPartialContent {
		t.Fatalf("status = %d, body %s", rec.Code, rec.Body)
	}
	if got := rec.Header().Get("Content-Range"); got != "bytes 10-19/300" {
		t.Fatalf("content-range = %q", got)
	}
	if got := rec.Header().Get("ETag"); got != `"sha256:abc"-motion` {
		t.Fatalf("etag = %q", got)
	}
	if got := rec.Header().Get("Content-Type"); got != "video/mp4" {
		t.Fatalf("content-type = %q", got)
	}
	if rec.Body.String() != "0123456789" {
		t.Fatalf("body = %q", rec.Body)
	}
	if stub.last == nil || stub.last.Offset != 610 || stub.last.Length != 10 {
		t.Fatalf("storage range = %+v, want 610+10", stub.last)
	}
}

func TestContentMotionFullWindow(t *testing.T) {
	file := motionFile(t)
	stub := &contentStub{
		file: file,
		obj: &storage.Object{
			ObjectInfo: storage.ObjectInfo{Size: 300},
			Body:       io.NopCloser(strings.NewReader("")),
		},
	}
	h := newContentHandler(stub)

	rec := httptest.NewRecorder()
	h.content(rec, motionRequest(t, file, http.MethodGet))
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d", rec.Code)
	}
	if got := rec.Header().Get("Content-Length"); got != "300" {
		t.Fatalf("content-length = %q", got)
	}
	if got := rec.Header().Get("Content-Range"); got != "" {
		t.Fatalf("content-range = %q, want none", got)
	}
	if stub.last == nil || stub.last.Offset != 600 || stub.last.Length != 300 {
		t.Fatalf("storage range = %+v", stub.last)
	}

	stub.opens = 0
	rec = httptest.NewRecorder()
	h.content(rec, motionRequest(t, file, http.MethodHead))
	if rec.Code != http.StatusOK || rec.Body.Len() != 0 {
		t.Fatalf("HEAD = %d, body %q", rec.Code, rec.Body.String())
	}
	if stub.opens != 1 {
		t.Fatalf("opens = %d, want one window read", stub.opens)
	}

	req := motionRequest(t, file, http.MethodGet)
	req.Header.Set("Range", "bytes=0-9")
	req.Header.Set("If-Range", `"sha256:abc"`)
	rec = httptest.NewRecorder()
	h.content(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("base ETag must not match the motion window: %d", rec.Code)
	}
}

func TestContentMotionRejectsPlainFile(t *testing.T) {
	file := managedFile("sha256:abc")
	stub := &contentStub{file: file, obj: &storage.Object{Body: io.NopCloser(strings.NewReader(""))}}
	h := newContentHandler(stub)

	rec := httptest.NewRecorder()
	h.content(rec, motionRequest(t, file, http.MethodGet))
	if rec.Code != http.StatusNotFound {
		t.Fatalf("status = %d, want 404", rec.Code)
	}
	if stub.opens != 0 {
		t.Fatalf("opens = %d, want none", stub.opens)
	}
}
