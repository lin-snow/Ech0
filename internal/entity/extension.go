package entity

import "encoding/json"

// EchoExtension is the optional rich card of one Echo. It is stored in the
// same aggregate; its row is keyed by echo_id, so it has no identity or version
// of its own. Payload is nil or a JSON object, never an empty slice.
type EchoExtension struct {
	Type          ExtensionType
	SchemaVersion int
	Payload       json.RawMessage
}

type ExtensionType string

const (
	ExtensionMusic         ExtensionType = "music"
	ExtensionVideo         ExtensionType = "video"
	ExtensionGitHubProject ExtensionType = "github_project"
	ExtensionWebsite       ExtensionType = "website"
	ExtensionLocation      ExtensionType = "location"
	ExtensionTweet         ExtensionType = "tweet"
)
