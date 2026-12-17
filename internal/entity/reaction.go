package entity

import "time"

// Reaction is one actor's typed reaction to one Echo. Counts are aggregated on
// read, never stored. The row has no identity of its own: (echo, type, actor)
// is the key, and a reaction is never updated.
//
// An actor is a member (UserID) or a browser Visitor (VisitorKey), never both.
// A Visitor is a non-credential identity; VisitorKey is the hex SHA-256 of the
// signed visitor UUID, not the cookie value.
type Reaction struct {
	EchoID     EchoID
	Type       ReactionType
	UserID     *UserID
	VisitorKey string
	CreatedAt  time.Time
}

// HasOneActor reports whether the Reaction names exactly one actor.
func (r Reaction) HasOneActor() bool {
	return (r.UserID != nil) != (r.VisitorKey != "")
}

// ReactionType is a catalog key for a typed expression. Like is deliberately
// not a ReactionType: it is binary and has its own row and endpoint.
type ReactionType string

const (
	ReactionHaha      ReactionType = "haha"
	ReactionWow       ReactionType = "wow"
	ReactionSad       ReactionType = "sad"
	ReactionCry       ReactionType = "cry"
	ReactionParty     ReactionType = "party"
	ReactionFullMoon  ReactionType = "full_moon"
	ReactionNewMoon   ReactionType = "new_moon"
	ReactionFire      ReactionType = "fire"
	ReactionMindBlown ReactionType = "mind_blown"
	ReactionMelon     ReactionType = "melon"
	ReactionDead      ReactionType = "dead"
	ReactionThink     ReactionType = "think"
	ReactionEyes      ReactionType = "eyes"
	ReactionClown     ReactionType = "clown"
)

// ReactionEmoji is one selectable reaction, in display order.
type ReactionEmoji struct {
	Type  ReactionType
	Emoji string
}

var reactionCatalog = []ReactionEmoji{
	{ReactionHaha, "😂"},
	{ReactionWow, "😮"},
	{ReactionSad, "😢"},
	{ReactionCry, "😭"},
	{ReactionParty, "🎉"},
	{ReactionFullMoon, "🌝"},
	{ReactionNewMoon, "🌚"},
	{ReactionFire, "🔥"},
	{ReactionMindBlown, "🤯"},
	{ReactionMelon, "🍉"},
	{ReactionDead, "💀"},
	{ReactionThink, "🤔"},
	{ReactionEyes, "👀"},
	{ReactionClown, "🤡"},
}

// ReactionCatalog returns the fixed catalog in display order. The copy keeps
// callers from mutating the shared slice.
func ReactionCatalog() []ReactionEmoji {
	return append([]ReactionEmoji(nil), reactionCatalog...)
}

// Valid reports whether t is a catalog key.
func (t ReactionType) Valid() bool {
	for _, item := range reactionCatalog {
		if item.Type == t {
			return true
		}
	}
	return false
}

// Emoji returns the display emoji for t.
func (t ReactionType) Emoji() (string, bool) {
	for _, item := range reactionCatalog {
		if item.Type == t {
			return item.Emoji, true
		}
	}
	return "", false
}
