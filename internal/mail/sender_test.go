package mail

import (
	"context"
	"errors"
	"testing"

	"github.com/lin-snow/ech0/internal/setting"
)

func TestSenderReadsSavedMailGroup(t *testing.T) {
	store := setting.NewStore()
	store.Publish(setting.Entry{
		Key: setting.KeyMail, Revision: 1,
		Value: setting.Mail{
			Enabled: true, Host: "smtp.example.com", Port: 465,
			From: "ech0@example.com", TLS: setting.MailTLSOpportunistic,
		},
	})
	sender := NewSender(&snapshotSettings{snap: store.Snapshot()})
	cfg, err := sender.config()
	if err != nil {
		t.Fatalf("config: %v", err)
	}
	if cfg.Host != "smtp.example.com" || cfg.Port != 465 || cfg.TLS != setting.MailTLSOpportunistic {
		t.Fatalf("config = %+v", cfg)
	}
}

func TestSenderHonorsSavedDisable(t *testing.T) {
	store := setting.NewStore()
	store.Publish(setting.Entry{
		Key: setting.KeyMail, Revision: 1,
		Value: setting.Mail{Enabled: false, Host: "smtp.example.com"},
	})
	sender := NewSender(&snapshotSettings{snap: store.Snapshot()})
	if _, err := sender.config(); !errors.Is(err, ErrNotConfigured) {
		t.Fatalf("config = %v, want ErrNotConfigured", err)
	}
}

func TestSenderRequiresHost(t *testing.T) {
	store := setting.NewStore()
	store.Publish(setting.Entry{
		Key: setting.KeyMail, Revision: 1,
		Value: setting.Mail{Enabled: true, Host: ""},
	})
	sender := NewSender(&snapshotSettings{snap: store.Snapshot()})
	if _, err := sender.config(); !errors.Is(err, ErrNotConfigured) {
		t.Fatalf("config = %v, want ErrNotConfigured", err)
	}
}

func TestPermanentClassification(t *testing.T) {
	if !IsPermanent(ErrInvalidConfig) {
		t.Fatal("invalid config should be permanent")
	}
	if IsPermanent(context.DeadlineExceeded) {
		t.Fatal("a timeout should be retryable")
	}
	if IsPermanent(errors.New("network down")) {
		t.Fatal("an unknown error should be retryable")
	}
}

type snapshotSettings struct{ snap *setting.Snapshot }

func (s *snapshotSettings) Snapshot() *setting.Snapshot { return s.snap }
