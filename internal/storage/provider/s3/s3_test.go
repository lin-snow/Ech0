package s3

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/lin-snow/ech0/internal/storage"
)

// fake is a bucket-shaped HTTP server: enough of the S3 protocol for the
// provider and nothing else.
type fake struct {
	mu      sync.Mutex
	objects map[string][]byte
	ranges  []string
}

func (f *fake) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	key := strings.TrimPrefix(r.URL.Path, "/bucket/")
	f.mu.Lock()
	defer f.mu.Unlock()

	switch r.Method {
	case http.MethodPut:
		if src := r.Header.Get("X-Amz-Copy-Source"); src != "" {
			src = strings.TrimPrefix(strings.TrimPrefix(src, "/"), "bucket/")
			data, ok := f.objects[src]
			if !ok {
				writeError(w, http.StatusNotFound, "NoSuchKey")
				return
			}
			f.objects[key] = data
			_, _ = fmt.Fprintf(w, `<CopyObjectResult><ETag>"%d"</ETag></CopyObjectResult>`, len(data))
			return
		}
		data, err := io.ReadAll(r.Body)
		if err != nil {
			writeError(w, http.StatusBadRequest, "IncompleteBody")
			return
		}
		f.objects[key] = data
		w.Header().Set("ETag", fmt.Sprintf(`"%d"`, len(data)))
	case http.MethodGet:
		data, ok := f.objects[key]
		if !ok {
			writeError(w, http.StatusNotFound, "NoSuchKey")
			return
		}
		if rg := r.Header.Get("Range"); rg != "" {
			f.ranges = append(f.ranges, rg)
			start, end, ok := parseRange(rg, int64(len(data)))
			if !ok {
				writeError(w, http.StatusRequestedRangeNotSatisfiable, "InvalidRange")
				return
			}
			w.Header().Set("Content-Range", fmt.Sprintf("bytes %d-%d/%d", start, end, len(data)))
			w.Header().Set("Content-Length", strconv.FormatInt(end-start+1, 10))
			w.WriteHeader(http.StatusPartialContent)
			_, _ = w.Write(data[start : end+1])
			return
		}
		w.Header().Set("Content-Type", "text/plain")
		w.Header().Set("Content-Length", strconv.Itoa(len(data)))
		_, _ = w.Write(data)
	case http.MethodHead:
		data, ok := f.objects[key]
		if !ok {
			w.WriteHeader(http.StatusNotFound)
			return
		}
		w.Header().Set("Content-Length", strconv.Itoa(len(data)))
		w.Header().Set("ETag", fmt.Sprintf(`"%d"`, len(data)))
		w.Header().Set("Last-Modified", time.Now().UTC().Format(http.TimeFormat))
		w.WriteHeader(http.StatusOK)
	case http.MethodDelete:
		delete(f.objects, key)
		w.WriteHeader(http.StatusNoContent)
	default:
		writeError(w, http.StatusMethodNotAllowed, "MethodNotAllowed")
	}
}

func writeError(w http.ResponseWriter, status int, code string) {
	w.Header().Set("Content-Type", "application/xml")
	w.WriteHeader(status)
	_, _ = fmt.Fprintf(w, "<Error><Code>%s</Code><Message>%s</Message></Error>", code, code)
}

// parseRange understands the two forms the provider emits: bytes=a-b and
// bytes=a-.
func parseRange(header string, size int64) (start, end int64, ok bool) {
	spec, found := strings.CutPrefix(header, "bytes=")
	if !found {
		return 0, 0, false
	}
	left, right, found := strings.Cut(spec, "-")
	if !found {
		return 0, 0, false
	}
	start, err := strconv.ParseInt(left, 10, 64)
	if err != nil || start < 0 || start >= size {
		return 0, 0, false
	}
	end = size - 1
	if right != "" {
		end, err = strconv.ParseInt(right, 10, 64)
		if err != nil || end < start {
			return 0, 0, false
		}
		if end >= size {
			end = size - 1
		}
	}
	return start, end, true
}

func newTestFS(t *testing.T, maxSize int64) *FS {
	t.Helper()
	fk := &fake{objects: map[string][]byte{}}
	srv := httptest.NewServer(fk)
	t.Cleanup(srv.Close)

	fs, err := New(context.Background(), Config{
		ID:            "s3",
		Bucket:        "bucket",
		Region:        "us-east-1",
		Endpoint:      srv.URL,
		AccessKey:     "test",
		SecretKey:     "test",
		MaxObjectSize: maxSize,
	})
	if err != nil {
		t.Fatal(err)
	}
	return fs
}

func readAll(t *testing.T, obj *storage.Object) string {
	t.Helper()
	defer func() { _ = obj.Body.Close() }()
	data, err := io.ReadAll(obj.Body)
	if err != nil {
		t.Fatal(err)
	}
	return string(data)
}

func TestManagerChecksumWithSeekableBody(t *testing.T) {
	ctx := context.Background()
	s, err := storage.New(newTestFS(t, 0))
	if err != nil {
		t.Fatal(err)
	}
	// strings.Reader is seekable: the SDK may hash and rewind before sending,
	// and the manager must still report one pass.
	info, err := s.Put(ctx, storage.Put{
		StorageID: "s3", Size: 11, ContentType: "text/plain", Body: strings.NewReader("hello world"),
	})
	if err != nil {
		t.Fatal(err)
	}
	const want = "sha256:b94d27b9934d3e08a52e52d7da7dabfac484efe37a5380ee9088f7ace2efcde9" // sha256("hello world")
	if info.Checksum != want {
		t.Fatalf("checksum = %q, want %q", info.Checksum, want)
	}
}

func TestPutNonSeekableBody(t *testing.T) {
	ctx := context.Background()
	fs := newTestFS(t, 0)

	// The file service sniffs multipart parts through a bufio.Reader, which
	// cannot seek; the SDK needs to rewind the body to hash it.
	body := bufio.NewReaderSize(strings.NewReader("hello world"), 512)
	info, err := fs.Put(ctx, storage.Put{
		Size: 11, ContentType: "text/plain", Body: body,
	})
	if err != nil {
		t.Fatal(err)
	}
	obj, err := fs.Get(ctx, string(info.Key), nil)
	if err != nil {
		t.Fatal(err)
	}
	if got := readAll(t, obj); got != "hello world" {
		t.Fatalf("body = %q", got)
	}
}

func TestPutGetStatDelete(t *testing.T) {
	ctx := context.Background()
	fs := newTestFS(t, 0)

	info, err := fs.Put(ctx, storage.Put{
		Size: 11, ContentType: "text/plain", Body: strings.NewReader("hello world"),
	})
	if err != nil {
		t.Fatal(err)
	}
	if info.Size != 11 {
		t.Fatalf("info = %+v, want size 11", info)
	}

	obj, err := fs.Get(ctx, string(info.Key), nil)
	if err != nil {
		t.Fatal(err)
	}
	if got := readAll(t, obj); got != "hello world" {
		t.Fatalf("body = %q", got)
	}
	if obj.ContentType != "text/plain" || obj.Size != 11 {
		t.Fatalf("object = %+v", obj)
	}

	obj, err = fs.Get(ctx, string(info.Key), &storage.Range{Offset: 6, Length: 5})
	if err != nil {
		t.Fatal(err)
	}
	if got := readAll(t, obj); got != "world" {
		t.Fatalf("ranged body = %q", got)
	}
	if obj.Range == nil || *obj.Range != (storage.Range{Offset: 6, Length: 5}) {
		t.Fatalf("range = %+v", obj.Range)
	}
	if obj.Size != 11 {
		t.Fatalf("total size = %d, want the object size from Content-Range", obj.Size)
	}

	if _, err := fs.Get(ctx, string(info.Key), &storage.Range{Offset: 11}); !errors.Is(err, storage.ErrRangeNotSatisfiable) {
		t.Fatalf("offset at EOF = %v", err)
	}
	if _, err := fs.Get(ctx, string(info.Key), &storage.Range{Offset: -1}); !errors.Is(err, storage.ErrInvalidRange) {
		t.Fatalf("negative offset = %v", err)
	}

	stat, err := fs.Stat(ctx, string(info.Key))
	if err != nil || stat.Size != 11 {
		t.Fatalf("stat = %+v, %v", stat, err)
	}

	if err := fs.Delete(ctx, string(info.Key)); err != nil {
		t.Fatal(err)
	}
	if err := fs.Delete(ctx, string(info.Key)); err != nil {
		t.Fatalf("second delete = %v, want nil", err)
	}
	if _, err := fs.Stat(ctx, string(info.Key)); !errors.Is(err, storage.ErrNotFound) {
		t.Fatalf("stat after delete = %v", err)
	}
	if _, err := fs.Get(ctx, "missing", nil); !errors.Is(err, storage.ErrNotFound) {
		t.Fatalf("get missing = %v", err)
	}
}

func TestPutUnknownSizeAndLimit(t *testing.T) {
	ctx := context.Background()
	fs := newTestFS(t, 8)

	info, err := fs.Put(ctx, storage.Put{Size: -1, Body: strings.NewReader("hello")})
	if err != nil {
		t.Fatal(err)
	}
	if info.Size != 5 {
		t.Fatalf("size = %d, want the spooled length", info.Size)
	}

	if _, err := fs.Put(ctx, storage.Put{Size: 9, Body: strings.NewReader("123456789")}); err == nil {
		t.Fatal("want a size-limit error")
	}
	if _, err := fs.Put(ctx, storage.Put{Size: -1, Body: strings.NewReader("123456789")}); err == nil {
		t.Fatal("want a size-limit error while spooling")
	}
}

func TestManagerIntegration(t *testing.T) {
	ctx := context.Background()
	fs := newTestFS(t, 0)
	s, err := storage.New(fs) // the advertised capability set must match the interfaces
	if err != nil {
		t.Fatal(err)
	}

	mounts := s.Mounts()
	if len(mounts) != 1 || mounts[0].Kind != storage.KindS3 || mounts[0].Caps != caps {
		t.Fatalf("mount = %+v", mounts)
	}

	info, err := s.Put(ctx, storage.Put{StorageID: "s3", Size: 2, Body: strings.NewReader("hi")})
	if err != nil {
		t.Fatal(err)
	}
	if info.Key == "" {
		t.Fatalf("key = %q, want assigned key", info.Key)
	}
	obj, err := s.Get(ctx, "s3", info.Key, nil)
	if err != nil {
		t.Fatal(err)
	}
	if got := readAll(t, obj); got != "hi" {
		t.Fatalf("body = %q", got)
	}
}
