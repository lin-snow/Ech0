package files

import (
	"context"

	"github.com/lin-snow/ech0/internal/authz"
)

// require admits an action for handlers that create resources before the
// service can see a row id. The service still enforces the same action.
func require(ctx context.Context, action authz.Action) (authz.Actor, error) {
	return authz.Require(ctx, action)
}
