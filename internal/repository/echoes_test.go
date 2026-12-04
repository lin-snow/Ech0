package repository_test

import (
	"context"
	"encoding/json"
	"errors"
	"path/filepath"
	"testing"
	"time"
	"uuid"

	"github.com/lin-snow/ech0/internal/db"
	"github.com/lin-snow/ech0/internal/entity"
	"github.com/lin-snow/ech0/internal/repository"
)

type echoFixture struct {
	echoes    *repository.Echoes
	tags      *repository.Tags
	reactions *repository.Reactions
	files     *repository.Files
	users     *repository.Users
}

func newEchoFixture(t *testing.T) echoFixture {
	t.Helper()
	database, err := db.Open(context.Background(), db.Config{Path: filepath.Join(t.TempDir(), "repo.db")})
	if err != nil {
		t.Fatalf("db: %v", err)
	}
	t.Cleanup(func() { _ = database.Close() })
	return echoFixture{
		echoes:    repository.NewEchoes(database.DB()),
		tags:      repository.NewTags(database.DB()),
		reactions: repository.NewReactions(database.DB()),
		files:     repository.NewFiles(database.DB()),
		users:     repository.NewUsers(database.DB()),
	}
}

func createUser(t *testing.T, repo *repository.Users, role entity.UserRole) entity.User {
	t.Helper()
	now := time.Now().UTC().Truncate(time.Microsecond)
	user := entity.User{
		Mutable:  entity.NewMutable(entity.UserID(uuid.NewV7()), now),
		Username: "u" + uuid.NewV7().String()[24:],
		Role:     role,
		Status:   entity.UserStatusActive,
	}
	if err := repo.Create(context.Background(), user); err != nil {
		t.Fatalf("create user: %v", err)
	}
	return user
}

func createFinalFile(t *testing.T, repo *repository.Files, owner entity.UserID, mime string) entity.File {
	t.Helper()
	now := time.Now().UTC().Truncate(time.Microsecond)
	file := entity.NewFile(entity.FileID(uuid.NewV7()), now)
	file.Kind = entity.FileKindManaged
	file.UploaderID = owner
	file.Name = "a.bin"
	file.MIMEType = mime
	file.Size = 3
	file.StorageID = "local"
	file.StorageKey = "local/" + uuid.NewV7().String()
	if err := repo.Insert(context.Background(), file); err != nil {
		t.Fatalf("create file: %v", err)
	}
	return file
}

func TestEchoAggregateLifecycle(t *testing.T) {
	f := newEchoFixture(t)
	ctx := context.Background()
	author := createUser(t, f.users, entity.UserRoleMember)
	other := createUser(t, f.users, entity.UserRoleMember)
	file := createFinalFile(t, f.files, author.ID, "image/png")
	now := time.Now().UTC().Truncate(time.Microsecond)

	tag := entity.Tag{Mutable: entity.NewMutable(entity.TagID(uuid.NewV7()), now), Name: "Go", Slug: "go"}
	if err := f.tags.Create(ctx, tag); err != nil {
		t.Fatalf("create tag: %v", err)
	}

	echo := entity.NewEcho(entity.EchoID(uuid.NewV7()), author.ID, now)
	echo.Content = "hello"
	echo.Visibility = entity.VisibilityPrivate
	echo.Attachments = []entity.Attachment{{FileID: file.ID, Position: 0}}
	echo.TagIDs = []entity.TagID{tag.ID}
	echo.Extension = &entity.EchoExtension{
		Type:          entity.ExtensionMusic,
		SchemaVersion: 1,
		Payload:       json.RawMessage(`{"url":"https://example.com/a"}`),
	}
	if err := f.echoes.Create(ctx, echo); err != nil {
		t.Fatalf("create echo: %v", err)
	}

	got, err := f.echoes.Get(ctx, echo.ID)
	if err != nil {
		t.Fatalf("get echo: %v", err)
	}
	if got.Content != "hello" || len(got.Attachments) != 1 || len(got.TagIDs) != 1 || got.Extension == nil {
		t.Fatalf("echo = %+v", got)
	}
	if string(got.Extension.Payload) != `{"url":"https://example.com/a"}` {
		t.Fatalf("extension payload = %s", got.Extension.Payload)
	}
	usage, err := f.tags.UsageCounts(ctx, &author.ID, true)
	if err != nil || usage[tag.ID] != 1 {
		t.Fatalf("author usage = %d, %v", usage[tag.ID], err)
	}

	// Private rows are visible only to their author.
	viewer := author.ID
	page, err := f.echoes.Page(ctx, repository.EchoFilter{ViewerID: &viewer, Authenticated: true, Limit: 10})
	if err != nil || len(page) != 1 {
		t.Fatalf("author page = %+v, %v", page, err)
	}
	page, err = f.echoes.Page(ctx, repository.EchoFilter{Authenticated: false, Limit: 10})
	if err != nil || len(page) != 0 {
		t.Fatalf("anonymous page = %+v, %v", page, err)
	}
	viewer = other.ID
	page, err = f.echoes.Page(ctx, repository.EchoFilter{ViewerID: &viewer, Authenticated: true, Limit: 10})
	if err != nil || len(page) != 0 {
		t.Fatalf("other page = %+v, %v", page, err)
	}

	echo.Content = "edited"
	echo.Attachments = nil
	echo.TagIDs = nil
	echo.Extension = nil
	if err := f.echoes.Update(ctx, echo, 1, now.Add(time.Second)); err != nil {
		t.Fatalf("update: %v", err)
	}
	if err := f.echoes.Update(ctx, echo, 1, now.Add(2*time.Second)); !errors.Is(err, repository.ErrConflict) {
		t.Fatalf("stale update = %v, want ErrConflict", err)
	}
	got, err = f.echoes.Get(ctx, echo.ID)
	if err != nil {
		t.Fatalf("get updated: %v", err)
	}
	if got.Content != "edited" || got.Version != 2 || len(got.Attachments) != 0 || len(got.TagIDs) != 0 || got.Extension != nil {
		t.Fatalf("updated = %+v", got)
	}

	// Reactions are idempotent and keep each viewer's own state.
	reaction := entity.Reaction{
		Base:   entity.Base[entity.ReactionID]{ID: entity.ReactionID(uuid.NewV7()), CreatedAt: now},
		UserID: author.ID, EchoID: echo.ID, Type: entity.ReactionHeart,
	}
	for range 2 {
		if err := f.reactions.Add(ctx, reaction); err != nil {
			t.Fatalf("add reaction: %v", err)
		}
	}
	otherReaction := reaction
	otherReaction.ID = entity.ReactionID(uuid.NewV7())
	otherReaction.UserID = other.ID
	if err := f.reactions.Add(ctx, otherReaction); err != nil {
		t.Fatalf("add other reaction: %v", err)
	}
	counts, err := f.reactions.CountsFor(ctx, []entity.EchoID{echo.ID}, &author.ID)
	if err != nil {
		t.Fatalf("counts: %v", err)
	}
	if len(counts[echo.ID]) != 1 || counts[echo.ID][0].Count != 2 || !counts[echo.ID][0].Reacted {
		t.Fatalf("counts = %+v", counts[echo.ID])
	}

	// Replacement removed the tag link.
	usage, err = f.tags.UsageCounts(ctx, nil, false)
	if err != nil || usage[tag.ID] != 0 {
		t.Fatalf("anonymous usage = %d, %v", usage[tag.ID], err)
	}
	usage, err = f.tags.UsageCounts(ctx, &author.ID, true)
	if err != nil || usage[tag.ID] != 0 {
		t.Fatalf("author usage after replacement = %d, %v", usage[tag.ID], err)
	}

	if err := f.echoes.Delete(ctx, echo.ID); err != nil {
		t.Fatalf("delete: %v", err)
	}
	if _, err := f.echoes.Get(ctx, echo.ID); !errors.Is(err, repository.ErrNotFound) {
		t.Fatalf("get deleted = %v, want ErrNotFound", err)
	}
}
