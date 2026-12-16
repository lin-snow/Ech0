package file

import (
	"context"

	"github.com/lin-snow/ech0/internal/entity"
)

// EchoOwner is the slice of the echo repository the file feature reads: the
// ownership check behind the one-file-one-echo rule. The echo feature owns
// writes to its own links.
type EchoOwner interface {
	GetAccess(ctx context.Context, id entity.EchoID) (entity.Echo, error)
}
