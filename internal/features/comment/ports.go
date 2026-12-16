package comment

import (
	"context"

	"github.com/lin-snow/ech0/internal/entity"
)

// EchoReader is the slice of the echo repository the comment feature reads:
// whether an echo exists and accepts comments. The echo feature owns writes.
type EchoReader interface {
	Get(ctx context.Context, id entity.EchoID) (entity.Echo, error)
}

// UserReader is the slice of the user repository the comment feature reads:
// the member author and the instance owner. The user feature owns writes.
type UserReader interface {
	Get(ctx context.Context, id entity.UserID) (entity.User, error)
	GetOwner(ctx context.Context) (entity.User, error)
}
