package mem

import (
	"context"
	"errors"
	"io"
	"strings"
	"testing"

	"github.com/lin-snow/ech0/internal/storage"
)

func TestPutGetStatDelete(t *testing.T) {
	ctx := context.Background()
	fs := New("m1")

	info, err := fs.Put(ctx, storage.Put{Size: 5, Body: strings.NewReader("hello")})
	if err != nil {
		t.Fatal(err)
	}
	if info.Key == "" || info.Size != 5 {
		t.Fatalf("info = %+v", info)
	}

	obj, err := fs.Get(ctx, string(info.Key), nil)
	if err != nil {
		t.Fatal(err)
	}
	data, err := io.ReadAll(obj.Body)
	_ = obj.Body.Close()
	if err != nil || string(data) != "hello" {
		t.Fatalf("body = %q, %v", data, err)
	}

	obj, err = fs.Get(ctx, string(info.Key), &storage.Range{Offset: 1, Length: 2})
	if err != nil {
		t.Fatal(err)
	}
	data, _ = io.ReadAll(obj.Body)
	_ = obj.Body.Close()
	if string(data) != "el" {
		t.Fatalf("ranged body = %q", data)
	}
	if obj.Range == nil || obj.Range.Length != 2 {
		t.Fatalf("range = %+v", obj.Range)
	}

	if _, err := fs.Get(ctx, string(info.Key), &storage.Range{Offset: 5}); !errors.Is(err, storage.ErrRangeNotSatisfiable) {
		t.Fatalf("range at EOF = %v", err)
	}
	if _, err := fs.Get(ctx, string(info.Key), &storage.Range{Offset: -1}); !errors.Is(err, storage.ErrInvalidRange) {
		t.Fatalf("negative offset = %v", err)
	}

	if stat, err := fs.Stat(ctx, string(info.Key)); err != nil || stat.Size != 5 {
		t.Fatalf("stat = %+v, %v", stat, err)
	}

	if err := fs.Delete(ctx, string(info.Key)); err != nil {
		t.Fatal(err)
	}
	if err := fs.Delete(ctx, string(info.Key)); err != nil {
		t.Fatalf("second delete = %v", err)
	}
	if _, err := fs.Stat(ctx, string(info.Key)); !errors.Is(err, storage.ErrNotFound) {
		t.Fatalf("stat after delete = %v", err)
	}
}

func TestPutSizeMismatch(t *testing.T) {
	fs := New("m1")
	if _, err := fs.Put(context.Background(), storage.Put{Size: 1, Body: strings.NewReader("hello")}); err == nil {
		t.Fatal("want a size mismatch")
	}
}
