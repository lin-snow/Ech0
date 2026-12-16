package echo

import (
	"context"
	"testing"
	"time"
	"uuid"

	"github.com/lin-snow/ech0/internal/auth/authz"
	"github.com/lin-snow/ech0/internal/entity"
)

type stubFileIndex map[entity.FileID]entity.File

func (s stubFileIndex) GetByIDs(_ context.Context, ids []entity.FileID) ([]entity.File, error) {
	out := make([]entity.File, 0, len(ids))
	for _, id := range ids {
		if f, ok := s[id]; ok {
			out = append(out, f)
		}
	}
	return out, nil
}

func testFile(id entity.FileID, mime string) entity.File {
	return entity.File{
		Mutable:  entity.NewMutable(id, time.Now().UTC()),
		MIMEType: mime,
	}
}

func TestAttachmentsPersistCoverSelection(t *testing.T) {
	first := entity.FileID(uuid.NewV7())
	second := entity.FileID(uuid.NewV7())
	s := &EchoService{files: stubFileIndex{
		first:  testFile(first, "image/png"),
		second: testFile(second, "image/jpeg"),
	}}
	out, err := s.attachments(context.Background(), authz.Actor{}, []EchoAttachmentInput{
		{FileID: first.String(), Position: 0},
		{FileID: second.String(), Position: 1, IsCover: true},
	}, entity.UserID{}, entity.EchoKindArticle)
	if err != nil {
		t.Fatalf("attachments: %v", err)
	}
	if len(out) != 2 || out[0].IsCover || !out[1].IsCover {
		t.Fatalf("covers = %v %v, want only the second", out[0].IsCover, out[1].IsCover)
	}
}

func TestAttachmentsRejectCoverOnEchoAndNonImage(t *testing.T) {
	image := entity.FileID(uuid.NewV7())
	text := entity.FileID(uuid.NewV7())
	s := &EchoService{files: stubFileIndex{
		image: testFile(image, "image/png"),
		text:  testFile(text, "text/plain"),
	}}
	if _, err := s.attachments(context.Background(), authz.Actor{}, []EchoAttachmentInput{
		{FileID: image.String(), Position: 0, IsCover: true},
	}, entity.UserID{}, entity.EchoKindEcho); err == nil {
		t.Fatal("cover on a short echo accepted")
	}
	if _, err := s.attachments(context.Background(), authz.Actor{}, []EchoAttachmentInput{
		{FileID: text.String(), Position: 0, IsCover: true},
	}, entity.UserID{}, entity.EchoKindArticle); err == nil {
		t.Fatal("non-image cover accepted")
	}
}
