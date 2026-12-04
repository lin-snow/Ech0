package entity

import (
	"strings"
	"time"
)

// Echo is a post on the timeline. File and Tag are aggregates of their own, so
// Echo holds references: Attachment carries render order, TagIDs carry no
// order. The author is immutable.
type Echo struct {
	Mutable[EchoID]

	AuthorID    UserID
	Content     string
	Layout      Layout
	Visibility  Visibility
	Attachments []Attachment
	TagIDs      []TagID
	Extension   *EchoExtension
}

// NewEcho starts a post at version 1 with the default presentation.
func NewEcho(id EchoID, authorID UserID, now time.Time) Echo {
	return Echo{
		Mutable:    NewMutable(id, now),
		AuthorID:   authorID,
		Layout:     DefaultLayout,
		Visibility: DefaultVisibility,
	}
}

// Empty reports whether the post has nothing to render. Whitespace-only
// content does not count.
func (e Echo) Empty() bool {
	return strings.TrimSpace(e.Content) == "" && len(e.Attachments) == 0 && e.Extension == nil
}

// Attachment is one ordered file reference inside an Echo. The join row in
// storage is (echo_id, file_id, position).
type Attachment struct {
	FileID   FileID
	Position int
}

type Layout string

const (
	LayoutWaterfall  Layout = "waterfall" // default
	LayoutGrid       Layout = "grid"
	LayoutHorizontal Layout = "horizontal"
	LayoutCarousel   Layout = "carousel"
	LayoutStack      Layout = "stack"
	LayoutNone       Layout = "none"

	DefaultLayout = LayoutWaterfall
)

func (l Layout) Valid() bool {
	switch l {
	case LayoutWaterfall, LayoutGrid, LayoutHorizontal, LayoutCarousel, LayoutStack, LayoutNone:
		return true
	default:
		return false
	}
}

type Visibility string

const (
	VisibilityPublic    Visibility = "public"    // anyone, signed in or not
	VisibilityProtected Visibility = "protected" // signed-in users only
	VisibilityPrivate   Visibility = "private"   // author only

	DefaultVisibility = VisibilityPublic
)

func (v Visibility) Valid() bool {
	switch v {
	case VisibilityPublic, VisibilityProtected, VisibilityPrivate:
		return true
	default:
		return false
	}
}
