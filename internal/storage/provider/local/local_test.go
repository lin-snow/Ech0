package local

import (
	"context"
	"errors"
	"io"
	"regexp"
	"strings"
	"testing"

	"github.com/lin-snow/ech0/internal/storage"
)

var keyShape = regexp.MustCompile(`^[0-9a-f]{2}/[0-9a-f]{2}/[0-9a-f]{16}\.[a-z0-9]+$`)

func newTestFS(t *testing.T) *FS {
	t.Helper()
	fs, err := New(Config{ID: "l1", Root: t.TempDir()})
	if err != nil {
		t.Fatal(err)
	}
	return fs
}

func readBody(t *testing.T, obj *storage.Object) string {
	t.Helper()
	if obj.Body == nil {
		t.Fatal("nil body")
	}
	defer func() { _ = obj.Body.Close() }()
	data, err := io.ReadAll(obj.Body)
	if err != nil {
		t.Fatal(err)
	}
	return string(data)
}

func TestPutGetRange(t *testing.T) {
	ctx := context.Background()
	fs := newTestFS(t)

	info, err := fs.Put(ctx, storage.Put{Size: 11, ContentType: "text/plain", Body: strings.NewReader("hello world")})
	if err != nil {
		t.Fatal(err)
	}
	if !keyShape.MatchString(string(info.Key)) {
		t.Fatalf("segment = %q, want ab/cd/<hex>.<ext>", info.Key)
	}
	if info.Size != 11 {
		t.Fatalf("size = %d", info.Size)
	}

	obj, err := fs.Get(ctx, string(info.Key), nil)
	if err != nil {
		t.Fatal(err)
	}
	if got := readBody(t, obj); got != "hello world" {
		t.Fatalf("body = %q", got)
	}
	if !strings.HasPrefix(obj.ContentType, "text/plain") {
		t.Fatalf("content type = %q", obj.ContentType)
	}

	obj, err = fs.Get(ctx, string(info.Key), &storage.Range{Offset: 6, Length: 5})
	if err != nil {
		t.Fatal(err)
	}
	if got := readBody(t, obj); got != "world" {
		t.Fatalf("ranged body = %q", got)
	}
	if obj.Range == nil || *obj.Range != (storage.Range{Offset: 6, Length: 5}) {
		t.Fatalf("range = %+v", obj.Range)
	}
	if obj.Size != 11 {
		t.Fatalf("total size = %d, want the object size, not the segment", obj.Size)
	}

	// Length 0 means "through EOF".
	obj, err = fs.Get(ctx, string(info.Key), &storage.Range{Offset: 0})
	if err != nil {
		t.Fatal(err)
	}
	if got := readBody(t, obj); got != "hello world" {
		t.Fatalf("open range body = %q", got)
	}
	if obj.Range == nil || obj.Range.Length != 11 {
		t.Fatalf("open range = %+v", obj.Range)
	}

	if _, err := fs.Get(ctx, string(info.Key), &storage.Range{Offset: 11}); !errors.Is(err, storage.ErrRangeNotSatisfiable) {
		t.Fatalf("offset at EOF error = %v", err)
	}
	if _, err := fs.Get(ctx, string(info.Key), &storage.Range{Offset: -1}); !errors.Is(err, storage.ErrInvalidRange) {
		t.Fatalf("negative offset error = %v", err)
	}

	stat, err := fs.Stat(ctx, string(info.Key))
	if err != nil || stat.Size != 11 {
		t.Fatalf("stat = %+v, %v", stat, err)
	}
}

func TestPutSizeMismatch(t *testing.T) {
	fs := newTestFS(t)
	_, err := fs.Put(context.Background(), storage.Put{Size: 3, Body: strings.NewReader("hello")})
	if err == nil || !strings.Contains(err.Error(), "declared 3") {
		t.Fatalf("error = %v, want a size mismatch", err)
	}
}

func TestDeleteIsIdempotent(t *testing.T) {
	ctx := context.Background()
	fs := newTestFS(t)
	info, err := fs.Put(ctx, storage.Put{Size: 1, Body: strings.NewReader("x")})
	if err != nil {
		t.Fatal(err)
	}
	if err := fs.Delete(ctx, string(info.Key)); err != nil {
		t.Fatal(err)
	}
	if err := fs.Delete(ctx, string(info.Key)); err != nil {
		t.Fatalf("second delete = %v, want nil", err)
	}
	if _, err := fs.Get(ctx, string(info.Key), nil); !errors.Is(err, storage.ErrNotFound) {
		t.Fatalf("get after delete = %v", err)
	}
	if _, err := fs.Stat(ctx, string(info.Key)); !errors.Is(err, storage.ErrNotFound) {
		t.Fatalf("stat after delete = %v", err)
	}
}

func TestPathEscape(t *testing.T) {
	fs := newTestFS(t)
	ctx := context.Background()
	for _, key := range []string{"../../etc/passwd", "ab/../../../x", "/abs"} {
		if _, err := fs.Stat(ctx, key); !errors.Is(err, storage.ErrInvalidKey) {
			t.Errorf("Stat(%q) error = %v, want ErrInvalidKey", key, err)
		}
	}
}
