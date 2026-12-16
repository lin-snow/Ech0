package notification

import (
	"context"
	"strings"

	"github.com/lin-snow/ech0/internal/entity"
	"github.com/lin-snow/ech0/internal/mail"
	"github.com/lin-snow/ech0/internal/setting"
)

// EmailChannel renders one notification into the mail mechanism's Message.
// Templates live here, not in internal/mail: a mechanism cannot depend on a
// feature.
type EmailChannel struct {
	mailer   MailSender
	settings Settings
	renderer *Renderer
}

func NewEmailChannel(mailer MailSender, settings Settings) *EmailChannel {
	return &EmailChannel{
		mailer:   mailer,
		settings: settings,
		renderer: NewRenderer(),
	}
}

func (c *EmailChannel) Name() entity.NotificationChannel {
	return entity.NotificationChannelEmail
}

func (c *EmailChannel) Deliver(ctx context.Context, _ entity.NotificationDelivery, n entity.Notification, u entity.User) error {
	email := strings.TrimSpace(u.Email)
	if email == "" {
		return ErrNoEmail
	}
	def, ok := DefinitionFor(n.Kind)
	if !ok {
		return unknownKind(n.Kind)
	}
	data, err := DecodePayload(def, n.Payload)
	if err != nil {
		return err
	}
	locale := strings.TrimSpace(u.Locale)
	if locale == "" {
		locale = c.systemLocale()
	}
	subject, text, html, err := c.renderer.Render(n.Kind, locale, data)
	if err != nil {
		return err
	}
	return c.mailer.Send(ctx, mail.Message{
		To:      []mail.Address{{Name: displayName(u), Email: email}},
		Subject: subject,
		Text:    text,
		HTML:    html,
	})
}

func (c *EmailChannel) systemLocale() string {
	if c.settings == nil {
		return "en-US"
	}
	if cfg, ok := setting.Value[setting.System](c.settings.Snapshot(), setting.KeySystem); ok {
		if locale := strings.TrimSpace(cfg.Locale); locale != "" {
			return locale
		}
	}
	return "en-US"
}

func displayName(u entity.User) string {
	if name := strings.TrimSpace(u.Nickname); name != "" {
		return name
	}
	return u.Username
}

func unknownKind(kind string) error {
	return &kindError{kind: kind}
}

type kindError struct{ kind string }

func (e *kindError) Error() string {
	return "notification: unknown kind " + e.kind
}
