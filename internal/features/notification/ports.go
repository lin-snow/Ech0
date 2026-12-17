package notification

import (
	"context"

	"github.com/lin-snow/ech0/internal/entity"
	"github.com/lin-snow/ech0/internal/mail"
	"github.com/lin-snow/ech0/internal/setting"
)

// UserReader is the slice of the user repository this feature reads: who to
// notify and where to reach them. The user feature owns writes.
type UserReader interface {
	Get(ctx context.Context, id entity.UserID) (entity.User, error)
	GetOwner(ctx context.Context) (entity.User, error)
	ListByRoles(ctx context.Context, roles []entity.UserRole) ([]entity.User, error)
}

// Settings is the read-only settings surface. The notification feature reads
// the notification policy; mail reads the transport configuration.
type Settings interface {
	Snapshot() *setting.Snapshot
}

// MailSender is the narrow mail surface the email channel uses. The SMTP
// sender in internal/mail satisfies it; tests use a fake.
type MailSender interface {
	Send(ctx context.Context, msg mail.Message) error
}
