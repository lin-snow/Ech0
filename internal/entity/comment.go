package entity

import (
	"time"
)

// Comment is one message under an Echo. It is its own aggregate: the Echo
// never embeds comments, and deleting an Echo removes them by foreign key.
//
// AuthorID is a reference for signed-in authors; AuthorName, AuthorEmail and
// AuthorWebsite are the immutable snapshot shown to readers. Guest comments
// have no user row, so they rely on the snapshot alone.
type Comment struct {
	Mutable[CommentID]

	EchoID        EchoID
	ParentID      *CommentID
	AuthorID      *UserID
	AuthorName    string
	AuthorEmail   string
	AuthorWebsite string
	Content       string
	Status        CommentStatus
	Source        CommentSource
	Pinned        bool
	IPHash        string
	UserAgent     string
	DeletedAt     *time.Time
}

type CommentStatus string

const (
	CommentStatusPending  CommentStatus = "pending"
	CommentStatusApproved CommentStatus = "approved"
	CommentStatusRejected CommentStatus = "rejected"
)

func (s CommentStatus) Valid() bool {
	switch s {
	case CommentStatusPending, CommentStatusApproved, CommentStatusRejected:
		return true
	default:
		return false
	}
}

func (s CommentStatus) Public() bool { return s == CommentStatusApproved }

type CommentSource string

const (
	CommentSourceGuest       CommentSource = "guest"
	CommentSourceMember      CommentSource = "member"
	CommentSourceIntegration CommentSource = "integration"
)

func (s CommentSource) Valid() bool {
	switch s {
	case CommentSourceGuest, CommentSourceMember, CommentSourceIntegration:
		return true
	default:
		return false
	}
}

// NewComment starts a guest comment awaiting moderation. The service overrides
// the source and status once it knows the caller and the site policy.
func NewComment(id CommentID, echoID EchoID, now time.Time) Comment {
	return Comment{
		Mutable: NewMutable(id, now),
		EchoID:  echoID,
		Status:  CommentStatusPending,
		Source:  CommentSourceGuest,
	}
}

func (c Comment) Deleted() bool { return c.DeletedAt != nil }

// Public reports whether the content is visible to anonymous readers.
func (c Comment) Public() bool {
	return c.Status == CommentStatusApproved && c.DeletedAt == nil
}
