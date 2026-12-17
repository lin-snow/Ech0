package repository_test

import (
	"context"
	"errors"
	"testing"
	"time"
	"uuid"

	"github.com/lin-snow/ech0/internal/entity"
)

func newFile(t *testing.T, key string) entity.File {
	t.Helper()
	now := time.Now().UTC().Truncate(time.Microsecond)
	return entity.File{
		Mutable: entity.Mutable[entity.FileID]{
			Base:      entity.Base[entity.FileID]{ID: entity.FileID(uuid.NewV7()), CreatedAt: now},
			UpdatedAt: now,
			Version:   1,
		},
		Kind:       entity.FileKindManaged,
		Name:       "a.txt",
		MIMEType:   "text/plain",
		Size:       3,
		StorageID:  "local",
		StorageKey: key,
	}
}

func TestFileLifecycle(t *testing.T) {
	repo := newTestStore(t).Files
	ctx := context.Background()
	now := time.Now().UTC().Truncate(time.Microsecond)
	file := newFile(t, "local/ab/cd/1.bin")

	if err := repo.Create(ctx, file); err != nil {
		t.Fatalf("insert: %v", err)
	}
	got, err := repo.Get(ctx, file.ID)
	if err != nil {
		t.Fatalf("get: %v", err)
	}
	if got.Status() != entity.StatusActive {
		t.Fatalf("status = %q, want active", got.Status())
	}

	renamed, err := repo.UpdateName(ctx, file.ID, "b.png", now)
	if err != nil || renamed.Name != "b.png" || renamed.Version != 2 {
		t.Fatalf("rename = %+v, %v", renamed, err)
	}

	if _, err := repo.Tombstone(ctx, file.ID, now, now); err != nil {
		t.Fatalf("tombstone: %v", err)
	}
	items, err := repo.ClaimPurge(ctx, now.Add(time.Second), now.Add(time.Hour), 10)
	if err != nil {
		t.Fatalf("claim: %v", err)
	}
	if len(items) != 1 || items[0].StorageKey != "local/ab/cd/1.bin" {
		t.Fatalf("claim = %+v", items)
	}
	if len(items[0].StorageID) == 0 {
		t.Fatal("claim lost the mount id")
	}

	// A stale lease must not delete the row.
	if err := repo.Purge(ctx, file.ID, now.Add(2*time.Hour)); err != nil {
		t.Fatalf("purge with wrong lease: %v", err)
	}
	if _, err := repo.Get(ctx, file.ID); err != nil {
		t.Fatalf("row vanished before its lease: %v", err)
	}

	if err := repo.Purge(ctx, file.ID, now.Add(time.Hour)); err != nil {
		t.Fatalf("purge: %v", err)
	}
	if _, err := repo.Get(ctx, file.ID); !errors.Is(err, entity.ErrNotFound) {
		t.Fatalf("get after purge = %v, want entity.ErrNotFound", err)
	}
}

func TestLiveKeyIsUnique(t *testing.T) {
	repo := newTestStore(t).Files
	ctx := context.Background()

	first := newFile(t, "local/same")
	if err := repo.Create(ctx, first); err != nil {
		t.Fatalf("first insert: %v", err)
	}

	second := newFile(t, "local/same")
	if err := repo.Create(ctx, second); !errors.Is(err, entity.ErrDuplicate) {
		t.Fatalf("duplicate insert = %v, want entity.ErrDuplicate", err)
	}
}

// A file that an Echo owns must not be tombstoned or deleted underneath it,
// even if a service read said it was unbound a moment earlier.
func TestOwnedFileCannotBeDestroyed(t *testing.T) {
	store := newTestStore(t)
	ctx := context.Background()
	user := newTestUser(t, store)

	managed := newFile(t, "local/own/1")
	managed.UploaderID = user.ID
	if err := store.Files.Create(ctx, managed); err != nil {
		t.Fatalf("insert managed: %v", err)
	}
	echo := entity.NewEcho(entity.EchoID(uuid.NewV7()), user.ID, time.Now().UTC())
	echo.Content = "attached"
	echo.Attachments = []entity.Attachment{{FileID: managed.ID}}
	if err := store.Echoes.Create(ctx, echo); err != nil {
		t.Fatalf("create echo: %v", err)
	}

	now := time.Now().UTC()
	if _, err := store.Files.Tombstone(ctx, managed.ID, now, now.Add(time.Hour)); !errors.Is(err, entity.ErrConflict) {
		t.Fatalf("tombstone echo-owned = %v, want entity.ErrConflict", err)
	}
	if got, err := store.Files.Get(ctx, managed.ID); err != nil || got.Status() != entity.StatusActive {
		t.Fatalf("file after rejected tombstone = %+v, %v", got, err)
	}

	linked := newFile(t, "")
	linked.Kind = entity.FileKindLinked
	linked.StorageID, linked.StorageKey, linked.Size, linked.Checksum = "", "", 0, ""
	linked.URL = "https://example.com/owned.png"
	linked.UploaderID = user.ID
	if err := store.Files.Create(ctx, linked); err != nil {
		t.Fatalf("insert linked: %v", err)
	}
	other := entity.NewEcho(entity.EchoID(uuid.NewV7()), user.ID, time.Now().UTC())
	other.Content = "attached link"
	other.Attachments = []entity.Attachment{{FileID: linked.ID}}
	if err := store.Echoes.Create(ctx, other); err != nil {
		t.Fatalf("create echo: %v", err)
	}
	if err := store.Files.DeleteNow(ctx, linked.ID); !errors.Is(err, entity.ErrConflict) {
		t.Fatalf("delete echo-owned = %v, want entity.ErrConflict", err)
	}
}

// A tombstoned file is not an unbound upload: it cannot be claimed as an
// avatar or a system asset on its way out.
func TestTombstonedFileCannotBeClaimed(t *testing.T) {
	store := newTestStore(t)
	ctx := context.Background()
	user := newTestUser(t, store)
	file := newFile(t, "local/claim/1")
	file.UploaderID = user.ID
	if err := store.Files.Create(ctx, file); err != nil {
		t.Fatalf("insert: %v", err)
	}
	now := time.Now().UTC()
	if _, err := store.Files.Tombstone(ctx, file.ID, now, now.Add(time.Hour)); err != nil {
		t.Fatalf("tombstone: %v", err)
	}
	if err := store.Files.ClaimPublicOwner(ctx, file.ID, entity.FileOwnerAvatar, user.ID.String(), now); !errors.Is(err, entity.ErrFileOwnerConflict) {
		t.Fatalf("claim tombstoned = %v, want entity.ErrFileOwnerConflict", err)
	}

	echo := entity.NewEcho(entity.EchoID(uuid.NewV7()), user.ID, time.Now().UTC())
	echo.Content = "late attach"
	echo.Attachments = []entity.Attachment{{FileID: file.ID}}
	if err := store.Echoes.Create(ctx, echo); !errors.Is(err, entity.ErrFileOwnerConflict) {
		t.Fatalf("attach tombstoned = %v, want entity.ErrFileOwnerConflict", err)
	}
}

// Orphan cleanup tombstones only files that no record references and that have
// been unbound long enough. A live echo, avatar, or instance logo is a
// reference even when its owner row is old.
func TestTombstoneOrphansRespectsReferencesAndAge(t *testing.T) {
	store := newTestStore(t)
	ctx := context.Background()
	now := time.Now().UTC().Truncate(time.Microsecond)
	old := now.Add(-2 * time.Hour)
	user := newTestUser(t, store)

	insert := func(key string, at time.Time) entity.File {
		t.Helper()
		f := newFile(t, key)
		f.CreatedAt, f.UpdatedAt = at, at
		f.UploaderID = user.ID
		if err := store.Files.Create(ctx, f); err != nil {
			t.Fatalf("insert %s: %v", key, err)
		}
		return f
	}

	orphan := insert("local/orphan/1", old)
	fresh := insert("local/orphan/2", now)
	echoFile := insert("local/orphan/3", old)
	avatarFile := insert("local/orphan/4", old)
	logoFile := insert("local/orphan/5", old)

	echo := entity.NewEcho(entity.EchoID(uuid.NewV7()), user.ID, now)
	echo.Content = "attached"
	echo.Attachments = []entity.Attachment{{FileID: echoFile.ID}}
	if err := store.Echoes.Create(ctx, echo); err != nil {
		t.Fatalf("create echo: %v", err)
	}

	avatarUser, err := store.Users.Get(ctx, user.ID)
	if err != nil {
		t.Fatalf("get user: %v", err)
	}
	avatarUser.AvatarFileID = &avatarFile.ID
	if _, err := store.Users.UpdateProfile(ctx, avatarUser, avatarUser.Version, now); err != nil {
		t.Fatalf("set avatar: %v", err)
	}

	logo := `{"siteTitle":"Ech0","logoFile":"files/` + logoFile.ID.String() + `"}`
	if _, err := store.Settings.Create(ctx, "setting.system", logo, "test", now); err != nil {
		t.Fatalf("insert settings: %v", err)
	}
	// The settings row names the logo; the File's owner columns are what make
	// it a live system asset and keep the sweep away from it.
	if err := store.Files.ClaimPublicOwner(ctx, logoFile.ID, entity.FileOwnerSystem, "logo", now); err != nil {
		t.Fatalf("claim logo: %v", err)
	}

	purgeAt := now.Add(24 * time.Hour)
	n, err := store.Files.TombstoneOrphans(ctx, now.Add(-time.Hour), now, purgeAt)
	if err != nil {
		t.Fatalf("cleanup: %v", err)
	}
	if n != 1 {
		t.Fatalf("first cleanup tombstoned %d, want 1", n)
	}
	if got, err := store.Files.Get(ctx, orphan.ID); err != nil || got.Status() != entity.StatusDeleting {
		t.Fatalf("orphan = %+v, %v; want deleting", got, err)
	}
	if got, err := store.Files.Get(ctx, fresh.ID); err != nil || got.Status() != entity.StatusActive {
		t.Fatalf("fresh file = %+v, %v; want active", got, err)
	}

	// A future cutoff removes the age guard: references alone must protect.
	n, err = store.Files.TombstoneOrphans(ctx, now.Add(time.Hour), now, purgeAt)
	if err != nil {
		t.Fatalf("cleanup references: %v", err)
	}
	if n != 1 {
		t.Fatalf("second cleanup tombstoned %d, want 1 (the fresh upload)", n)
	}
	for name, id := range map[string]entity.FileID{
		"echo":   echoFile.ID,
		"avatar": avatarFile.ID,
		"logo":   logoFile.ID,
	} {
		if got, err := store.Files.Get(ctx, id); err != nil || got.Status() != entity.StatusActive {
			t.Fatalf("%s file = %+v, %v; want active", name, got, err)
		}
	}
	if got, err := store.Files.Get(ctx, fresh.ID); err != nil || got.Status() != entity.StatusDeleting {
		t.Fatalf("fresh file after cleanup = %+v, %v; want deleting", got, err)
	}
}

func TestSystemOwnerIsSingleton(t *testing.T) {
	store := newTestStore(t)
	ctx := context.Background()
	now := time.Now().UTC().Truncate(time.Microsecond)
	user := newTestUser(t, store)

	first := newFile(t, "local/system/1.bin")
	first.UploaderID = user.ID
	second := newFile(t, "local/system/2.bin")
	second.UploaderID = user.ID
	for _, f := range []entity.File{first, second} {
		if err := store.Files.Create(ctx, f); err != nil {
			t.Fatalf("insert %s: %v", f.StorageKey, err)
		}
	}

	if err := store.Files.ClaimPublicOwner(ctx, first.ID, entity.FileOwnerSystem, "logo", now); err != nil {
		t.Fatalf("claim first: %v", err)
	}
	if err := store.Files.ClaimPublicOwner(ctx, second.ID, entity.FileOwnerSystem, "logo", now.Add(time.Second)); err != nil {
		t.Fatalf("claim second: %v", err)
	}

	old, err := store.Files.GetOwner(ctx, first.ID)
	if err != nil {
		t.Fatalf("old owner: %v", err)
	}
	if old.Kind != entity.FileOwnerUpload || old.OwnerID != user.ID.String() {
		t.Fatalf("old owner = %+v, want upload by %s", old, user.ID)
	}
	cur, err := store.Files.GetOwner(ctx, second.ID)
	if err != nil {
		t.Fatalf("current owner: %v", err)
	}
	if cur.Kind != entity.FileOwnerSystem {
		t.Fatalf("current owner = %+v, want system", cur)
	}
}
