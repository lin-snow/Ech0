package echo

import (
	"context"
	"time"

	"github.com/lin-snow/ech0/internal/entity"
	"github.com/lin-snow/ech0/internal/pagination"
)

// EchoFilter is one page query. ViewerID is the signed-in caller, nil for an
// anonymous request; visibility policy lives in the service.
type EchoFilter struct {
	ViewerID *entity.UserID

	AuthorID   *entity.UserID
	Kind       *entity.EchoKind
	Status     entity.EchoStatus // empty and published both read the timeline
	Visibility *entity.Visibility
	Search     string
	TagIDs     []entity.TagID
	From, To   *time.Time

	Desc  bool
	After *pagination.Key
	Limit int
}

// EchoRef is a read projection: the two columns public indexes need. It is
// deliberately not an entity; the aggregate stays in entity.Echo.
type EchoRef struct {
	ID        entity.EchoID
	Kind      entity.EchoKind
	UpdatedAt time.Time
}

// TagUsage is a tag with its visible usage count.
type TagUsage struct {
	Tag   entity.Tag
	Count int
}

// ReactionCount is one reaction bucket for an Echo.
type ReactionCount struct {
	Type    entity.ReactionType
	Count   int
	Reacted bool
}

// Viewer is the interaction identity for one read or write: a member or a
// browser Visitor, never both. VisitorKey is the stored digest from the
// visitor mechanism, not a credential, and it never authorizes anything beyond
// "this browser".
type Viewer struct {
	UserID     *entity.UserID
	VisitorKey string
}

// Empty reports whether the request carried no interaction identity.
func (v Viewer) Empty() bool {
	return v.UserID == nil && v.VisitorKey == ""
}

// LikeCount is one Echo's like aggregate as the viewer sees it. Count includes
// members and Visitors; Liked is viewer-relative.
type LikeCount struct {
	Count int
	Liked bool
}

// LikeActor is one member in a like list, ordered newest first. Visitors are
// counted, never listed.
type LikeActor struct {
	UserID  entity.UserID
	LikedAt time.Time
}

// EchoStore is the persistence surface the Echo use cases need.
type EchoStore interface {
	Create(ctx context.Context, e entity.Echo) error
	Get(ctx context.Context, id entity.EchoID) (entity.Echo, error)
	ListPage(ctx context.Context, in EchoFilter) (pagination.Page[entity.Echo], error)
	GetRandom(ctx context.Context, in EchoFilter) (entity.Echo, error)
	ListPublicRefs(ctx context.Context, limit, offset int) ([]EchoRef, error)
	GetPublicStats(ctx context.Context) (int, time.Time, error)
	Update(ctx context.Context, e entity.Echo, expected uint64, now time.Time) error
	PutAttachment(ctx context.Context, id entity.EchoID, fileID entity.FileID, position int, expected uint64, now time.Time) error
	DeleteAttachment(ctx context.Context, id entity.EchoID, fileID entity.FileID, expected uint64, now time.Time) error
	Publish(ctx context.Context, id entity.EchoID, publishedAt, now time.Time) (bool, error)
	Unpublish(ctx context.Context, id entity.EchoID, now time.Time) (bool, error)
	SetCover(ctx context.Context, id entity.EchoID, fileID *entity.FileID, now time.Time) error
	Delete(ctx context.Context, id entity.EchoID, now time.Time) error
}

// TagStore is the tag persistence surface.
type TagStore interface {
	Create(ctx context.Context, t entity.Tag) error
	GetByName(ctx context.Context, name string) (entity.Tag, error)
	GetByIDs(ctx context.Context, ids []entity.TagID) ([]entity.Tag, error)
	List(ctx context.Context, viewer *entity.UserID) ([]TagUsage, error)
	UsageCounts(ctx context.Context, viewer *entity.UserID) (map[entity.TagID]int, error)
	Delete(ctx context.Context, id entity.TagID) error
}

// ReactionStore is the reaction persistence surface.
type ReactionStore interface {
	Create(ctx context.Context, reaction entity.Reaction) error
	ListCounts(ctx context.Context, echoIDs []entity.EchoID, viewer Viewer) (map[entity.EchoID][]ReactionCount, error)
	Delete(ctx context.Context, echoID entity.EchoID, viewer Viewer, typ entity.ReactionType) error
}

// CommentStore is the comment persistence surface the timeline reads. The
// comment feature owns every write; an Echo read only needs the per-Echo total
// so a feed can show its reply count without a second call.
type CommentStore interface {
	ListCounts(ctx context.Context, echoIDs []entity.EchoID) (map[entity.EchoID]int, error)
}

// LikeStore is the like persistence surface. Create reports whether a new row
// landed: a repeat like is idempotent and must not notify twice.
type LikeStore interface {
	Create(ctx context.Context, like entity.Like) (bool, error)
	Delete(ctx context.Context, echoID entity.EchoID, viewer Viewer) error
	ListCounts(ctx context.Context, echoIDs []entity.EchoID, viewer Viewer) (map[entity.EchoID]LikeCount, error)
	ListActors(ctx context.Context, echoID entity.EchoID, after *pagination.Key, limit int) (pagination.Page[LikeActor], int, error)
}
