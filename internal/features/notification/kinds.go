package notification

import (
	"encoding/json"
	"fmt"
	"strings"

	"github.com/lin-snow/ech0/internal/entity"
)

// Kind names the notification catalog entries. A kind is product vocabulary;
// the entity stores it opaquely.
const (
	KindCommentCreated   = "comment.created"
	KindCommentModerated = "comment.moderated"
	KindEchoLiked        = "echo.liked"
)

// Severity drives delivery policy. Security notifications bypass preferences.
type Severity string

const (
	SeverityInfo      Severity = "info"
	SeverityImportant Severity = "important"
	SeveritySecurity  Severity = "security"
)

// Audience says how the router resolves recipients.
type Audience string

const (
	AudienceAdmins   Audience = "admins"
	AudienceOwner    Audience = "owner"
	AudienceExplicit Audience = "explicit"
)

// Definition is one kind's static policy. It is pure data and performs no I/O.
type Definition struct {
	Name     string
	Category entity.NotificationCategory
	Severity Severity
	Audience Audience
	Channels []entity.NotificationChannel
	Decode   func(json.RawMessage) (any, error)
}

// CommentCreatedPayload is the safe projection stored for comment.created.
// It never contains the author's email, IP hash, or user agent.
type CommentCreatedPayload struct {
	CommentID  string `json:"commentId"`
	EchoID     string `json:"echoId"`
	AuthorName string `json:"authorName"`
	Content    string `json:"content"`
}

// CommentModeratedPayload is the safe projection stored for comment.moderated.
type CommentModeratedPayload struct {
	CommentID string `json:"commentId"`
	EchoID    string `json:"echoId"`
	Status    string `json:"status"`
}

// EchoLikedPayload is the safe projection stored for echo.liked. It never
// contains the actor's email, IP hash, or user agent.
type EchoLikedPayload struct {
	EchoID    string `json:"echoId"`
	ActorName string `json:"actorName"`
	Excerpt   string `json:"excerpt"`
}

var catalog = map[string]Definition{
	KindCommentCreated: {
		Name:     KindCommentCreated,
		Category: entity.NotificationCategoryComment,
		Severity: SeverityInfo,
		Audience: AudienceAdmins,
		Channels: []entity.NotificationChannel{entity.NotificationChannelEmail},
		Decode:   decodeCommentCreated,
	},
	KindCommentModerated: {
		Name:     KindCommentModerated,
		Category: entity.NotificationCategoryComment,
		Severity: SeverityInfo,
		Audience: AudienceExplicit,
		Channels: []entity.NotificationChannel{entity.NotificationChannelEmail},
		Decode:   decodeCommentModerated,
	},
	KindEchoLiked: {
		Name:     KindEchoLiked,
		Category: entity.NotificationCategoryLike,
		Severity: SeverityInfo,
		Audience: AudienceExplicit,
		Channels: []entity.NotificationChannel{entity.NotificationChannelEmail},
		Decode:   decodeEchoLiked,
	},
}

// DefinitionFor returns one catalog entry.
func DefinitionFor(kind string) (Definition, bool) {
	def, ok := catalog[kind]
	return def, ok
}

// DecodePayload returns the kind's typed payload.
func DecodePayload(def Definition, raw json.RawMessage) (any, error) {
	if def.Decode == nil {
		return nil, fmt.Errorf("notification: kind %q has no decoder", def.Name)
	}
	return def.Decode(raw)
}

func decodeCommentCreated(raw json.RawMessage) (any, error) {
	var payload CommentCreatedPayload
	if err := json.Unmarshal(raw, &payload); err != nil {
		return nil, fmt.Errorf("notification: decode %s: %w", KindCommentCreated, err)
	}
	return payload, nil
}

func decodeCommentModerated(raw json.RawMessage) (any, error) {
	var payload CommentModeratedPayload
	if err := json.Unmarshal(raw, &payload); err != nil {
		return nil, fmt.Errorf("notification: decode %s: %w", KindCommentModerated, err)
	}
	return payload, nil
}

func decodeEchoLiked(raw json.RawMessage) (any, error) {
	var payload EchoLikedPayload
	if err := json.Unmarshal(raw, &payload); err != nil {
		return nil, fmt.Errorf("notification: decode %s: %w", KindEchoLiked, err)
	}
	return payload, nil
}

// templateDir is the stable directory name for one kind. Kinds contain dots,
// which are awkward in file names.
func templateDir(kind string) string {
	return strings.ReplaceAll(kind, ".", "_")
}
