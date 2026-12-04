package entity

// Reaction is one user's reaction to one Echo. Counts are aggregated on read,
// never stored. It embeds Base because a reaction is never updated.
type Reaction struct {
	Base[ReactionID]

	UserID UserID
	EchoID EchoID
	Type   ReactionType
}

type ReactionType string

const (
	ReactionLike  ReactionType = "like"
	ReactionHeart ReactionType = "heart"
	ReactionHaha  ReactionType = "haha"
	ReactionWow   ReactionType = "wow"
	ReactionSad   ReactionType = "sad"
	ReactionCry   ReactionType = "cry"
	ReactionParty ReactionType = "party"
)

// ReactionEmoji is one selectable reaction, in display order.
type ReactionEmoji struct {
	Type  ReactionType
	Emoji string
}

var reactionCatalog = []ReactionEmoji{
	{ReactionLike, "👍"},
	{ReactionHeart, "❤️"},
	{ReactionHaha, "😂"},
	{ReactionWow, "😮"},
	{ReactionSad, "😢"},
	{ReactionCry, "😭"},
	{ReactionParty, "🎉"},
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
