package service_test

import (
	"context"
	"errors"
	"path/filepath"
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
)

type echoServiceFixture struct {
	svc       *service.EchoService
	users     *repository.Users
	files     *repository.Files
	echoes    *repository.Echoes
	tags      *repository.Tags
	reactions *repository.Reactions
}

func newEchoServiceFixture(t *testing.T) echoServiceFixture {
	t.Helper()
	database, err := db.Open(context.Background(), db.Config{Path: filepath.Join(t.TempDir(), "echo.db")})
	if err != nil {
		t.Fatalf("db: %v", err)
	}
	t.Cleanup(func() { _ = database.Close() })

	users := repository.NewUsers(database.DB())
	files := repository.NewFiles(database.DB())
	echoes := repository.NewEchoes(database.DB())
	tags := repository.NewTags(database.DB())
	reactions := repository.NewReactions(database.DB())
	return echoServiceFixture{
		svc:       service.NewEchoService(echoes, tags, reactions, files, users, nil),
		users:     users,
		files:     files,
		echoes:    echoes,
		tags:      tags,
		reactions: reactions,
	}
}

func (f echoServiceFixture) user(t *testing.T, role entity.UserRole) entity.User {
	t.Helper()
	now := time.Now().UTC().Truncate(time.Microsecond)
	user := entity.User{
		Mutable:  entity.NewMutable(entity.UserID(uuid.NewV7()), now),
		Username: "u" + uuid.NewV7().String()[24:],
		Role:     role,
		Status:   entity.UserStatusActive,
	}
	if err := f.users.Create(context.Background(), user); err != nil {
		t.Fatalf("create user: %v", err)
	}
	return user
}

func actorFor(user entity.User) authz.Actor {
	return authz.NewActor(authn.NewIdentity(
		user.ID, authn.KindSession, user.Role, user.Status, "web", entity.CredentialID{}, nil,
	))
}

func (f echoServiceFixture) file(t *testing.T, owner entity.UserID, mime string) entity.File {
	t.Helper()
	now := time.Now().UTC().Truncate(time.Microsecond)
	file := entity.NewFile(entity.FileID(uuid.NewV7()), now)
	file.Kind = entity.FileKindManaged
	file.UploaderID = owner
	file.Name = "a.bin"
	file.MIMEType = mime
	file.Size = 1
	file.StorageID = "local"
	file.StorageKey = "local/" + uuid.NewV7().String()
	if err := f.files.Insert(context.Background(), file); err != nil {
		t.Fatalf("create file: %v", err)
	}
	return file
}

func TestEchoCreateHydratesReferences(t *testing.T) {
	f := newEchoServiceFixture(t)
	author := f.user(t, entity.UserRoleMember)
	actor := actorFor(author)
	file := f.file(t, author.ID, "image/png")

	tag, err := f.svc.CreateTag(context.Background(), actor, "#Go")
	if err != nil {
		t.Fatalf("create tag: %v", err)
	}

	view, err := f.svc.Create(context.Background(), actor, service.EchoInput{
		Content:    "  hello  ",
		Visibility: string(entity.VisibilityPublic),
		Attachments: []service.EchoAttachmentInput{
			{FileID: file.ID.Format(), Position: 0},
		},
		TagIDs: []string{tag.Tag.ID.Format()},
		Extension: &service.EchoExtensionInput{
			Type:    string(entity.ExtensionMusic),
			Payload: map[string]any{"url": "https://example.com/a"},
		},
	})
	if err != nil {
		t.Fatalf("create echo: %v", err)
	}
	if view.Echo.Content != "hello" || view.Username != author.Username {
		t.Fatalf("view = %+v", view)
	}
	if len(view.Files) != 1 || len(view.Tags) != 1 || view.Tags[0].UsageCount != 1 {
		t.Fatalf("references = %+v", view)
	}
	if view.Echo.Extension == nil || view.Echo.Extension.Type != entity.ExtensionMusic {
		t.Fatalf("extension = %+v", view.Echo.Extension)
	}

	// The attachment file is finalized by its owner, so the link is legal.
	if _, err := f.svc.Create(context.Background(), actor, service.EchoInput{Content: "   "}); err == nil {
		t.Fatal("blank echo was accepted")
	}
	if _, err := f.svc.Create(context.Background(), actor, service.EchoInput{
		Attachments: []service.EchoAttachmentInput{{FileID: "file_missing", Position: 0}},
	}); err == nil {
		t.Fatal("unknown file was accepted")
	}
}

func TestEchoListRespectsVisibilityAndPageSize(t *testing.T) {
	f := newEchoServiceFixture(t)
	author := f.user(t, entity.UserRoleMember)
	other := f.user(t, entity.UserRoleMember)
	actor := actorFor(author)
	otherActor := actorFor(other)

	public, err := f.svc.Create(context.Background(), actor, service.EchoInput{Content: "public"})
	if err != nil {
		t.Fatalf("create public: %v", err)
	}
	private, err := f.svc.Create(context.Background(), actor, service.EchoInput{
		Content: "private", Visibility: string(entity.VisibilityPrivate),
	})
	if err != nil {
		t.Fatalf("create private: %v", err)
	}

	page, err := f.svc.List(context.Background(), authz.Anonymous, service.EchoListInput{PageSize: 10})
	if err != nil {
		t.Fatalf("anonymous list: %v", err)
	}
	if len(page.Items) != 1 || page.Items[0].Echo.ID != public.Echo.ID {
		t.Fatalf("anonymous items = %+v", page.Items)
	}

	page, err = f.svc.List(context.Background(), otherActor, service.EchoListInput{PageSize: 10})
	if err != nil || len(page.Items) != 1 || page.Items[0].Echo.ID != public.Echo.ID {
		t.Fatalf("other items = %+v, %v", page.Items, err)
	}

	page, err = f.svc.List(context.Background(), actor, service.EchoListInput{PageSize: 1})
	if err != nil || len(page.Items) != 1 || page.NextPageToken == "" {
		t.Fatalf("author first page = %+v, %v", page, err)
	}
	page, err = f.svc.List(context.Background(), actor, service.EchoListInput{PageSize: 10, Mine: true})
	if err != nil || len(page.Items) != 2 {
		t.Fatalf("mine = %+v, %v", page.Items, err)
	}
	if page.Items[0].Echo.ID != private.Echo.ID && page.Items[1].Echo.ID != private.Echo.ID {
		t.Fatalf("mine lacks private echo: %+v", page.Items)
	}

	if _, err := f.svc.List(context.Background(), authz.Anonymous, service.EchoListInput{Mine: true}); err == nil {
		t.Fatal("anonymous mine was accepted")
	}
}

func TestEchoUpdateReplacesAndChecksVersion(t *testing.T) {
	f := newEchoServiceFixture(t)
	author := f.user(t, entity.UserRoleMember)
	actor := actorFor(author)
	file := f.file(t, author.ID, "image/png")
	tag, err := f.svc.CreateTag(context.Background(), actor, "Go")
	if err != nil {
		t.Fatalf("tag: %v", err)
	}
	created, err := f.svc.Create(context.Background(), actor, service.EchoInput{
		Content:     "first",
		Attachments: []service.EchoAttachmentInput{{FileID: file.ID.Format()}},
		TagIDs:      []string{tag.Tag.ID.Format()},
	})
	if err != nil {
		t.Fatalf("create: %v", err)
	}
	version := created.Echo.Version
	updated, err := f.svc.Update(context.Background(), actor, created.Echo.ID.Format(), service.EchoInput{
		Content: "second",
	}, &version)
	if err != nil {
		t.Fatalf("update: %v", err)
	}
	if updated.Echo.Content != "second" || updated.Echo.Version != 2 {
		t.Fatalf("updated = %+v", updated.Echo)
	}
	if len(updated.Files) != 0 || len(updated.Tags) != 0 || updated.Echo.Extension != nil {
		t.Fatalf("replacement kept links: %+v", updated)
	}

	_, err = f.svc.Update(context.Background(), actor, created.Echo.ID.Format(), service.EchoInput{
		Content: "stale",
	}, &version)
	var apiErr *apierror.Error
	if !errors.As(err, &apiErr) || apiErr.Reason() != apierror.ReasonConflict {
		t.Fatalf("stale update = %v, want conflict", err)
	}
}

func TestEchoDeleteUsesDeletePolicy(t *testing.T) {
	f := newEchoServiceFixture(t)
	author := f.user(t, entity.UserRoleMember)
	admin := f.user(t, entity.UserRoleAdmin)
	authorActor := actorFor(author)
	adminActor := actorFor(admin)

	public, err := f.svc.Create(context.Background(), authorActor, service.EchoInput{Content: "public"})
	if err != nil {
		t.Fatalf("create public: %v", err)
	}
	if err := f.svc.Delete(context.Background(), adminActor, public.Echo.ID.Format()); err != nil {
		t.Fatalf("admin delete public: %v", err)
	}

	private, err := f.svc.Create(context.Background(), authorActor, service.EchoInput{
		Content: "private", Visibility: string(entity.VisibilityPrivate),
	})
	if err != nil {
		t.Fatalf("create private: %v", err)
	}
	if err := f.svc.Delete(context.Background(), adminActor, private.Echo.ID.Format()); err == nil {
		t.Fatal("admin deleted a private echo")
	}
	if err := f.svc.Delete(context.Background(), authorActor, private.Echo.ID.Format()); err != nil {
		t.Fatalf("author delete private: %v", err)
	}
}

func TestEchoReactionsAreIdempotentPerViewer(t *testing.T) {
	f := newEchoServiceFixture(t)
	author := f.user(t, entity.UserRoleMember)
	other := f.user(t, entity.UserRoleMember)
	authorActor := actorFor(author)
	otherActor := actorFor(other)
	echo, err := f.svc.Create(context.Background(), authorActor, service.EchoInput{Content: "react"})
	if err != nil {
		t.Fatalf("create: %v", err)
	}

	for range 2 {
		counts, err := f.svc.AddReaction(context.Background(), authorActor, echo.Echo.ID.Format(), string(entity.ReactionHeart))
		if err != nil {
			t.Fatalf("add: %v", err)
		}
		if len(counts) != 1 || counts[0].Count != 1 || !counts[0].Reacted {
			t.Fatalf("counts = %+v", counts)
		}
	}
	counts, err := f.svc.AddReaction(context.Background(), otherActor, echo.Echo.ID.Format(), string(entity.ReactionHeart))
	if err != nil {
		t.Fatalf("add other: %v", err)
	}
	if counts[0].Count != 2 {
		t.Fatalf("count after second user = %+v", counts)
	}
	counts, err = f.svc.RemoveReaction(context.Background(), authorActor, echo.Echo.ID.Format(), string(entity.ReactionHeart))
	if err != nil {
		t.Fatalf("remove: %v", err)
	}
	if counts[0].Count != 1 || counts[0].Reacted {
		t.Fatalf("count after remove = %+v", counts)
	}
	if _, err := f.svc.AddReaction(context.Background(), authorActor, echo.Echo.ID.Format(), "nope"); err == nil {
		t.Fatal("unknown reaction was accepted")
	}
}

func TestCreateTagReusesNamesAndResolvesSlugCollisions(t *testing.T) {
	f := newEchoServiceFixture(t)
	author := f.user(t, entity.UserRoleMember)
	actor := actorFor(author)

	first, err := f.svc.CreateTag(context.Background(), actor, "Go")
	if err != nil {
		t.Fatalf("first: %v", err)
	}
	again, err := f.svc.CreateTag(context.Background(), actor, "#Go")
	if err != nil {
		t.Fatalf("again: %v", err)
	}
	if again.Tag.ID != first.Tag.ID || again.Tag.Name != "Go" {
		t.Fatalf("reuse = %+v, first = %+v", again.Tag, first.Tag)
	}
	second, err := f.svc.CreateTag(context.Background(), actor, "Go!")
	if err != nil {
		t.Fatalf("second: %v", err)
	}
	if second.Tag.Slug == first.Tag.Slug {
		t.Fatalf("slug collision: %q", second.Tag.Slug)
	}
}
