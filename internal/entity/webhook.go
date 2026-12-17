package entity

import (
	"time"
)

// Webhook is an admin-configured outbound endpoint. Secret is a sealed
// envelope: it is never JSON, never returned by a read, and never logged.
type Webhook struct {
	Mutable[WebhookID]

	Name    string
	URL     string
	Secret  string
	Events  []string
	Enabled bool

	LastStatusCode int32
	LastError      string
	LastAttemptAt  *time.Time
}
