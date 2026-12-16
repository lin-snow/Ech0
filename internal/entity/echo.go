package entity

import (
	"fmt"
	"strings"
	"time"
)

// Echo is a post on the timeline. Kind selects the surface: a short Echo or a
// long-form Article. Status is the publication state; PublishedAt is set
// exactly when Status is published. File and Tag are aggregates of their own,
// so Echo holds references: Attachment carries render order, TagIDs carry no
// order. The author and kind are immutable.
type Echo struct {
	Mutable[EchoID]

	AuthorID    UserID
	Kind        EchoKind
	Title       string
	Content     string
	Status      EchoStatus
	PublishedAt *time.Time
	Layout      Layout
	Visibility  Visibility
	Attachments []Attachment
	TagIDs      []TagID
	Extension   *EchoExtension
}

// NewEcho starts a short, published post at version 1 with the default
// presentation. PublishedAt starts at now, matching the published status; the
// Article create path overrides kind, status, and PublishedAt while it builds
// the aggregate.
func NewEcho(id EchoID, authorID UserID, now time.Time) Echo {
	publishedAt := now
	return Echo{
		Mutable:     NewMutable(id, now),
		AuthorID:    authorID,
		Kind:        EchoKindEcho,
		Status:      EchoStatusPublished,
		PublishedAt: &publishedAt,
		Layout:      DefaultLayout,
		Visibility:  DefaultVisibility,
	}
}

// IsArticle reports whether the Echo is rendered on the Article surface.
func (e Echo) IsArticle() bool { return e.Kind == EchoKindArticle }

// IsDraft reports whether the Echo is still being written.
func (e Echo) IsDraft() bool { return e.Status == EchoStatusDraft }

// ArticleComplete reports whether a draft has the two required Article fields.
// Attachments, tags and cover are optional.
func (e Echo) ArticleComplete() bool {
	return e.IsArticle() && strings.TrimSpace(e.Title) != "" && strings.TrimSpace(e.Content) != ""
}

// Cover returns the attachment selected as the Article cover.
func (e Echo) Cover() (Attachment, bool) {
	for _, a := range e.Attachments {
		if a.IsCover {
			return a, true
		}
	}
	return Attachment{}, false
}

// SetCover selects one attached file as the only cover. Only an Article has a
// cover; the file must already be attached to this Echo.
func (e *Echo) SetCover(fileID FileID) error {
	if !e.IsArticle() {
		return fmt.Errorf("echo %s: only an article carries a cover", e.ID)
	}
	found := false
	for _, a := range e.Attachments {
		if a.FileID == fileID {
			found = true
			break
		}
	}
	if !found {
		return fmt.Errorf("echo %s: cover file %s is not attached", e.ID, fileID)
	}
	for i := range e.Attachments {
		e.Attachments[i].IsCover = e.Attachments[i].FileID == fileID
	}
	return nil
}

// ClearCover removes the cover selection, if any.
func (e *Echo) ClearCover() {
	for i := range e.Attachments {
		e.Attachments[i].IsCover = false
	}
}

// ValidateLifecycle enforces the row-level invariants the schema also checks.
// Callers build an Echo through the service, so a violation here is a bug, not
// user input.
func (e Echo) ValidateLifecycle() error {
	if !e.Kind.Valid() {
		return fmt.Errorf("echo %s: unknown kind %q", e.ID, e.Kind)
	}
	if !e.Status.Valid() {
		return fmt.Errorf("echo %s: unknown status %q", e.ID, e.Status)
	}
	if e.Status == EchoStatusPublished && e.PublishedAt == nil {
		return fmt.Errorf("echo %s: published echo has no publish time", e.ID)
	}
	if e.Status == EchoStatusDraft && e.PublishedAt != nil {
		return fmt.Errorf("echo %s: draft has a publish time", e.ID)
	}
	if !e.IsArticle() && e.Title != "" {
		return fmt.Errorf("echo %s: only an article carries a title", e.ID)
	}
	if e.Status == EchoStatusPublished && e.IsArticle() && strings.TrimSpace(e.Title) == "" {
		return fmt.Errorf("echo %s: published article has no title", e.ID)
	}
	covers := 0
	for _, a := range e.Attachments {
		if a.IsCover {
			covers++
		}
	}
	if covers > 1 {
		return fmt.Errorf("echo %s: more than one attachment is the cover", e.ID)
	}
	if covers > 0 && !e.IsArticle() {
		return fmt.Errorf("echo %s: only an article carries a cover", e.ID)
	}
	return nil
}

// Empty reports whether the post has nothing to render. Whitespace-only
// content does not count.
func (e Echo) Empty() bool {
	return strings.TrimSpace(e.Content) == "" && len(e.Attachments) == 0 && e.Extension == nil
}

// Attachment is one ordered file reference inside an Echo. The join row in
// storage is (echo_id, file_id, position, is_cover). At most one attachment is
// the Article cover.
type Attachment struct {
	FileID   FileID
	Position int
	IsCover  bool
}

// EchoKind selects the read and write surface of an Echo.
type EchoKind string

const (
	EchoKindEcho    EchoKind = "echo"    // short timeline post
	EchoKindArticle EchoKind = "article" // long-form Article

	DefaultEchoKind = EchoKindEcho
)

func (k EchoKind) Valid() bool {
	switch k {
	case EchoKindEcho, EchoKindArticle:
		return true
	default:
		return false
	}
}

// EchoStatus is the publication state. It moves only through publish and
// unpublish; an edit never changes it.
type EchoStatus string

const (
	EchoStatusDraft     EchoStatus = "draft"
	EchoStatusPublished EchoStatus = "published"
)

func (s EchoStatus) Valid() bool {
	switch s {
	case EchoStatusDraft, EchoStatusPublished:
		return true
	default:
		return false
	}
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
