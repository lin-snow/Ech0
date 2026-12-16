package mail

import (
	"context"
	"errors"
	"fmt"
	"net/mail"
	"strings"

	gomail "github.com/wneessen/go-mail"

	"github.com/lin-snow/ech0/internal/setting"
)

// sendSMTP builds one go-mail client and delivers the message.
func sendSMTP(ctx context.Context, cfg setting.Mail, msg Message) error {
	from, err := parseAddress(msg.From, cfg.From)
	if err != nil {
		return configError("sender: %v", err)
	}
	if len(msg.To) == 0 {
		return configError("recipient: no destination")
	}

	client, err := newClient(cfg)
	if err != nil {
		return err
	}

	built, err := buildMsg(cfg, from, msg)
	if err != nil {
		return err
	}

	ctx, cancel := context.WithTimeout(ctx, timeoutOf(cfg))
	defer cancel()
	return client.DialAndSendWithContext(ctx, built)
}

func newClient(cfg setting.Mail) (*gomail.Client, error) {
	host := strings.TrimSpace(cfg.Host)
	if host == "" {
		return nil, ErrNotConfigured
	}
	opts := []gomail.Option{
		gomail.WithPort(cfg.Port),
		gomail.WithTimeout(timeoutOf(cfg)),
	}
	if cfg.Username != "" {
		opts = append(opts,
			gomail.WithSMTPAuth(gomail.SMTPAuthAutoDiscover),
			gomail.WithUsername(cfg.Username),
			gomail.WithPassword(cfg.Password),
		)
	} else {
		opts = append(opts, gomail.WithSMTPAuth(gomail.SMTPAuthNoAuth))
	}
	if cfg.Port == 465 {
		opts = append(opts, gomail.WithSSL())
	} else if cfg.TLS == setting.MailTLSOpportunistic {
		opts = append(opts, gomail.WithTLSPolicy(gomail.TLSOpportunistic))
	} else {
		opts = append(opts, gomail.WithTLSPolicy(gomail.TLSMandatory))
	}
	return gomail.NewClient(host, opts...)
}

func buildMsg(_ setting.Mail, from Address, msg Message) (*gomail.Msg, error) {
	out := gomail.NewMsg()
	if from.Name != "" {
		if err := out.FromFormat(from.Name, from.Email); err != nil {
			return nil, configError("sender: %v", err)
		}
	} else if err := out.From(from.Email); err != nil {
		return nil, configError("sender: %v", err)
	}
	for _, addr := range msg.To {
		if err := out.AddToFormat(addr.Name, addr.Email); err != nil {
			return nil, configError("recipient: %v", err)
		}
	}
	for _, addr := range msg.Cc {
		if err := out.AddCcFormat(addr.Name, addr.Email); err != nil {
			return nil, configError("cc: %v", err)
		}
	}
	for _, addr := range msg.Bcc {
		if err := out.AddBccFormat(addr.Name, addr.Email); err != nil {
			return nil, configError("bcc: %v", err)
		}
	}
	out.Subject(headerSafe(msg.Subject))
	out.SetDate()
	out.SetMessageID()
	out.SetBodyString(gomail.TypeTextPlain, msg.Text)
	if strings.TrimSpace(msg.HTML) != "" {
		out.AddAlternativeString(gomail.TypeTextHTML, msg.HTML)
	}
	return out, nil
}

func parseAddress(want Address, fallback string) (Address, error) {
	if strings.TrimSpace(want.Email) == "" {
		want.Email = strings.TrimSpace(fallback)
	}
	if want.Email == "" {
		return Address{}, errors.New("no sender address")
	}
	parsed, err := mail.ParseAddress(want.Email)
	if err != nil || parsed.Address != want.Email || parsed.Name != "" {
		return Address{}, fmt.Errorf("invalid sender %q", want.Email)
	}
	return Address{Name: want.Name, Email: parsed.Address}, nil
}

func headerSafe(value string) string {
	return strings.NewReplacer("\r", " ", "\n", " ").Replace(value)
}

// permanent classifies a go-mail error. SendError carries the SMTP temporary
// flag; configuration and invalid-address errors are permanent, while network
// and unknown failures are retried by the delivery worker.
func permanent(err error) bool {
	if err == nil {
		return false
	}
	switch {
	case errors.Is(err, ErrNotConfigured), errors.Is(err, ErrInvalidConfig):
		return true
	}
	if sendErr, ok := errors.AsType[*gomail.SendError](err); ok {
		return !sendErr.IsTemp()
	}
	return false
}
