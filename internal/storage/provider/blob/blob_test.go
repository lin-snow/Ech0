package blob

import (
	"context"
	"database/sql"
	"errors"
	"io"
	"path/filepath"
	"strings"
	"testing"

	_ "modernc.org/sqlite"

	"github.com/lin-snow/ech0/internal/storage"
)

func openDB(t *testing.T, path string) *sql.DB {
	t.Helper()
	db, err := sql.Open("sqlite", path)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = db.Close() })
	return db
}

func newTestFS(t *testing.T, limit int64) (*FS, *sql.DB) {
	t.Helper()
	db := openDB(t, filepath.Join(t.TempDir(), "blobs.db"))
	fs, err := New(context.Background(), Config{ID: "b1", DB: db, Dialect: DialectSQLite, MaxObjectSize: limit})
	if err != nil {
		t.Fatal(err)
	}
	return fs, db
}

func readAll(t *testing.T, obj *storage.Object) string {
	t.Helper()
	defer obj.Body.Close()
	data, err := io.ReadAll(obj.Body)
	if err != nil {
		t.Fatal(err)
	}
	return string(data)
}

func TestPutGetStatDelete(t *testing.T) {
	ctx := context.Background()
	fs, _ := newTestFS(t, 0)

	info, err := fs.Put(ctx, storage.Put{Size: 11, ContentType: "text/plain", Body: strings.NewReader("hello world")})
	if err != nil {
		t.Fatal(err)
	}
	if info.Size != 11 || info.Key == "" {
		t.Fatalf("info = %+v", info)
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

	if _, err := fs.Get(ctx, string(info.Key), &storage.Range{Offset: 11}); !errors.Is(err, storage.ErrRangeNotSatisfiable) {
		t.Fatalf("offset at EOF = %v", err)
	}
	if _, err := fs.Get(ctx, string(info.Key), &storage.Range{Offset: -1}); !errors.Is(err, storage.ErrInvalidRange) {
		t.Fatalf("negative offset = %v", err)
	}

	if stat, err := fs.Stat(ctx, string(info.Key)); err != nil || stat.Size != 11 {
		t.Fatalf("stat = %+v, %v", stat, err)
	}
	if _, err := fs.Stat(ctx, "missing"); !errors.Is(err, storage.ErrNotFound) {
		t.Fatalf("stat missing = %v", err)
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
}

// The pool belongs to the caller: Close must leave it usable.
func TestCloseLeavesPoolOpen(t *testing.T) {
	ctx := context.Background()
	fs, db := newTestFS(t, 0)
	if err := fs.Close(); err != nil {
		t.Fatal(err)
	}
	if err := db.PingContext(ctx); err != nil {
		t.Fatalf("close closed the caller's pool: %v", err)
	}
}

// The table is created by the provider, so reopening the file must both find
// the data and leave the DDL idempotent.
func TestReopenAndAutoSchema(t *testing.T) {
	ctx := context.Background()
	path := filepath.Join(t.TempDir(), "blobs.db")

	first, err := New(ctx, Config{ID: "b1", DB: openDB(t, path), Dialect: DialectSQLite})
	if err != nil {
		t.Fatal(err)
	}
	info, err := first.Put(ctx, storage.Put{Size: 5, Body: strings.NewReader("hello")})
	if err != nil {
		t.Fatal(err)
	}
	if err := first.Close(); err != nil {
		t.Fatal(err)
	}

	second, _ := newTestFSPath(t, path)
	obj, err := second.Get(ctx, string(info.Key), nil)
	if err != nil {
		t.Fatal(err)
	}
	if got := readAll(t, obj); got != "hello" {
		t.Fatalf("reopened body = %q", got)
	}
}

func newTestFSPath(t *testing.T, path string) (*FS, *sql.DB) {
	t.Helper()
	db := openDB(t, path)
	fs, err := New(context.Background(), Config{ID: "b1", DB: db, Dialect: DialectSQLite})
	if err != nil {
		t.Fatal(err)
	}
	return fs, db
}

func TestLimitsAndSize(t *testing.T) {
	ctx := context.Background()
	fs, _ := newTestFS(t, 4)

	if _, err := fs.Put(ctx, storage.Put{Size: 5, Body: strings.NewReader("hello")}); err == nil || !strings.Contains(err.Error(), "exceeds") {
		t.Fatalf("over-limit put = %v", err)
	}
	if _, err := fs.Put(ctx, storage.Put{Size: -1, Body: strings.NewReader("hello")}); err == nil || !strings.Contains(err.Error(), "exceeds") {
		t.Fatalf("over-limit unknown-size put = %v", err)
	}
	if _, err := fs.Put(ctx, storage.Put{Size: 4, Body: strings.NewReader("hi")}); err == nil || !strings.Contains(err.Error(), "declared") {
		t.Fatalf("size mismatch = %v", err)
	}
	if _, err := fs.Put(ctx, storage.Put{Size: -1, Body: strings.NewReader("ok")}); err != nil {
		t.Fatalf("unknown-size put = %v", err)
	}
}
