package webhook

import "slices"

// External event names. They are stored in an endpoint's filter and emitted in
// the envelope's type field; they are not Go type names.
const (
	TypeEchoCreated          = "echo.created"
	TypeEchoPublished        = "echo.published"
	TypeEchoUpdated          = "echo.updated"
	TypeEchoDeleted          = "echo.deleted"
	TypeCommentCreated       = "comment.created"
	TypeCommentStatusUpdated = "comment.status.updated"
	TypeCommentDeleted       = "comment.deleted"
	TypeWebhookTest          = "webhook.test"
)

var catalog = []string{
	TypeEchoCreated,
	TypeEchoPublished,
	TypeEchoUpdated,
	TypeEchoDeleted,
	TypeCommentCreated,
	TypeCommentStatusUpdated,
	TypeCommentDeleted,
}

// Supported returns the event types an endpoint may subscribe to.
func Supported() []string { return slices.Clone(catalog) }

// Valid reports whether an event type is in the catalog. webhook.test is a
// probe only and is deliberately not subscribable.
func Valid(eventType string) bool { return slices.Contains(catalog, eventType) }
