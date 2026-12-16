package notification

import (
	"context"
	"fmt"

	"github.com/lin-snow/ech0/internal/entity"
)

// Router turns an audience into concrete users. Explicit audiences carry their
// recipients from the event (a comment's author, for example).
type Router struct {
	users UserReader
}

func NewRouter(users UserReader) *Router {
	if users == nil {
		panic("notification: user reader is required")
	}
	return &Router{users: users}
}

// Recipients resolves one definition's audience.
func (r *Router) Recipients(ctx context.Context, def Definition, explicit []entity.User) ([]entity.User, error) {
	switch def.Audience {
	case AudienceAdmins:
		users, err := r.users.ListByRoles(ctx, []entity.UserRole{entity.UserRoleAdmin, entity.UserRoleOwner})
		if err != nil {
			return nil, fmt.Errorf("notification: resolve admins: %w", err)
		}
		return users, nil
	case AudienceOwner:
		owner, err := r.users.GetOwner(ctx)
		if err != nil {
			return nil, fmt.Errorf("notification: resolve owner: %w", err)
		}
		return []entity.User{owner}, nil
	case AudienceExplicit:
		return explicit, nil
	default:
		return nil, fmt.Errorf("notification: unknown audience %q", def.Audience)
	}
}
