package echo

import (
	"context"

	"github.com/lin-snow/ech0/internal/entity"
)

// FileIndex is the slice of the file repository the timeline reads: attachment
// and live-photo payloads by ID. The file feature owns every write.
type FileIndex interface {
	GetByIDs(ctx context.Context, ids []entity.FileID) ([]entity.File, error)
}

// UserIndex is the slice of the user repository the timeline reads: author
// names by ID and the username-to-id lookup behind the author filter. The
// user feature owns every write.
type UserIndex interface {
	GetByIDs(ctx context.Context, ids []entity.UserID) ([]entity.User, error)
	LookupByUsername(ctx context.Context, username string) (entity.User, bool, error)
}
