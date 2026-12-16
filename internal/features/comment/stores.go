package comment

import (
	"context"
	"time"

	"github.com/lin-snow/ech0/internal/entity"
	"github.com/lin-snow/ech0/internal/pagination"
)

// CommentFilter is one page query over comments. ViewerID is the signed-in
// caller, nil for an anonymous request.
type CommentFilter struct {
	ViewerID *entity.UserID

	EchoID *entity.EchoID
	Status *entity.CommentStatus
	Search string
	Pinned *bool
	After  *pagination.Key
	Limit  int
	Desc   bool
}

// CommentRate is one rate-limit window for the three actor dimensions.
type CommentRate struct {
	IPHash   string
	Email    string
	AuthorID *entity.UserID
	Since    time.Time
}

// CommentRateCount is the number of recent comments in each bucket.
type CommentRateCount struct {
	IP     int
	Email  int
	Author int
}

// CommentDuplicate is the 90-second suppression lookup.
type CommentDuplicate struct {
	EchoID   entity.EchoID
	Content  string
	IPHash   string
	Email    string
	AuthorID *entity.UserID
	Since    time.Time
}

// CommentStore is the persistence surface the comment use cases need.
type CommentStore interface {
	Create(ctx context.Context, c entity.Comment) error
	Get(ctx context.Context, id entity.CommentID) (entity.Comment, error)
	GetByIDs(ctx context.Context, ids []entity.CommentID, viewer *entity.UserID) ([]entity.Comment, error)
	Thread(ctx context.Context, echoID entity.EchoID) ([]entity.Comment, error)
	ListPage(ctx context.Context, in CommentFilter) (pagination.Page[entity.Comment], error)
	CountRecent(ctx context.Context, rate CommentRate) (CommentRateCount, error)
	ExistsDuplicate(ctx context.Context, in CommentDuplicate) (bool, error)
	SetStatus(ctx context.Context, id entity.CommentID, status entity.CommentStatus, expected *uint64, now time.Time) (entity.Comment, error)
	SetPinned(ctx context.Context, id entity.CommentID, pinned bool, expected *uint64, now time.Time) (entity.Comment, error)
	SoftDelete(ctx context.Context, id entity.CommentID, now time.Time) error
	BatchStatus(ctx context.Context, ids []entity.CommentID, status entity.CommentStatus, now time.Time) error
	BatchDelete(ctx context.Context, ids []entity.CommentID, now time.Time) error
}
