package service_test

import (
	"context"
	"errors"
	"io"
	"path/filepath"
	"strings"
	"testing"
	"time"
	"uuid"

	"github.com/lin-snow/ech0/internal/apierror"
	"github.com/lin-snow/ech0/internal/authz"
	"github.com/lin-snow/ech0/internal/db"
	"github.com/lin-snow/ech0/internal/entity"
	"github.com/lin-snow/ech0/internal/repository"
	"github.com/lin-snow/ech0/internal/service"
	"github.com/lin-snow/ech0/internal/storage"
	"github.com/lin-snow/ech0/internal/storage/provider/mem"
)

type attachmentFixture struct {
	users    *repository.Users
	files    *repository.Files
	echoes   *repository.Echoes
	filesSvc *service.FileService
	echoSvc  *service.EchoService
}

func newAttachmentFixture(t *testing.T) attachmentFixture {
	t.Helper()
	database, err := db.Open(context.Background(), db.Config{Path: filepath.Join(t.TempDir(), "attachment.db")})
	if err != nil {
		t.Fatalf("db: %v", err)
	}
	t.Cleanup(func() { _ = database.Close() })

	stg, err := storage.New(mem.New("mem"))
	if err != nil {
		t.Fatalf("storage: %v", err)
	}
	users := repository.NewUsers(database.DB())
	files := repository.NewFiles(database.DB())
	echoes := repository.NewEchoes(database.DB())
	tags := repository.NewTags(database.DB())
	reactions := repository.NewReactions(database.DB())
	return attachmentFixture{
		users:    users,
		files:    files,
		echoes:   echoes,
		filesSvc: service.NewFileService(stg, files, echoes, 1<<30),
		echoSvc:  service.NewEchoService(echoes, tags, reactions, files, users, nil),
	}
}

func (f attachmentFixture) user(t *testing.T, role entity.UserRole) entity.User {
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

func (f attachmentFixture) upload(t *testing.T, user entity.User, body string) entity.File {
	t.Helper()
	file, err := f.filesSvc.Upload(context.Background(), actorFor(user), service.UploadInput{
		StorageID: "mem",
		Name:      "a.png",
		Size:      int64(len(body)),
		Body:      strings.NewReader(body),
	})
	if err != nil {
		t.Fatalf("upload: %v", err)
	}
	return file
}

func (f attachmentFixture) echo(t *testing.T, user entity.User, visibility entity.Visibility, file entity.File) service.EchoView {
	t.Helper()
	view, err := f.echoSvc.Create(context.Background(), actorFor(user), service.EchoInput{
		Content:    "post",
		Visibility: string(visibility),
		Attachments: []service.EchoAttachmentInput{
			{FileID: file.ID.Format(), Position: 0},
		},
	})
	if err != nil {
		t.Fatalf("create echo: %v", err)
	}
	return view
}

func readAll(t *testing.T, obj *storage.Object) string {
	t.Helper()
	defer func() { _ = obj.Body.Close() }()
	body, err := io.ReadAll(obj.Body)
	if err != nil {
		t.Fatalf("read: %v", err)
	}
	return string(body)
}

func TestAttachmentContentFollowsEcho(t *testing.T) {
	f := newAttachmentFixture(t)
	author := f.user(t, entity.UserRoleMember)
	actor := actorFor(author)
	ctx := context.Background()

	publicFile := f.upload(t, author, "public")
	public := f.echo(t, author, entity.VisibilityPublic, publicFile)
	if _, obj, err := f.filesSvc.Content(ctx, authz.Anonymous, publicFile.ID, nil); err != nil {
		t.Fatalf("anonymous public content: %v", err)
	} else if got := readAll(t, obj); got != "public" {
		t.Fatalf("public body = %q", got)
	}

	privateFile := f.upload(t, author, "private")
	f.echo(t, author, entity.VisibilityPrivate, privateFile)
	if _, _, err := f.filesSvc.Content(ctx, authz.Anonymous, privateFile.ID, nil); !errors.Is(err, authz.ErrNotFound) {
		t.Fatalf("anonymous private err = %v, want not found", err)
	}
	if _, obj, err := f.filesSvc.Content(ctx, actor, privateFile.ID, nil); err != nil {
		t.Fatalf("author private content: %v", err)
	} else if got := readAll(t, obj); got != "private" {
		t.Fatalf("private body = %q", got)
	}

	unbound := f.upload(t, author, "unbound")
	if _, _, err := f.filesSvc.Content(ctx, authz.Anonymous, unbound.ID, nil); !errors.Is(err, authz.ErrNotFound) {
		t.Fatalf("anonymous unbound err = %v, want not found", err)
	}
	if _, obj, err := f.filesSvc.Content(ctx, actor, unbound.ID, nil); err != nil {
		t.Fatalf("uploader unbound content: %v", err)
	} else if got := readAll(t, obj); got != "unbound" {
		t.Fatalf("unbound body = %q", got)
	}

	// A public post must not make its private attachment directly readable
	// before it is linked; linking is the only publication edge.
	_ = public
}

func TestEchoAttachmentPutAndDelete(t *testing.T) {
	f := newAttachmentFixture(t)
	author := f.user(t, entity.UserRoleMember)
	other := f.user(t, entity.UserRoleMember)
	ctx := context.Background()
	actor := actorFor(author)

	first := f.upload(t, author, "one")
	second := f.upload(t, author, "two")
	view := f.echo(t, author, entity.VisibilityPublic, first)
	if owner, err := f.files.Owner(ctx, first.ID); err != nil || owner.Kind != entity.FileOwnerEcho {
		t.Fatalf("first owner = %+v, err = %v", owner, err)
	}
	if err := f.filesSvc.Delete(ctx, actor, first.ID); err == nil {
		t.Fatal("attached file was deletable")
	}

	view, err := f.echoSvc.PutAttachment(ctx, actor, view.Echo.ID.Format(), second.ID.Format(), 1, nil)
	if err != nil {
		t.Fatalf("put attachment: %v", err)
	}
	if view.Echo.Version != 2 || len(view.Files) != 2 {
		t.Fatalf("after put: version=%d files=%d", view.Echo.Version, len(view.Files))
	}
	if owner, err := f.files.Owner(ctx, second.ID); err != nil || owner.Kind != entity.FileOwnerEcho || owner.OwnerID != view.Echo.ID.String() {
		t.Fatalf("second owner = %+v, err = %v", owner, err)
	}

	view, err = f.echoSvc.DeleteAttachment(ctx, actor, view.Echo.ID.Format(), first.ID.Format(), nil)
	if err != nil {
		t.Fatalf("delete attachment: %v", err)
	}
	if view.Echo.Version != 3 || len(view.Files) != 1 {
		t.Fatalf("after delete: version=%d files=%d", view.Echo.Version, len(view.Files))
	}
	if owner, err := f.files.Owner(ctx, first.ID); err != nil || owner.Kind != entity.FileOwnerUpload {
		t.Fatalf("released owner = %+v, err = %v", owner, err)
	}

	foreign := f.upload(t, other, "foreign")
	if _, err := f.echoSvc.PutAttachment(ctx, actorFor(other), view.Echo.ID.Format(), foreign.ID.Format(), 0, nil); !errors.Is(err, authz.ErrNotFound) {
		t.Fatalf("foreign put err = %v, want not found", err)
	}
	if _, err := f.echoSvc.PutAttachment(ctx, actor, view.Echo.ID.Format(), foreign.ID.Format(), 0, nil); !isAPIReason(err, "PERMISSION_DENIED") {
		t.Fatalf("other file err = %v, want permission denied", err)
	}
}

func isAPIReason(err error, want string) bool {
	var apiErr *apierror.Error
	return errors.As(err, &apiErr) && string(apiErr.Reason()) == want
}
