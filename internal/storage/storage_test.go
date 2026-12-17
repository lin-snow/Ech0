package storage_test

import (
	"bytes"
	"context"
	"errors"
	"io"
	"strings"
	"testing"

	"github.com/lin-snow/ech0/internal/storage"
	"github.com/lin-snow/ech0/internal/storage/provider/local"
	"github.com/lin-snow/ech0/internal/storage/provider/mem"
)

type readFS struct{}

func (readFS) Describe() storage.Descriptor {
	return storage.Descriptor{ID: "r", Kind: "test", Caps: storage.CapRead}
}
func (readFS) Ready() bool  { return true }
func (readFS) Close() error { return nil }
func (readFS) Get(context.Context, string, *storage.Range) (*storage.Object, error) {
	return &storage.Object{}, nil
}

// silentFS implements Reader but advertises nothing.
type silentFS struct{ id string }

func (f silentFS) Describe() storage.Descriptor {
	return storage.Descriptor{ID: f.id, Kind: "test"}
}
func (silentFS) Ready() bool  { return true }
func (silentFS) Close() error { return nil }
func (silentFS) Get(context.Context, string, *storage.Range) (*storage.Object, error) {
	return &storage.Object{}, nil
}

// bareFS implements no capability; it exists to break the honesty check.
type bareFS struct {
	id    string
	caps  storage.Capability
	ready bool
}

func (f bareFS) Describe() storage.Descriptor {
	return storage.Descriptor{ID: f.id, Kind: "test", Caps: f.caps}
}
func (f bareFS) Ready() bool { return f.ready }
func (bareFS) Close() error  { return nil }

type fullFS struct{ lastKey *string }

func (fullFS) Describe() storage.Descriptor {
	return storage.Descriptor{
		ID:   "full",
		Kind: "test",
		Caps: storage.CapRead | storage.CapWrite | storage.CapDelete | storage.CapStat,
	}
}
func (fullFS) Ready() bool  { return true }
func (fullFS) Close() error { return nil }
func (f fullFS) Get(_ context.Context, key string, _ *storage.Range) (*storage.Object, error) {
	*f.lastKey = key
	return &storage.Object{ObjectInfo: storage.ObjectInfo{Key: storage.Key(key), Size: 3}}, nil
}

func (fullFS) Put(context.Context, storage.Put) (storage.ObjectInfo, error) {
	return storage.ObjectInfo{Key: "assigned", Size: 1}, nil
}
func (fullFS) Delete(context.Context, string) error { return nil }
func (fullFS) Stat(_ context.Context, key string) (storage.ObjectInfo, error) {
	return storage.ObjectInfo{Key: storage.Key(key), Size: 3}, nil
}

func TestNewRejectsBadDescriptors(t *testing.T) {
	cases := []struct {
		name string
		fs   []storage.FS
		want string
	}{
		{"empty id", []storage.FS{bareFS{}}, "empty id"},
		{"slash id", []storage.FS{bareFS{id: "a/b"}}, "must not contain"},
		{"duplicate id", []storage.FS{readFS{}, readFS{}}, "duplicate id"},
		{"overstated", []storage.FS{bareFS{id: "x", caps: storage.CapRead}}, "does not implement"},
		{"understated", []storage.FS{silentFS{id: "s"}}, "implements read but does not advertise"},
		{"unknown bit", []storage.FS{bareFS{id: "x", caps: 1 << 15}}, "unknown capability bits"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			_, err := storage.New(tc.fs...)
			if err == nil || !strings.Contains(err.Error(), tc.want) {
				t.Fatalf("New() error = %v, want containing %q", err, tc.want)
			}
		})
	}
}

// readyFS is a Reader whose readiness is controlled by the test.
type readyFS struct {
	id    string
	ready bool
}

func (f readyFS) Describe() storage.Descriptor {
	return storage.Descriptor{ID: f.id, Kind: "test", Caps: storage.CapRead}
}
func (f readyFS) Ready() bool { return f.ready }
func (readyFS) Close() error  { return nil }
func (readyFS) Get(context.Context, string, *storage.Range) (*storage.Object, error) {
	return &storage.Object{}, nil
}

func TestReadyFiltersMounts(t *testing.T) {
	s, err := storage.New(readyFS{id: "a", ready: true}, readyFS{id: "b"})
	if err != nil {
		t.Fatal(err)
	}
	all := s.Mounts()
	if len(all) != 2 || all[0].Ready != true || all[1].Ready != false {
		t.Fatalf("Mounts() = %+v, want a ready and b unready", all)
	}
	ready := s.Ready()
	if len(ready) != 1 || ready[0].ID != "a" {
		t.Fatalf("Ready() = %+v, want only a", ready)
	}
}

func TestManagerRoutes(t *testing.T) {
	ctx := context.Background()
	var lastKey string
	s, err := storage.New(readFS{}, fullFS{lastKey: &lastKey})
	if err != nil {
		t.Fatal(err)
	}

	obj, err := s.Get(ctx, "full", "a/b", nil)
	if err != nil {
		t.Fatal(err)
	}
	if lastKey != "a/b" {
		t.Fatalf("provider got %q, want %q", lastKey, "a/b")
	}
	if obj.Key != "a/b" {
		t.Fatalf("object key = %q, want the provider key back", obj.Key)
	}

	info, err := s.Put(ctx, storage.Put{StorageID: "full", Size: 1, Body: strings.NewReader("x")})
	if err != nil {
		t.Fatal(err)
	}
	if info.Key != "assigned" {
		t.Fatalf("put key = %q, want provider key", info.Key)
	}

	info, err = s.Stat(ctx, "full", "k")
	if err != nil || info.Key != "k" {
		t.Fatalf("stat = %+v, %v", info, err)
	}

	if err := s.Delete(ctx, "full", "k"); err != nil {
		t.Fatal(err)
	}
}

func TestManagerErrors(t *testing.T) {
	ctx := context.Background()
	s, err := storage.New(readFS{})
	if err != nil {
		t.Fatal(err)
	}

	if _, err := s.Get(ctx, "r", "", nil); !errors.Is(err, storage.ErrInvalidKey) {
		t.Errorf("empty key error = %v, want ErrInvalidKey", err)
	}
	if _, err := s.Get(ctx, "nope", "x", nil); !errors.Is(err, storage.ErrFSNotFound) {
		t.Errorf("unknown fs error = %v, want ErrFSNotFound", err)
	}
	if _, err := s.Put(ctx, storage.Put{StorageID: "nope"}); !errors.Is(err, storage.ErrFSNotFound) {
		t.Errorf("put unknown fs error = %v, want ErrFSNotFound", err)
	}
}

func TestSetEnabled(t *testing.T) {
	ctx := context.Background()
	s, err := storage.New(mem.New("m1"))
	if err != nil {
		t.Fatal(err)
	}
	info, err := s.Put(ctx, storage.Put{StorageID: "m1", Size: 2, Body: strings.NewReader("hi")})
	if err != nil {
		t.Fatal(err)
	}
	if err := s.SetEnabled("m1", false); err != nil {
		t.Fatalf("disable: %v", err)
	}
	mounts := s.Mounts()
	if len(mounts) != 1 || mounts[0].Enabled {
		t.Fatalf("Mounts() = %+v, want disabled", mounts)
	}
	// Disabling stops new writes; keys already stored keep resolving.
	if _, err := s.Get(ctx, "m1", info.Key, nil); err != nil {
		t.Fatalf("read after disable: %v", err)
	}
	if err := s.SetEnabled("nope", true); !errors.Is(err, storage.ErrFSNotFound) {
		t.Fatalf("unknown id error = %v, want ErrFSNotFound", err)
	}
	if err := s.SetEnabled("m1", true); err != nil {
		t.Fatalf("re-enable: %v", err)
	}
	if mounts := s.Mounts(); !mounts[0].Enabled {
		t.Fatalf("Mounts() after re-enable = %+v", mounts)
	}
}

func TestPutReportsChecksumForEveryProvider(t *testing.T) {
	ctx := context.Background()
	l, err := local.New(local.Config{ID: "l1", Root: t.TempDir()})
	if err != nil {
		t.Fatal(err)
	}
	s, err := storage.New(l, mem.New("m1"))
	if err != nil {
		t.Fatal(err)
	}
	const want = "sha256:2cf24dba5fb0a30e26e83b2ac5b9e29e1b161e5c1fa7425e73043362938b9824" // sha256("hello")
	for _, id := range []string{"l1", "m1"} {
		info, err := s.Put(ctx, storage.Put{
			StorageID: id, Size: 5, ContentType: "text/plain", Body: strings.NewReader("hello"),
		})
		if err != nil {
			t.Fatalf("%s: %v", id, err)
		}
		if info.Checksum != want {
			t.Fatalf("%s checksum = %q, want %q", id, info.Checksum, want)
		}
	}
}

func TestManagerWithProviders(t *testing.T) {
	ctx := context.Background()
	l, err := local.New(local.Config{ID: "l1", Root: t.TempDir()})
	if err != nil {
		t.Fatal(err)
	}
	m := mem.New("m1")
	s, err := storage.New(m, l)
	if err != nil {
		t.Fatal(err)
	}

	mounts := s.Mounts()
	if len(mounts) != 2 || mounts[0].ID != "l1" || mounts[1].ID != "m1" || !mounts[0].Enabled {
		t.Fatalf("Mounts() = %+v, want sorted, enabled l1, m1", mounts)
	}

	info, err := s.Put(ctx, storage.Put{
		StorageID: "l1", Size: 5, ContentType: "text/plain", Body: strings.NewReader("hello"),
	})
	if err != nil {
		t.Fatal(err)
	}
	if info.Key == "" {
		t.Fatalf("key = %q, want assigned key", info.Key)
	}

	obj, err := s.Get(ctx, "l1", info.Key, &storage.Range{Offset: 1, Length: 3})
	if err != nil {
		t.Fatal(err)
	}
	defer obj.Body.Close()
	got, err := io.ReadAll(obj.Body)
	if err != nil {
		t.Fatal(err)
	}
	if string(got) != "ell" {
		t.Fatalf("ranged read = %q, want %q", got, "ell")
	}
	if obj.Range == nil || obj.Range.Offset != 1 || obj.Range.Length != 3 {
		t.Fatalf("range = %+v, want the served segment backfilled", obj.Range)
	}
	if !strings.HasPrefix(obj.ContentType, "text/plain") {
		t.Fatalf("content type = %q", obj.ContentType)
	}

	minfo, err := s.Put(ctx, storage.Put{StorageID: "m1", Size: 2, Body: bytes.NewReader([]byte("hi"))})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.Stat(ctx, "m1", minfo.Key); err != nil {
		t.Fatalf("stored key missing: %v", err)
	}
}

func TestSetFSReplacesAndCanDisable(t *testing.T) {
	stg, err := storage.New(mem.New("s3"))
	if err != nil {
		t.Fatalf("new: %v", err)
	}
	replacement := mem.New("s3")
	if err := stg.SetFS(replacement, false); err != nil {
		t.Fatalf("SetFS: %v", err)
	}
	mounts := stg.Mounts()
	if len(mounts) != 1 || mounts[0].ID != "s3" || mounts[0].Enabled {
		t.Fatalf("mounts = %+v", mounts)
	}
}
