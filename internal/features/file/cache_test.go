package file

import (
	"context"
	"encoding/json"
	"testing"
	"time"
	"uuid"

	"github.com/lin-snow/ech0/internal/auth/authz"
	"github.com/lin-snow/ech0/internal/entity"
	"github.com/lin-snow/ech0/internal/storage"
)

type cacheTestStore struct {
	FileStore
	file       entity.File
	state      FileState
	getCalls   int
	stateCalls int
}

func (s *cacheTestStore) Get(context.Context, entity.FileID) (entity.File, error) {
	s.getCalls++
	return s.file, nil
}

func (s *cacheTestStore) GetState(context.Context, entity.FileID) (FileState, error) {
	s.stateCalls++
	return s.state, nil
}

type cacheTestEchoOwner struct{}

func (cacheTestEchoOwner) GetAccess(context.Context, entity.EchoID) (entity.Echo, error) {
	return entity.Echo{}, entity.ErrNotFound
}

func newCacheTestService(t *testing.T, store *cacheTestStore) *FileService {
	t.Helper()
	return NewFileService(&storage.Storage{}, store, cacheTestEchoOwner{}, 1<<20, 0)
}

func cacheTestFile(t *testing.T) entity.File {
	t.Helper()
	f := entity.NewFile(entity.FileID(uuid.NewV7()), time.Now())
	f.Kind = entity.FileKindManaged
	f.Name = "a.txt"
	f.MIMEType = "text/plain"
	f.Size = 5
	f.Checksum = "sha256:abc"
	f.Owner = entity.FileOwner{FileID: f.ID, Kind: entity.FileOwnerSystem}
	return f
}

func TestGetCachesDisplayButReadsStateFresh(t *testing.T) {
	file := cacheTestFile(t)
	store := &cacheTestStore{file: file, state: FileState{Owner: file.Owner}}
	svc := newCacheTestService(t, store)
	ctx := context.Background()

	first, err := svc.Get(ctx, authz.Actor{}, file.ID)
	if err != nil {
		t.Fatalf("first Get: %v", err)
	}
	if first.Name != file.Name {
		t.Fatalf("name = %q", first.Name)
	}
	if store.getCalls != 1 || store.stateCalls != 0 {
		t.Fatalf("first read calls: get=%d state=%d", store.getCalls, store.stateCalls)
	}

	second, err := svc.Get(ctx, authz.Actor{}, file.ID)
	if err != nil {
		t.Fatalf("cached Get: %v", err)
	}
	if second.Name != file.Name {
		t.Fatalf("cached name = %q", second.Name)
	}
	if store.getCalls != 1 || store.stateCalls != 1 {
		t.Fatalf("cached read calls: get=%d state=%d, want 1 and 1", store.getCalls, store.stateCalls)
	}

	// Ownership changes outside FileService. The display row is warm, but the
	// authorization decision must use the fresh state.
	store.state.Owner = entity.FileOwner{
		FileID:  file.ID,
		Kind:    entity.FileOwnerUpload,
		OwnerID: "someone-else",
	}
	if _, err := svc.Get(ctx, authz.Actor{}, file.ID); err == nil {
		t.Fatal("stale display owner granted access")
	}

	// A tombstone written outside FileService must also win over the cache.
	store.state.Owner = file.Owner
	tombstoned := time.Now().UTC()
	store.state.DeletingAt = &tombstoned
	if _, err := svc.Get(ctx, authz.Actor{}, file.ID); err == nil {
		t.Fatal("stale display status served a tombstoned file")
	}
}

func TestGetClonesCachedMetadata(t *testing.T) {
	file := cacheTestFile(t)
	file.Meta = &entity.FileMeta{
		FileID:  file.ID,
		Kind:    entity.MetaKindImage,
		Payload: json.RawMessage(`{"width":1}`),
	}
	store := &cacheTestStore{file: file, state: FileState{Owner: file.Owner}}
	svc := newCacheTestService(t, store)
	ctx := context.Background()

	first, err := svc.Get(ctx, authz.Actor{}, file.ID)
	if err != nil {
		t.Fatalf("first Get: %v", err)
	}
	first.Meta.Payload[0] = 'x'

	second, err := svc.Get(ctx, authz.Actor{}, file.ID)
	if err != nil {
		t.Fatalf("cached Get: %v", err)
	}
	if got := string(second.Meta.Payload); got != `{"width":1}` {
		t.Fatalf("cached payload was mutated: %s", got)
	}
}
