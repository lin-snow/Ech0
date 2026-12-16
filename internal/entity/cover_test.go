package entity

import (
	"testing"
	"time"
	"uuid"
)

func draftArticle(attachments ...Attachment) Echo {
	e := NewEcho(EchoID(uuid.NewV7()), UserID(uuid.NewV7()), time.Now().UTC())
	e.Kind = EchoKindArticle
	e.Status = EchoStatusDraft
	e.PublishedAt = nil
	e.Attachments = attachments
	return e
}

func TestArticleCoverSelection(t *testing.T) {
	first := FileID(uuid.NewV7())
	second := FileID(uuid.NewV7())
	e := draftArticle(Attachment{FileID: first}, Attachment{FileID: second})

	if err := e.SetCover(second); err != nil {
		t.Fatalf("SetCover: %v", err)
	}
	cover, ok := e.Cover()
	if !ok || cover.FileID != second {
		t.Fatalf("cover = %v %v, want %s", cover, ok, second)
	}
	if e.Attachments[0].IsCover || !e.Attachments[1].IsCover {
		t.Fatalf("flags = %v %v", e.Attachments[0].IsCover, e.Attachments[1].IsCover)
	}

	e.ClearCover()
	if _, ok := e.Cover(); ok {
		t.Fatal("cover survived ClearCover")
	}
}

func TestSetCoverRejectsMissingFileAndEcho(t *testing.T) {
	attached := FileID(uuid.NewV7())
	e := draftArticle(Attachment{FileID: attached})
	if err := e.SetCover(FileID(uuid.NewV7())); err == nil {
		t.Fatal("unattached cover accepted")
	}
	echo := NewEcho(EchoID(uuid.NewV7()), UserID(uuid.NewV7()), time.Now().UTC())
	echo.Attachments = []Attachment{{FileID: attached}}
	if err := echo.SetCover(attached); err == nil {
		t.Fatal("cover on a short echo accepted")
	}
}

func TestValidateLifecycleRejectsBadCovers(t *testing.T) {
	first := FileID(uuid.NewV7())
	second := FileID(uuid.NewV7())

	echo := NewEcho(EchoID(uuid.NewV7()), UserID(uuid.NewV7()), time.Now().UTC())
	echo.Attachments = []Attachment{{FileID: first, IsCover: true}}
	if err := echo.ValidateLifecycle(); err == nil {
		t.Fatal("short echo with a cover passed validation")
	}

	article := draftArticle(
		Attachment{FileID: first, IsCover: true},
		Attachment{FileID: second, IsCover: true},
	)
	if err := article.ValidateLifecycle(); err == nil {
		t.Fatal("article with two covers passed validation")
	}
}
