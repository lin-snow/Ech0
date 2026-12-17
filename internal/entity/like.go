package entity

import "time"

// Like is one actor's binary endorsement of one Echo. It is not a
// ReactionType: a Like carries no expression, only presence, and it lives in
// its own table so "like" can never collide with a reaction key.
//
// An actor is a member (UserID) or a browser Visitor (VisitorKey), never both.
// A Visitor is a non-credential identity; VisitorKey is the hex SHA-256 of the
// signed visitor UUID, not the cookie value. Visitors and members are never
// merged, and both count toward the total.
type Like struct {
	EchoID     EchoID
	UserID     *UserID
	VisitorKey string
	CreatedAt  time.Time
}

// HasOneActor reports whether the Like names exactly one actor.
func (l Like) HasOneActor() bool {
	return (l.UserID != nil) != (l.VisitorKey != "")
}
