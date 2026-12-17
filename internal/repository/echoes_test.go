package repository_test

import (
	"context"
	"encoding/json"
	"errors"
	"testing"
	"time"
	"uuid"

	"github.com/lin-snow/ech0/internal/entity"
	echofeat "github.com/lin-snow/ech0/internal/features/echo"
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
	store := newTestStore(t)
	return echoFixture{
		echoes:    store.Echoes,
		tags:      store.Tags,
		reactions: store.Reactions,
		files:     store.Files,
		users:     store.Users,
	}
}

func createUser(t *testing.T, repo *repository.Users) entity.User {
	t.Helper()
	now := time.Now().UTC().Truncate(time.Microsecond)
	user := entity.User{
		Mutable:  entity.NewMutable(entity.UserID(uuid.NewV7()), now),
		Username: "u" + uuid.NewV7().String()[24:],
		Role:     entity.UserRoleMember,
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
	if err := repo.Create(context.Background(), file); err != nil {
		t.Fatalf("create file: %v", err)
	}
	return file
}

func TestEchoAggregateLifecycle(t *testing.T) {
	f := newEchoFixture(t)
	ctx := context.Background()
	author := createUser(t, f.users)
	other := createUser(t, f.users)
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
	usage, err := f.tags.UsageCounts(ctx, &author.ID)
	if err != nil || usage[tag.ID] != 1 {
		t.Fatalf("author usage = %d, %v", usage[tag.ID], err)
	}

	// Private rows are visible only to their author.
	viewer := author.ID
	page, err := f.echoes.ListPage(ctx, echofeat.EchoFilter{ViewerID: &viewer, Limit: 10})
	if err != nil || len(page.Items) != 1 {
		t.Fatalf("author page = %+v, %v", page.Items, err)
	}
	page, err = f.echoes.ListPage(ctx, echofeat.EchoFilter{Limit: 10})
	if err != nil || len(page.Items) != 0 {
		t.Fatalf("anonymous page = %+v, %v", page.Items, err)
	}
	viewer = other.ID
	page, err = f.echoes.ListPage(ctx, echofeat.EchoFilter{ViewerID: &viewer, Limit: 10})
	if err != nil || len(page.Items) != 0 {
		t.Fatalf("other page = %+v, %v", page.Items, err)
	}

	echo.Content = "edited"
	echo.Attachments = nil
	echo.TagIDs = nil
	echo.Extension = nil
	if err := f.echoes.Update(ctx, echo, 1, now.Add(time.Second)); err != nil {
		t.Fatalf("update: %v", err)
	}
	if err := f.echoes.Update(ctx, echo, 1, now.Add(2*time.Second)); !errors.Is(err, entity.ErrConflict) {
		t.Fatalf("stale update = %v, want entity.ErrConflict", err)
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
		EchoID: echo.ID, Type: entity.ReactionHaha, UserID: &author.ID, CreatedAt: now,
	}
	for range 2 {
		if err := f.reactions.Create(ctx, reaction); err != nil {
			t.Fatalf("add reaction: %v", err)
		}
	}
	otherReaction := reaction
	otherReaction.UserID = &other.ID
	if err := f.reactions.Create(ctx, otherReaction); err != nil {
		t.Fatalf("add other reaction: %v", err)
	}
	counts, err := f.reactions.ListCounts(ctx, []entity.EchoID{echo.ID}, echofeat.Viewer{UserID: &author.ID})
	if err != nil {
		t.Fatalf("counts: %v", err)
	}
	if len(counts[echo.ID]) != 1 || counts[echo.ID][0].Count != 2 || !counts[echo.ID][0].Reacted {
		t.Fatalf("counts = %+v", counts[echo.ID])
	}

	// Replacement removed the tag link.
	usage, err = f.tags.UsageCounts(ctx, nil)
	if err != nil || usage[tag.ID] != 0 {
		t.Fatalf("anonymous usage = %d, %v", usage[tag.ID], err)
	}
	usage, err = f.tags.UsageCounts(ctx, &author.ID)
	if err != nil || usage[tag.ID] != 0 {
		t.Fatalf("author usage after replacement = %d, %v", usage[tag.ID], err)
	}

	if err := f.echoes.Delete(ctx, echo.ID, now); err != nil {
		t.Fatalf("delete: %v", err)
	}
	if _, err := f.echoes.Get(ctx, echo.ID); !errors.Is(err, entity.ErrNotFound) {
		t.Fatalf("get deleted = %v, want entity.ErrNotFound", err)
	}
}

func TestListPageFiltersByAuthorAndVisibility(t *testing.T) {
	f := newEchoFixture(t)
	ctx := context.Background()
	alice := createUser(t, f.users)
	bob := createUser(t, f.users)
	now := time.Now().UTC().Truncate(time.Microsecond)

	publicAlice := entity.NewEcho(entity.EchoID(uuid.NewV7()), alice.ID, now)
	publicAlice.Visibility = entity.VisibilityPublic
	publicAlice.Content = "alice public"
	privateAlice := entity.NewEcho(entity.EchoID(uuid.NewV7()), alice.ID, now.Add(time.Second))
	privateAlice.Visibility = entity.VisibilityPrivate
	privateAlice.Content = "alice private"
	bobEcho := entity.NewEcho(entity.EchoID(uuid.NewV7()), bob.ID, now.Add(2*time.Second))
	bobEcho.Visibility = entity.VisibilityPublic
	bobEcho.Content = "bob public"
	for _, echo := range []entity.Echo{publicAlice, privateAlice, bobEcho} {
		if err := f.echoes.Create(ctx, echo); err != nil {
			t.Fatalf("create echo %q: %v", echo.Content, err)
		}
	}

	page, err := f.echoes.ListPage(ctx, echofeat.EchoFilter{AuthorID: &alice.ID, Limit: 10})
	if err != nil {
		t.Fatalf("list by author: %v", err)
	}
	if len(page.Items) != 1 || page.Items[0].ID != publicAlice.ID {
		t.Fatalf("by author = %+v, want only the public alice echo", page.Items)
	}
}

func TestEchoVisibilityByViewer(t *testing.T) {
	f := newEchoFixture(t)
	ctx := context.Background()
	author := createUser(t, f.users)
	other := createUser(t, f.users)
	now := time.Now().UTC().Truncate(time.Microsecond)

	tag := entity.Tag{Mutable: entity.NewMutable(entity.TagID(uuid.NewV7()), now), Name: "Vis", Slug: "vis"}
	if err := f.tags.Create(ctx, tag); err != nil {
		t.Fatalf("create tag: %v", err)
	}
	for i, visibility := range []entity.Visibility{
		entity.VisibilityPublic, entity.VisibilityProtected, entity.VisibilityPrivate,
	} {
		echo := entity.NewEcho(entity.EchoID(uuid.NewV7()), author.ID, now.Add(time.Duration(i)*time.Second))
		echo.Visibility = visibility
		echo.Content = string(visibility)
		echo.TagIDs = []entity.TagID{tag.ID}
		if err := f.echoes.Create(ctx, echo); err != nil {
			t.Fatalf("create %s echo: %v", visibility, err)
		}
	}

	page := func(viewer *entity.UserID) int {
		t.Helper()
		page, err := f.echoes.ListPage(ctx, echofeat.EchoFilter{ViewerID: viewer, Limit: 10})
		if err != nil {
			t.Fatalf("page: %v", err)
		}
		return len(page.Items)
	}
	if got := page(nil); got != 1 {
		t.Fatalf("anonymous page = %d, want 1", got)
	}
	if got := page(&other.ID); got != 2 {
		t.Fatalf("authenticated page = %d, want 2", got)
	}
	if got := page(&author.ID); got != 3 {
		t.Fatalf("author page = %d, want 3", got)
	}

	usage, err := f.tags.UsageCounts(ctx, &other.ID)
	if err != nil || usage[tag.ID] != 2 {
		t.Fatalf("authenticated usage = %d, %v", usage[tag.ID], err)
	}
	usage, err = f.tags.UsageCounts(ctx, &author.ID)
	if err != nil || usage[tag.ID] != 3 {
		t.Fatalf("author usage = %d, %v", usage[tag.ID], err)
	}
}
