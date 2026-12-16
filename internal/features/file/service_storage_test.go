package file

import (
	"context"
	"strings"
	"testing"

	"github.com/lin-snow/ech0/internal/auth"
	"github.com/lin-snow/ech0/internal/auth/authz"
	"github.com/lin-snow/ech0/internal/entity"
	"github.com/lin-snow/ech0/internal/storage"
)

// countingFS is a writable mount that only counts writes.
type countingFS struct {
	id       string
	kind     storage.Kind
	putCalls int
}

func (f *countingFS) Describe() storage.Descriptor {
	return storage.Descriptor{ID: f.id, Kind: f.kind, Caps: storage.CapWrite}
}

func (f *countingFS) Ready() bool { return true }

func (f *countingFS) Close() error { return nil }

func (f *countingFS) Put(context.Context, storage.Put) (storage.ObjectInfo, error) {
	f.putCalls++
	return storage.ObjectInfo{Key: storage.Key(f.id + "/object"), Size: 3}, nil
}

// recordingStore records the row Upload writes.
type recordingStore struct {
	FileStore
	created entity.File
}

func (s *recordingStore) CreateWithMetadata(_ context.Context, f entity.File, _ *entity.FileMeta) error {
	s.created = f
	return nil
}

func uploadTestActor() authz.Actor {
	return authz.NewActor(auth.IdentityFromCredential(entity.CredentialRecord{
		Credential: entity.Credential{
			UserID:   entity.UserID{1},
			Kind:     entity.CredentialKindSession,
			Audience: "web",
		},
		Role:   entity.UserRoleMember,
		Status: entity.UserStatusActive,
	}))
}

func TestUploadRequiresExplicitMount(t *testing.T) {
	cases := []struct {
		name      string
		storageID string
		s3Enabled bool
		wantMount string
		wantErr   bool
	}{
		{name: "local mount", storageID: "local", wantMount: "local"},
		{name: "s3 mount", storageID: "s3", s3Enabled: true, wantMount: "s3"},
		{name: "missing mount field", wantErr: true},
		{name: "blank mount field", storageID: "  ", wantErr: true},
		{name: "unknown mount", storageID: "blob", wantErr: true},
		{name: "disabled mount", storageID: "s3", wantErr: true},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			local := &countingFS{id: "local", kind: storage.KindLocal}
			s3 := &countingFS{id: "s3", kind: storage.KindS3}
			stg, err := storage.New(local, s3)
			if err != nil {
				t.Fatalf("storage: %v", err)
			}
			if !tc.s3Enabled {
				if err := stg.SetEnabled("s3", false); err != nil {
					t.Fatalf("disable s3: %v", err)
				}
			}
			store := &recordingStore{}
			svc := NewFileService(stg, store, cacheTestEchoOwner{}, 1<<20, 0)

			f, err := svc.Upload(context.Background(), uploadTestActor(), UploadInput{
				StorageID:   tc.storageID,
				Name:        "a.txt",
				Size:        3,
				ContentType: "text/plain",
				Body:        strings.NewReader("abc"),
			})
			if tc.wantErr {
				if err == nil {
					t.Fatal("Upload succeeded, want error")
				}
				if local.putCalls != 0 || s3.putCalls != 0 {
					t.Fatalf("writes on failure: local=%d s3=%d", local.putCalls, s3.putCalls)
				}
				return
			}
			if err != nil {
				t.Fatalf("Upload: %v", err)
			}
			if f.StorageID != tc.wantMount || store.created.StorageID != tc.wantMount {
				t.Fatalf("mount = %q / %q, want %q", f.StorageID, store.created.StorageID, tc.wantMount)
			}
		})
	}
}

func TestDefaultStorageAdvertisesSetting(t *testing.T) {
	cases := []struct {
		name       string
		configured string
		setHook    bool
		want       string
	}{
		{name: "configured", configured: "s3", setHook: true, want: "s3"},
		{name: "blank falls back to local", configured: " ", setHook: true, want: "local"},
		{name: "unset falls back to local", want: "local"},
	}

	local := &countingFS{id: "local", kind: storage.KindLocal}
	stg, err := storage.New(local)
	if err != nil {
		t.Fatalf("storage: %v", err)
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			svc := NewFileService(stg, &recordingStore{}, cacheTestEchoOwner{}, 1<<20, 0)
			if tc.setHook {
				svc.SetDefaultStorage(func() string { return tc.configured })
			}
			if got := svc.DefaultStorage(); got != tc.want {
				t.Fatalf("DefaultStorage() = %q, want %q", got, tc.want)
			}
		})
	}
}
