package service_test

import (
	"context"
	"errors"
	"path/filepath"
	"testing"
	"time"
	"uuid"

	"github.com/lin-snow/ech0/internal/authz"
	"github.com/lin-snow/ech0/internal/db"
	"github.com/lin-snow/ech0/internal/entity"
	"github.com/lin-snow/ech0/internal/repository"
	"github.com/lin-snow/ech0/internal/service"
	"github.com/lin-snow/ech0/internal/setting"
)

type commentFixture struct {
	svc      *service.CommentService
	comments *repository.Comments
	echoes   *repository.Echoes
	users    *repository.Users
}

type fixedSettings struct{ store *setting.Store }

func (f fixedSettings) Snapshot() *setting.Snapshot { return f.store.Snapshot() }

func newCommentFixture(t *testing.T) commentFixture {
	t.Helper()
	database, err := db.Open(context.Background(), db.Config{Path: filepath.Join(t.TempDir(), "comment.db")})
	if err != nil {
		t.Fatalf("db: %v", err)
	}
	t.Cleanup(func() { _ = database.Close() })

	users := repository.NewUsers(database.DB())
	echoes := repository.NewEchoes(database.DB())
	comments := repository.NewComments(database.DB())
	store := setting.NewStore()
	store.Publish(setting.Entry{
		Key:      setting.KeyComment,
		Revision: 1,
		Value: setting.Comment{
			Enabled:         true,
			RequireApproval: true,
		},
	})
	return commentFixture{
		svc:      service.NewCommentService(comments, echoes, users, fixedSettings{store: store}, nil, nil, nil, "test-secret"),
		comments: comments,
		echoes:   echoes,
		users:    users,
	}
}

func (f commentFixture) user(t *testing.T, role entity.UserRole) entity.User {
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

func (f commentFixture) echo(t *testing.T, author entity.User, visibility entity.Visibility) entity.Echo {
	t.Helper()
	now := time.Now().UTC().Truncate(time.Microsecond)
	echo := entity.NewEcho(entity.EchoID(uuid.NewV7()), author.ID, now)
	echo.Content = "post"
	echo.Visibility = visibility
	if err := f.echoes.Create(context.Background(), echo); err != nil {
		t.Fatalf("create echo: %v", err)
	}
	return echo
}

func TestCommentGuestFlowAndTombstone(t *testing.T) {
	f := newCommentFixture(t)
	author := f.user(t, entity.UserRoleOwner)
	admin := f.user(t, entity.UserRoleAdmin)
	echo := f.echo(t, author, entity.VisibilityPublic)

	form, err := f.svc.Form(context.Background(), authz.Actor{}, echo.ID.Format(), "203.0.113.10")
	if err != nil {
		t.Fatalf("form: %v", err)
	}
	if !form.Enabled || !form.RequireApproval || form.FormToken == "" {
		t.Fatalf("form = %+v", form)
	}

	// A form token is only valid after the minimum dwell time.
	time.Sleep(2100 * time.Millisecond)
	comment, err := f.svc.Create(context.Background(), authz.Actor{}, service.CommentCreateInput{
		EchoID:      echo.ID.Format(),
		AuthorName:  "guest",
		AuthorEmail: "guest@example.com",
		Content:     "first",
		FormToken:   form.FormToken,
		ClientIP:    "203.0.113.10",
	})
	if err != nil {
		t.Fatalf("create guest comment: %v", err)
	}
	if comment.Status != entity.CommentStatusPending || comment.Public() {
		t.Fatalf("guest comment = %+v", comment)
	}

	thread, err := f.svc.ListEcho(context.Background(), authz.Actor{}, echo.ID.Format())
	if err != nil {
		t.Fatalf("list pending: %v", err)
	}
	if len(thread) != 0 {
		t.Fatalf("pending comment leaked: %+v", thread)
	}

	if _, err := f.svc.UpdateStatus(context.Background(), actorFor(admin), comment.ID.Format(), "approved", nil); err != nil {
		t.Fatalf("approve: %v", err)
	}
	thread, err = f.svc.ListEcho(context.Background(), authz.Actor{}, echo.ID.Format())
	if err != nil {
		t.Fatalf("list approved: %v", err)
	}
	if len(thread) != 1 || thread[0].Content != "first" {
		t.Fatalf("approved thread = %+v", thread)
	}

	parentID := comment.ID
	now := time.Now().UTC().Truncate(time.Microsecond)
	reply := entity.NewComment(entity.CommentID(uuid.NewV7()), echo.ID, now)
	reply.ParentID = &parentID
	reply.AuthorName = "reply"
	reply.AuthorEmail = "reply@example.com"
	reply.Content = "second"
	reply.Status = entity.CommentStatusApproved
	if err := f.comments.Create(context.Background(), reply); err != nil {
		t.Fatalf("create reply: %v", err)
	}

	if _, err := f.svc.UpdateStatus(context.Background(), actorFor(admin), comment.ID.Format(), "rejected", nil); err != nil {
		t.Fatalf("reject parent: %v", err)
	}
	thread, err = f.svc.ListEcho(context.Background(), authz.Actor{}, echo.ID.Format())
	if err != nil {
		t.Fatalf("list tombstone: %v", err)
	}
	if len(thread) != 2 {
		t.Fatalf("thread = %+v", thread)
	}
	if !thread[0].Deleted() || thread[0].Content != "" || thread[1].Content != "second" {
		t.Fatalf("tombstone = %+v", thread)
	}
}

func TestCommentMemberDeleteAndPrivateEcho(t *testing.T) {
	f := newCommentFixture(t)
	author := f.user(t, entity.UserRoleOwner)
	member := f.user(t, entity.UserRoleMember)
	other := f.user(t, entity.UserRoleMember)
	echo := f.echo(t, author, entity.VisibilityPublic)

	now := time.Now().UTC().Truncate(time.Microsecond)
	comment := entity.NewComment(entity.CommentID(uuid.NewV7()), echo.ID, now)
	comment.AuthorID = &member.ID
	comment.AuthorName = member.Username
	comment.Source = entity.CommentSourceMember
	comment.Status = entity.CommentStatusApproved
	comment.Content = "mine"
	if err := f.comments.Create(context.Background(), comment); err != nil {
		t.Fatalf("create member comment: %v", err)
	}

	if err := f.svc.Delete(context.Background(), actorFor(other), comment.ID.Format()); !errors.Is(err, authz.ErrNotFound) {
		t.Fatalf("other member delete = %v", err)
	}
	if err := f.svc.Delete(context.Background(), actorFor(member), comment.ID.Format()); err != nil {
		t.Fatalf("self delete: %v", err)
	}
	deleted, err := f.comments.Get(context.Background(), comment.ID)
	if err != nil || !deleted.Deleted() {
		t.Fatalf("deleted row = %+v, %v", deleted, err)
	}

	private := f.echo(t, author, entity.VisibilityPrivate)
	if _, err := f.svc.ListEcho(context.Background(), actorFor(member), private.ID.Format()); !errors.Is(err, authz.ErrNotFound) {
		t.Fatalf("private echo read = %v", err)
	}
	if _, err := f.svc.ListEcho(context.Background(), actorFor(author), private.ID.Format()); err != nil {
		t.Fatalf("author private echo read = %v", err)
	}
}
