package echo

import (
	"context"
	"testing"
	"time"
	"uuid"

	"github.com/lin-snow/ech0/internal/auth/authz"
	"github.com/lin-snow/ech0/internal/entity"
)

func TestArticleBuildStartsAsDraft(t *testing.T) {
	now := time.Date(2026, 12, 13, 12, 0, 0, 0, time.UTC)
	s := &EchoService{now: func() time.Time { return now }}
	e, err := s.build(context.Background(), authz.Actor{}, EchoInput{Kind: "article"}, nil, now)
	if err != nil {
		t.Fatalf("build: %v", err)
	}
	if e.Kind != entity.EchoKindArticle || e.Status != entity.EchoStatusDraft || e.PublishedAt != nil {
		t.Fatalf("article = kind %q status %q published %v", e.Kind, e.Status, e.PublishedAt)
	}
}

func TestEchoBuildRequiresKindAndRejectsTitle(t *testing.T) {
	now := time.Now().UTC()
	s := &EchoService{now: func() time.Time { return now }}
	if _, err := s.build(context.Background(), authz.Actor{}, EchoInput{}, nil, now); err == nil {
		t.Fatal("missing kind accepted")
	}
	if _, err := s.build(context.Background(), authz.Actor{}, EchoInput{Kind: "echo", Title: "x"}, nil, now); err == nil {
		t.Fatal("title on an echo accepted")
	}
}

func TestUpdateRefusesKindChange(t *testing.T) {
	now := time.Now().UTC()
	s := &EchoService{now: func() time.Time { return now }}
	existing := entity.NewEcho(entity.EchoID(uuid.NewV7()), entity.UserID(uuid.NewV7()), now)
	if _, err := s.build(context.Background(), authz.Actor{}, EchoInput{Kind: "article"}, &existing, now); err == nil {
		t.Fatal("kind change accepted")
	}
}

func TestContentRefsMustBeAttached(t *testing.T) {
	attached := entity.FileID(uuid.NewV7())
	other := entity.FileID(uuid.NewV7())
	ref := func(id entity.FileID) string { return "![x](ech0://file/" + id.Format() + ")" }

	e := entity.NewEcho(entity.EchoID(uuid.NewV7()), entity.UserID(uuid.NewV7()), time.Now().UTC())
	e.Content = ref(attached)
	if err := validateContentRefs(e, nil); err == nil {
		t.Fatal("unattached reference accepted")
	}
	e.Attachments = []entity.Attachment{{FileID: attached}}
	if err := validateContentRefs(e, nil); err != nil {
		t.Fatalf("attached reference rejected: %v", err)
	}
	e.Content = ref(other)
	if err := validateContentRefs(e, []entity.Attachment{{FileID: other}}); err == nil {
		t.Fatal("detached but still referenced file accepted")
	}
}

func TestPublishedArticleNeedsTitleAndBody(t *testing.T) {
	e := entity.NewEcho(entity.EchoID(uuid.NewV7()), entity.UserID(uuid.NewV7()), time.Now().UTC())
	e.Kind = entity.EchoKindArticle
	if e.ArticleComplete() {
		t.Fatal("empty article reported complete")
	}
	e.Title = "Title"
	if e.ArticleComplete() {
		t.Fatal("article without body reported complete")
	}
	e.Content = "body"
	if !e.ArticleComplete() {
		t.Fatal("complete article reported incomplete")
	}
}
