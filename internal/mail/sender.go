package mail

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/lin-snow/ech0/internal/setting"
)

// Settings is the read-only settings surface. Mail reads the transport group
// on every send.
type Settings interface {
	Snapshot() *setting.Snapshot
}

// Sender resolves the current configuration on every send, so a settings
// change takes effect without a restart. A client is cheap to build at this
// volume; connection reuse can be added behind Transport later.
type Sender struct {
	settings Settings
}

func NewSender(settings Settings) *Sender {
	if settings == nil {
		panic("mail: settings are required")
	}
	return &Sender{settings: settings}
}

// Send renders one attempt. The error is classified by Transport; callers that
// retry use IsPermanent.
func (s *Sender) Send(ctx context.Context, msg Message) error {
	cfg, err := s.config()
	if err != nil {
		return err
	}
	return sendSMTP(ctx, cfg, msg)
}

// config reads setting.mail on every send. A disabled or host-less group is
// not configured, independent of any other feature's settings.
func (s *Sender) config() (setting.Mail, error) {
	snapshot := s.settings.Snapshot()

	cfg, ok := setting.Value[setting.Mail](snapshot, setting.KeyMail)
	if !ok || !cfg.Enabled || strings.TrimSpace(cfg.Host) == "" {
		return setting.Mail{}, ErrNotConfigured
	}
	return normalized(cfg), nil
}

func normalized(cfg setting.Mail) setting.Mail {
	if cfg.Port == 0 {
		cfg.Port = 587
	}
	if cfg.TLS == "" {
		cfg.TLS = setting.MailTLSMandatory
	}
	if cfg.TimeoutSec <= 0 {
		cfg.TimeoutSec = 15
	}
	if strings.TrimSpace(cfg.From) == "" {
		cfg.From = strings.TrimSpace(cfg.Username)
	}
	return cfg
}

// IsPermanent reports whether a retry cannot succeed. Unknown errors are
// treated as temporary so a transient network failure is retried; the caller
// still caps attempts.
func IsPermanent(err error) bool {
	return permanent(err)
}

func configError(format string, args ...any) error {
	return fmt.Errorf("%w: %s", ErrInvalidConfig, fmt.Sprintf(format, args...))
}

func timeoutOf(cfg setting.Mail) time.Duration {
	return time.Duration(cfg.TimeoutSec) * time.Second
}
