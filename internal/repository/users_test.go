package repository_test

import (
	"context"
	"errors"
	"testing"
	"time"
	"uuid"

	"github.com/lin-snow/ech0/internal/entity"
)

func newUser(t *testing.T, username string, role entity.UserRole, created time.Time) entity.User {
	t.Helper()
	return entity.User{
		Mutable:  entity.NewMutable(entity.UserID(uuid.NewV7()), created),
		Username: username,
		Email:    username + "@example.com",
		Role:     role,
		Status:   entity.UserStatusActive,
	}
}

func TestUsersListIsNewestFirst(t *testing.T) {
	repo := newTestStore(t).Users
	ctx := context.Background()
	base := time.Now().UTC().Truncate(time.Microsecond)
	first := newUser(t, "first", entity.UserRoleOwner, base)
	second := newUser(t, "second", entity.UserRoleAdmin, base.Add(time.Second))
	third := newUser(t, "third", entity.UserRoleMember, base.Add(2*time.Second))
	for _, user := range []entity.User{first, second, third} {
		if err := repo.Create(ctx, user); err != nil {
			t.Fatalf("create %s: %v", user.Username, err)
		}
	}

	page, err := repo.ListPage(ctx, nil, 2)
	if err != nil {
		t.Fatalf("list: %v", err)
	}
	if len(page.Items) != 2 || page.Items[0].ID != third.ID || page.Items[1].ID != second.ID {
		t.Fatalf("page = %v, want third, second", page.Items)
	}
	if page.Next == nil {
		t.Fatal("next page is nil")
	}

	page, err = repo.ListPage(ctx, page.Next, 2)
	if err != nil {
		t.Fatalf("list after: %v", err)
	}
	if len(page.Items) != 1 || page.Items[0].ID != first.ID {
		t.Fatalf("after = %v, want first", page.Items)
	}
}

func TestUsersNicknameRoundTrip(t *testing.T) {
	repo := newTestStore(t).Users
	ctx := context.Background()
	now := time.Now().UTC().Truncate(time.Microsecond)
	user := newUser(t, "alice", entity.UserRoleMember, now)
	user.Nickname = "Alice"
	if err := repo.Create(ctx, user); err != nil {
		t.Fatalf("create: %v", err)
	}

	got, err := repo.Get(ctx, user.ID)
	if err != nil {
		t.Fatalf("get: %v", err)
	}
	if got.Nickname != "Alice" {
		t.Fatalf("nickname = %q, want Alice", got.Nickname)
	}

	got.Nickname = "爱丽丝"
	updated, err := repo.UpdateProfile(ctx, got, got.Version, now)
	if err != nil {
		t.Fatalf("update profile: %v", err)
	}
	if updated.Nickname != "爱丽丝" {
		t.Fatalf("updated nickname = %q, want 爱丽丝", updated.Nickname)
	}
}

func TestPurgeUserRemovesContentAndTombstonesFiles(t *testing.T) {
	store := newTestStore(t)
	ctx := context.Background()
	now := time.Now().UTC().Truncate(time.Microsecond)
	owner := newUser(t, "owner", entity.UserRoleOwner, now)
	target := newUser(t, "target", entity.UserRoleMember, now.Add(time.Second))
	other := newUser(t, "other", entity.UserRoleMember, now.Add(2*time.Second))
	for _, user := range []entity.User{owner, target, other} {
		if err := store.Users.Create(ctx, user); err != nil {
			t.Fatalf("create %s: %v", user.Username, err)
		}
	}

	attached := newFile(t, "local/purge/attached.bin")
	attached.UploaderID = target.ID
	if err := store.Files.Create(ctx, attached); err != nil {
		t.Fatalf("create attached file: %v", err)
	}
	foreign := newFile(t, "local/purge/foreign.bin")
	foreign.UploaderID = other.ID
	if err := store.Files.Create(ctx, foreign); err != nil {
		t.Fatalf("create foreign file: %v", err)
	}
	otherEchoFile := newFile(t, "local/purge/other-echo.bin")
	otherEchoFile.UploaderID = target.ID
	if err := store.Files.Create(ctx, otherEchoFile); err != nil {
		t.Fatalf("create file for another user's echo: %v", err)
	}
	systemFile := newFile(t, "local/purge/system.bin")
	systemFile.UploaderID = target.ID
	if err := store.Files.Create(ctx, systemFile); err != nil {
		t.Fatalf("create system file: %v", err)
	}
	if err := store.Files.ClaimPublicOwner(ctx, systemFile.ID, entity.FileOwnerSystem, "logo", now); err != nil {
		t.Fatalf("claim system file: %v", err)
	}
	unbound := newFile(t, "local/purge/unbound.bin")
	unbound.UploaderID = target.ID
	if err := store.Files.Create(ctx, unbound); err != nil {
		t.Fatalf("create unbound file: %v", err)
	}
	avatar := newFile(t, "local/purge/avatar.png")
	avatar.UploaderID = target.ID
	if err := store.Files.Create(ctx, avatar); err != nil {
		t.Fatalf("create avatar file: %v", err)
	}
	target.AvatarFileID = &avatar.ID
	if _, err := store.Users.UpdateProfile(ctx, target, target.Version, now); err != nil {
		t.Fatalf("claim avatar: %v", err)
	}

	echo := entity.NewEcho(entity.EchoID(uuid.NewV7()), target.ID, now)
	echo.Content = "owned"
	echo.Attachments = []entity.Attachment{
		{FileID: attached.ID, Position: 0},
		{FileID: foreign.ID, Position: 1},
	}
	if err := store.Echoes.Create(ctx, echo); err != nil {
		t.Fatalf("create echo: %v", err)
	}
	otherEcho := newTestEcho(t, store, other)
	if err := store.Echoes.PutAttachment(ctx, otherEcho.ID, otherEchoFile.ID, 0, 0, now); err != nil {
		t.Fatalf("attach file to another user's echo: %v", err)
	}
	comment := entity.NewComment(entity.NewCommentID(), otherEcho.ID, now)
	comment.AuthorID = &target.ID
	comment.AuthorName = "Target"
	comment.Content = "a reply"
	comment.Status = entity.CommentStatusApproved
	comment.Source = entity.CommentSourceMember
	if err := store.Comments.Create(ctx, comment); err != nil {
		t.Fatalf("create comment: %v", err)
	}
	// A comment the user had already deleted still holds author_id, so purge
	// must scrub it too or the user row's RESTRICT FK blocks deletion.
	deletedComment := entity.NewComment(entity.NewCommentID(), otherEcho.ID, now)
	deletedComment.AuthorID = &target.ID
	deletedComment.AuthorName = "Target"
	deletedComment.Content = "already gone"
	deletedComment.Status = entity.CommentStatusApproved
	deletedComment.Source = entity.CommentSourceMember
	if err := store.Comments.Create(ctx, deletedComment); err != nil {
		t.Fatalf("create deleted comment: %v", err)
	}
	if err := store.Comments.SoftDelete(ctx, deletedComment.ID, now); err != nil {
		t.Fatalf("soft delete comment: %v", err)
	}

	if err := store.Users.Purge(ctx, target.ID, now, now.Add(24*time.Hour)); err != nil {
		t.Fatalf("purge: %v", err)
	}

	if _, err := store.Users.Get(ctx, target.ID); !errors.Is(err, entity.ErrNotFound) {
		t.Fatalf("purged user Get = %v, want ErrNotFound", err)
	}
	if _, err := store.Echoes.Get(ctx, echo.ID); !errors.Is(err, entity.ErrNotFound) {
		t.Fatalf("owned echo Get = %v, want ErrNotFound", err)
	}
	if _, err := store.Echoes.Get(ctx, otherEcho.ID); err != nil {
		t.Fatalf("other user's echo was removed: %v", err)
	}

	for _, file := range []entity.File{attached, avatar, unbound} {
		got, err := store.Files.Get(ctx, file.ID)
		if err != nil {
			t.Fatalf("get file %s: %v", file.ID, err)
		}
		if got.Status() != entity.StatusDeleting || got.PurgeAt == nil {
			t.Fatalf("file %s status = %v, want deleting with purge_at", file.ID, got.Status())
		}
		if got.UploaderID != (entity.UserID{}) {
			t.Fatalf("file %s uploader = %s, want cleared", file.ID, got.UploaderID.String())
		}
	}

	// A file uploaded by someone else but attached to the purged user's Echo
	// is part of that Echo's content, so it is tombstoned too.
	gotForeign, err := store.Files.Get(ctx, foreign.ID)
	if err != nil {
		t.Fatalf("get foreign file: %v", err)
	}
	if gotForeign.Status() != entity.StatusDeleting {
		t.Fatalf("foreign file status = %v, want deleting", gotForeign.Status())
	}
	if gotForeign.UploaderID != other.ID {
		t.Fatalf("foreign file uploader = %s, want %s", gotForeign.UploaderID.String(), other.ID.String())
	}

	// The purged user's upload that belongs to another user's Echo survives:
	// only the ownership link is erased.
	gotOtherEchoFile, err := store.Files.Get(ctx, otherEchoFile.ID)
	if err != nil {
		t.Fatalf("get other-echo file: %v", err)
	}
	if gotOtherEchoFile.Status() != entity.StatusActive || gotOtherEchoFile.UploaderID != (entity.UserID{}) {
		t.Fatalf("other-echo file = status %v uploader %s, want active and cleared", gotOtherEchoFile.Status(), gotOtherEchoFile.UploaderID.String())
	}

	// A system asset uploaded by the purged user is never tombstoned; only the
	// uploader link is cleared.
	gotSystem, err := store.Files.Get(ctx, systemFile.ID)
	if err != nil {
		t.Fatalf("get system file: %v", err)
	}
	if gotSystem.Status() != entity.StatusActive || gotSystem.UploaderID != (entity.UserID{}) {
		t.Fatalf("system file = status %v uploader %s, want active and cleared", gotSystem.Status(), gotSystem.UploaderID.String())
	}

	gotComment, err := store.Comments.Get(ctx, comment.ID)
	if err != nil {
		t.Fatalf("get comment: %v", err)
	}
	if gotComment.AuthorID != nil || gotComment.AuthorName != "" || gotComment.Content != "" {
		t.Fatalf("comment identity/content was not scrubbed: %+v", gotComment)
	}
	if !gotComment.Deleted() || gotComment.Pinned {
		t.Fatalf("comment tombstone = %+v", gotComment)
	}
	gotDeleted, err := store.Comments.Get(ctx, deletedComment.ID)
	if err != nil {
		t.Fatalf("get deleted comment: %v", err)
	}
	if gotDeleted.AuthorID != nil || gotDeleted.AuthorName != "" || gotDeleted.Content != "" {
		t.Fatalf("deleted comment identity/content was not scrubbed: %+v", gotDeleted)
	}
}

func TestTransferOwnerChecksBothVersions(t *testing.T) {
	repo := newTestStore(t).Users
	ctx := context.Background()
	now := time.Now().UTC().Truncate(time.Microsecond)
	owner := newUser(t, "owner", entity.UserRoleOwner, now)
	admin := newUser(t, "admin", entity.UserRoleAdmin, now.Add(time.Second))
	for _, user := range []entity.User{owner, admin} {
		if err := repo.Create(ctx, user); err != nil {
			t.Fatalf("create %s: %v", user.Username, err)
		}
	}

	if _, _, err := repo.TransferOwner(ctx, owner.ID, admin.ID, owner.Version, admin.Version+1, now); !errors.Is(err, entity.ErrConflict) {
		t.Fatalf("stale target version error = %v, want entity.ErrConflict", err)
	}
	got, err := repo.Get(ctx, owner.ID)
	if err != nil {
		t.Fatalf("get owner: %v", err)
	}
	if got.Role != entity.UserRoleOwner {
		t.Fatalf("owner role after conflict = %q, want owner", got.Role)
	}

	from, to, err := repo.TransferOwner(ctx, owner.ID, admin.ID, owner.Version, admin.Version, now)
	if err != nil {
		t.Fatalf("transfer: %v", err)
	}
	if from.Role != entity.UserRoleAdmin || to.Role != entity.UserRoleOwner {
		t.Fatalf("roles after transfer = %q, %q", from.Role, to.Role)
	}
}
