package service_test

import (
	"context"
	"database/sql"
	"errors"
	"io"
	"path/filepath"
	"strings"
	"testing"
	"time"
	"uuid"

	"github.com/lin-snow/ech0/internal/apierror"
	"github.com/lin-snow/ech0/internal/authn"
	"github.com/lin-snow/ech0/internal/authz"
	"github.com/lin-snow/ech0/internal/db"
	"github.com/lin-snow/ech0/internal/entity"
	"github.com/lin-snow/ech0/internal/repository"
	"github.com/lin-snow/ech0/internal/service"
	"github.com/lin-snow/ech0/internal/storage"
	"github.com/lin-snow/ech0/internal/storage/provider/mem"
)

var testActor = authz.NewActor(authn.NewIdentity(entity.UserID(uuid.NewV7()), authn.KindSession, entity.UserRoleMember, entity.UserStatusActive, "web", entity.CredentialID{}, nil))

func newService(t *testing.T, providers ...storage.FS) (*service.FileService, *repository.Files) {
	t.Helper()
	svc, repo, _, _ := newFileService(t, providers...)
	return svc, repo
}

func newFileService(t *testing.T, providers ...storage.FS) (*service.FileService, *repository.Files, *storage.Storage, *sql.DB) {
	t.Helper()
	database, err := db.Open(context.Background(), db.Config{Path: filepath.Join(t.TempDir(), "svc.db")})
	if err != nil {
		t.Fatalf("db: %v", err)
	}
	t.Cleanup(func() { _ = database.Close() })

	user := testUser(t, "files", entity.UserRoleMember, time.Now().UTC())
	user.ID = testActor.UserID()
	if err := repository.NewUsers(database.DB()).Create(context.Background(), user); err != nil {
		t.Fatalf("user: %v", err)
	}

	stg, err := storage.New(providers...)
	if err != nil {
		t.Fatalf("storage: %v", err)
	}
	repo := repository.NewFiles(database.DB())
	echoes := repository.NewEchoes(database.DB())
	return service.NewFileService(stg, repo, echoes, 1<<30), repo, stg, database.DB()
}

func TestUploadRequiresExplicitMount(t *testing.T) {
	svc, _, stg, _ := newFileService(t, mem.New("mem"))
	if err := stg.SetEnabled("mem", false); err != nil {
		t.Fatal(err)
	}
	in := service.UploadInput{Name: "a.txt", Size: 1, Body: strings.NewReader("x")}

	_, err := svc.Upload(context.Background(), testActor, in)
	if got := asAPIError(t, err).Reason(); got != "FIELD_INVALID" {
		t.Fatalf("missing mount reason = %q, want FIELD_INVALID", got)
	}

	in.StorageID = "mem"
	_, err = svc.Upload(context.Background(), testActor, in)
	if got := asAPIError(t, err).Reason(); got != apierror.ReasonStorageDisabled {
		t.Fatalf("named mount reason = %q, want STORAGE_DISABLED", got)
	}

	if err := stg.SetEnabled("mem", true); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.Upload(context.Background(), testActor, in); err != nil {
		t.Fatalf("upload after re-enable: %v", err)
	}
}

func TestUploadStoragesListsOnlyWritableMounts(t *testing.T) {
	svc, _, stg, _ := newFileService(t, mem.New("mem"))
	ctx := context.Background()

	mounts, err := svc.UploadStorages(ctx, testActor)
	if err != nil {
		t.Fatalf("upload storages: %v", err)
	}
	if len(mounts) != 1 || mounts[0].ID != "mem" || !mounts[0].Enabled {
		t.Fatalf("upload storages = %+v, want the enabled mem mount", mounts)
	}

	if _, err := svc.Storages(ctx, testActor); err == nil {
		t.Fatal("member unexpectedly listed the admin storage view")
	}

	if err := stg.SetEnabled("mem", false); err != nil {
		t.Fatal(err)
	}
	mounts, err = svc.UploadStorages(ctx, testActor)
	if err != nil {
		t.Fatalf("disabled upload storages: %v", err)
	}
	if len(mounts) != 0 {
		t.Fatalf("disabled upload storages = %+v, want none", mounts)
	}
}

func asAPIError(t *testing.T, err error) *apierror.Error {
	t.Helper()
	var apiErr *apierror.Error
	if !errors.As(err, &apiErr) {
		t.Fatalf("error = %v, want *apierror.Error", err)
	}
	return apiErr
}

func TestServerSideUpload(t *testing.T) {
	svc, repo := newService(t, mem.New("mem"))
	ctx := context.Background()

	file, err := svc.Upload(ctx, testActor, service.UploadInput{
		StorageID: "mem",
		Name:      "a.txt",
		Size:      11,
		Body:      strings.NewReader("hello world"),
	})
	if err != nil {
		t.Fatalf("upload: %v", err)
	}
	if file.Status() != entity.StatusActive || file.Kind != entity.FileKindManaged || file.Size != 11 {
		t.Fatalf("file = %+v", file)
	}
	if !strings.HasPrefix(file.MIMEType, "text/plain") {
		t.Fatalf("mime = %q, want sniffed text/plain", file.MIMEType)
	}

	_, obj, err := svc.Content(ctx, testActor, file.ID, nil)
	if err != nil {
		t.Fatalf("content: %v", err)
	}
	defer func() { _ = obj.Body.Close() }()
	body, _ := io.ReadAll(obj.Body)
	if string(body) != "hello world" {
		t.Fatalf("body = %q", body)
	}

	_, ranged, err := svc.Content(ctx, testActor, file.ID, &storage.Range{Offset: 6, Length: 5})
	if err != nil {
		t.Fatalf("ranged content: %v", err)
	}
	defer func() { _ = ranged.Body.Close() }()
	body, _ = io.ReadAll(ranged.Body)
	if string(body) != "world" {
		t.Fatalf("ranged body = %q", body)
	}
	if ranged.Range == nil || *ranged.Range != (storage.Range{Offset: 6, Length: 5}) {
		t.Fatalf("range = %+v", ranged.Range)
	}

	renamed, err := svc.Rename(ctx, testActor, file.ID, "b.txt")
	if err != nil || renamed.Name != "b.txt" {
		t.Fatalf("rename = %+v, %v", renamed, err)
	}
	if err := svc.Delete(ctx, testActor, file.ID); err != nil {
		t.Fatalf("delete: %v", err)
	}
	if _, err := svc.Get(ctx, testActor, file.ID); err == nil {
		t.Fatal("deleted file is still readable")
	}

	if err := svc.Sweep(ctx, time.Now().Add(25*time.Hour)); err != nil {
		t.Fatalf("sweep: %v", err)
	}
	if _, err := repo.Get(ctx, file.ID); err == nil {
		t.Fatal("row survived the sweep")
	}
}

func TestLinkedFile(t *testing.T) {
	svc, repo := newService(t, mem.New("mem"))
	ctx := context.Background()

	file, err := svc.CreateLink(ctx, testActor, service.LinkInput{URL: "https://example.com/pic.png"})
	if err != nil {
		t.Fatalf("create link: %v", err)
	}
	if file.Status() != entity.StatusActive || file.Kind != entity.FileKindLinked || file.Size != 0 {
		t.Fatalf("file = %+v", file)
	}
	if file.Name != "pic.png" || file.MIMEType != "image/png" {
		t.Fatalf("name/mime = %q/%q", file.Name, file.MIMEType)
	}
	if file.StorageID != "" || file.StorageKey != "" || file.URL != "https://example.com/pic.png" {
		t.Fatalf("address = %q/%q/%q", file.StorageID, file.StorageKey, file.URL)
	}

	_, obj, err := svc.Content(ctx, testActor, file.ID, nil)
	if err != nil {
		t.Fatalf("content: %v", err)
	}
	if obj.Body != nil || obj.URL != "https://example.com/pic.png" {
		t.Fatalf("object = %+v", obj)
	}

	if err := svc.Delete(ctx, testActor, file.ID); err != nil {
		t.Fatalf("delete: %v", err)
	}
	if _, err := repo.Get(ctx, file.ID); !errors.Is(err, repository.ErrNotFound) {
		t.Fatalf("linked row survived delete: %v", err)
	}
}

func TestLinkedURLValidation(t *testing.T) {
	svc, _ := newService(t, mem.New("mem"))
	ctx := context.Background()
	for _, raw := range []string{"ftp://example.com/a", "https://user:pass@example.com/a", "/relative"} {
		if _, err := svc.CreateLink(ctx, testActor, service.LinkInput{URL: raw}); err == nil {
			t.Fatalf("accepted invalid url %q", raw)
		}
	}
}

func TestListFilesCursor(t *testing.T) {
	svc, _ := newService(t, mem.New("mem"))
	ctx := context.Background()

	for range 3 {
		if _, err := svc.Upload(ctx, testActor, service.UploadInput{
			StorageID: "mem",
			Name:      "file.txt",
			Size:      1,
			Body:      strings.NewReader("x"),
		}); err != nil {
			t.Fatalf("upload: %v", err)
		}
	}

	first, err := svc.List(ctx, testActor, service.FileListInput{PageSize: 2})
	if err != nil {
		t.Fatalf("first page: %v", err)
	}
	if len(first.Items) != 2 || first.NextPageToken == "" {
		t.Fatalf("first page = %d items, token %q", len(first.Items), first.NextPageToken)
	}

	second, err := svc.List(ctx, testActor, service.FileListInput{PageSize: 2, PageToken: first.NextPageToken})
	if err != nil {
		t.Fatalf("second page: %v", err)
	}
	if len(second.Items) != 1 || second.NextPageToken != "" {
		t.Fatalf("second page = %d items, token %q", len(second.Items), second.NextPageToken)
	}
	if first.Items[0].ID == second.Items[0].ID || first.Items[1].ID == second.Items[0].ID {
		t.Fatal("pages overlapped")
	}

	if _, err := svc.List(ctx, testActor, service.FileListInput{
		PageSize:  2,
		PageToken: first.NextPageToken,
		Search:    "different",
	}); err == nil {
		t.Fatal("changed filter accepted the old page token")
	}
}

func TestFileListMatchesOwner(t *testing.T) {
	svc, repo, _, database := newFileService(t, mem.New("mem"))
	ctx := context.Background()
	users := repository.NewUsers(database)
	ownerUser := testUser(t, "owner", entity.UserRoleMember, time.Now().UTC())
	otherUser := testUser(t, "other", entity.UserRoleMember, time.Now().UTC())
	if err := users.Create(ctx, ownerUser); err != nil {
		t.Fatal(err)
	}
	if err := users.Create(ctx, otherUser); err != nil {
		t.Fatal(err)
	}
	owner := ownerUser.ID
	other := otherUser.ID

	ownA := insertListFile(t, repo, owner, "own-a.txt")
	ownB := insertListFile(t, repo, owner, "own-b.txt")
	foreign := insertListFile(t, repo, other, "foreign.txt")
	public := insertListFile(t, repo, owner, "logo.png")
	if err := repo.ClaimPublicOwner(ctx, public.ID, entity.FileOwnerSystem, "logo", time.Now().UTC()); err != nil {
		t.Fatalf("claim system: %v", err)
	}

	actors := map[string]struct {
		actor authz.Actor
		want  map[entity.FileID]bool
	}{
		"anonymous": {authz.Anonymous, map[entity.FileID]bool{public.ID: true}},
		"owner": {
			authz.NewActor(authn.NewIdentity(
				owner, authn.KindSession, entity.UserRoleMember, entity.UserStatusActive, "web", entity.CredentialID{}, nil)),
			map[entity.FileID]bool{ownA.ID: true, ownB.ID: true, public.ID: true},
		},
		"other": {
			authz.NewActor(authn.NewIdentity(
				other, authn.KindSession, entity.UserRoleMember, entity.UserStatusActive, "web", entity.CredentialID{}, nil)),
			map[entity.FileID]bool{foreign.ID: true, public.ID: true},
		},
		"admin": {
			authz.NewActor(authn.NewIdentity(
				entity.UserID(uuid.NewV7()), authn.KindSession, entity.UserRoleAdmin, entity.UserStatusActive, "web", entity.CredentialID{}, nil)),
			map[entity.FileID]bool{ownA.ID: true, ownB.ID: true, foreign.ID: true, public.ID: true},
		},
	}

	for name, tc := range actors {
		t.Run(name, func(t *testing.T) {
			page, err := svc.List(ctx, tc.actor, service.FileListInput{PageSize: 100})
			if err != nil {
				t.Fatal(err)
			}
			listed := make(map[entity.FileID]bool, len(page.Items))
			for _, file := range page.Items {
				listed[file.ID] = true
			}
			if len(listed) != len(tc.want) {
				t.Fatalf("listed %d files, want %d: %+v", len(listed), len(tc.want), listed)
			}
			for id := range tc.want {
				if !listed[id] {
					t.Errorf("file %s missing from list", id)
				}
			}
		})
	}
}

func insertListFile(t *testing.T, repo *repository.Files, uploader entity.UserID, name string) entity.File {
	t.Helper()
	now := time.Now().UTC()
	file := entity.NewFile(entity.FileID(uuid.NewV7()), now)
	file.Kind = entity.FileKindManaged
	file.UploaderID = uploader
	file.Name = name
	file.MIMEType = "text/plain"
	file.Size = 1
	file.StorageID = "mem"
	file.StorageKey = name
	if err := repo.Insert(context.Background(), file); err != nil {
		t.Fatalf("insert %s: %v", name, err)
	}
	return file
}
