package echo

import (
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/lin-snow/ech0/internal/entity"
)

func TestToProtoEchoAttachmentAlt(t *testing.T) {
	fileID := entity.FileID(uuid.MustParse("00000000-0000-7000-8000-000000000010"))
	view := EchoView{
		Echo: entity.NewEcho(
			entity.EchoID(uuid.MustParse("00000000-0000-7000-8000-000000000001")),
			entity.UserID(uuid.MustParse("00000000-0000-7000-8000-000000000002")),
			time.Unix(0, 0).UTC(),
		),
		Attachments: []EchoAttachmentView{{
			File: entity.File{ID: fileID, Name: "photo.png", Alt: "a cat on a desk"},
		}},
	}

	out, err := toProtoEcho(view)
	if err != nil {
		t.Fatalf("toProtoEcho: %v", err)
	}
	attachments := out.GetAttachments()
	if len(attachments) != 1 {
		t.Fatalf("attachments = %d, want 1", len(attachments))
	}
	if got := attachments[0].GetFile().GetAlt(); got != "a cat on a desk" {
		t.Fatalf("attachment alt = %q, want %q", got, "a cat on a desk")
	}
}

func TestToProtoEchoAuthorAvatar(t *testing.T) {
	avatar := entity.FileID(uuid.MustParse("00000000-0000-7000-8000-000000000009"))
	view := EchoView{
		Echo: entity.NewEcho(
			entity.EchoID(uuid.MustParse("00000000-0000-7000-8000-000000000001")),
			entity.UserID(uuid.MustParse("00000000-0000-7000-8000-000000000002")),
			time.Unix(0, 0).UTC(),
		),
		Username: "ada",
	}

	t.Run("with avatar", func(t *testing.T) {
		view.AvatarFileID = &avatar
		out, err := toProtoEcho(view)
		if err != nil {
			t.Fatalf("toProtoEcho: %v", err)
		}
		if got := out.GetAuthorAvatarFileId(); got != avatar.Format() {
			t.Fatalf("author avatar = %q, want %q", got, avatar.Format())
		}
	})

	t.Run("without avatar", func(t *testing.T) {
		view.AvatarFileID = nil
		out, err := toProtoEcho(view)
		if err != nil {
			t.Fatalf("toProtoEcho: %v", err)
		}
		if got := out.GetAuthorAvatarFileId(); got != "" {
			t.Fatalf("author avatar = %q, want empty", got)
		}
	})
}
