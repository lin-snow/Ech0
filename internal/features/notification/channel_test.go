package notification

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"testing"
	"time"
	"uuid"

	"github.com/lin-snow/ech0/internal/entity"
	"github.com/lin-snow/ech0/internal/mail"
	"github.com/lin-snow/ech0/internal/setting"
)

func TestRendererFallsBackToEnglish(t *testing.T) {
	renderer := NewRenderer()
	subject, text, html, err := renderer.Render(KindCommentCreated, "fr-FR", CommentCreatedPayload{
		AuthorName: "Ada", Content: "hello",
	})
	if err != nil {
		t.Fatalf("Render: %v", err)
	}
	if !strings.Contains(subject, "Ada") || !strings.Contains(text, "hello") {
		t.Fatalf("subject = %q text = %q", subject, text)
	}
	if !strings.Contains(html, "hello") {
		t.Fatalf("html = %q", html)
	}
}

func TestRendererEscapesHTML(t *testing.T) {
	renderer := NewRenderer()
	_, _, html, err := renderer.Render(KindCommentCreated, "en-US", CommentCreatedPayload{
		AuthorName: "<script>", Content: "<b>hi</b>",
	})
	if err != nil {
		t.Fatalf("Render: %v", err)
	}
	if strings.Contains(html, "<script>") || strings.Contains(html, "<b>hi</b>") {
		t.Fatalf("html was not escaped: %q", html)
	}
}

func TestEmailChannelSendsRenderedMessage(t *testing.T) {
	settingsStore := setting.NewStore()
	settingsStore.Publish(setting.Entry{
		Key: setting.KeySystem, Revision: 1,
		Value: setting.System{Locale: "en-US"},
	})
	sender := &fakeMailer{}
	channel := NewEmailChannel(sender, &fakeSettings{snap: settingsStore.Snapshot()})
	user := entity.User{
		Mutable:  entity.NewMutable(entity.UserID(uuidValue()), time.Now().UTC()),
		Username: "admin",
		Nickname: "Ada",
		Email:    "ada@example.com",
		Locale:   "zh-CN",
		Role:     entity.UserRoleAdmin,
		Status:   entity.UserStatusActive,
	}
	payload, err := json.Marshal(CommentCreatedPayload{
		CommentID: "comment-1", EchoID: "echo-1", AuthorName: "Guest", Content: "hi",
	})
	if err != nil {
		t.Fatal(err)
	}
	fact := entity.Notification{
		Base:           entity.Base[entity.NotificationID]{ID: entity.NewNotificationID(), CreatedAt: time.Now()},
		Kind:           KindCommentCreated,
		Category:       entity.NotificationCategoryComment,
		Payload:        payload,
		PayloadVersion: entity.NotificationPayloadVersion,
	}
	if err := channel.Deliver(context.Background(), entity.NotificationDelivery{}, fact, user); err != nil {
		t.Fatalf("Deliver: %v", err)
	}
	if len(sender.msg.To) != 1 || sender.msg.To[0].Email != "ada@example.com" || sender.msg.To[0].Name != "Ada" {
		t.Fatalf("to = %+v", sender.msg.To)
	}
	if !strings.Contains(sender.msg.Subject, "评论") {
		t.Fatalf("subject = %q", sender.msg.Subject)
	}
	if sender.msg.Text == "" || sender.msg.HTML == "" {
		t.Fatalf("message = %+v", sender.msg)
	}
}

func TestEmailChannelRejectsMissingAddress(t *testing.T) {
	channel := NewEmailChannel(&fakeMailer{}, &fakeSettings{})
	user := entity.User{Mutable: entity.NewMutable(entity.UserID(uuidValue()), time.Now().UTC()), Username: "admin"}
	err := channel.Deliver(context.Background(), entity.NotificationDelivery{}, entity.Notification{
		Kind: KindCommentCreated, Payload: json.RawMessage(`{}`),
	}, user)
	if !errors.Is(err, ErrNoEmail) {
		t.Fatalf("Deliver = %v, want ErrNoEmail", err)
	}
}

func TestCommentCreatedPayloadIsSafeAndBounded(t *testing.T) {
	comment := entity.Comment{
		Mutable:     entity.NewMutable(entity.NewCommentID(), time.Now().UTC()),
		EchoID:      entity.EchoID(uuidValue()),
		AuthorName:  "Guest",
		AuthorEmail: "guest@example.com",
		IPHash:      "secret-hash",
		UserAgent:   "secret-agent",
		Content:     strings.Repeat("x", maxCommentExcerpt+100),
	}
	payload := commentCreatedPayload(comment)
	if len([]rune(payload.Content)) != maxCommentExcerpt {
		t.Fatalf("content length = %d", len([]rune(payload.Content)))
	}
	encoded, err := json.Marshal(payload)
	if err != nil {
		t.Fatal(err)
	}
	for _, secret := range []string{"guest@example.com", "secret-hash", "secret-agent"} {
		if strings.Contains(string(encoded), secret) {
			t.Fatalf("payload leaked %q: %s", secret, encoded)
		}
	}
}

type fakeMailer struct {
	msg mail.Message
	err error
}

func (m *fakeMailer) Send(_ context.Context, msg mail.Message) error {
	m.msg = msg
	return m.err
}

func uuidValue() uuid.UUID {
	return uuid.NewV7()
}
