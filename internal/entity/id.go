package entity

import (
	"uuid"

	"github.com/lin-snow/ech0/pkg/common/id"
)

// Typed identifiers keep a file id from being passed where a user id belongs.
// The canonical string stored in the database is the UUID; the prefixed form
// is only for the transport edge.
type (
	UserID         uuid.UUID
	EchoID         uuid.UUID
	FileID         uuid.UUID
	TagID          uuid.UUID
	CommentID      uuid.UUID
	CredentialID   uuid.UUID
	AuthIdentityID uuid.UUID
	PasskeyID      uuid.UUID
	WebhookID      uuid.UUID
	NotificationID uuid.UUID
	ConnectPeerID  uuid.UUID
)

// Prefixes tag the encoded id strings the API returns.
const (
	UserIDPrefix         id.Prefix = "user_"
	EchoIDPrefix         id.Prefix = "echo_"
	FileIDPrefix         id.Prefix = "file_"
	TagIDPrefix          id.Prefix = "tag_"
	CommentIDPrefix      id.Prefix = "comment_"
	CredentialIDPrefix   id.Prefix = "cred_"
	AuthIdentityIDPrefix id.Prefix = "identity_"
	PasskeyIDPrefix      id.Prefix = "passkey_"
	WebhookIDPrefix      id.Prefix = "webhook_"
	NotificationIDPrefix id.Prefix = "notif_"
	ConnectPeerIDPrefix  id.Prefix = "peer_"
	InstanceIDPrefix     id.Prefix = "ins_"
)

// NewWebhookID returns a fresh webhook id.
func NewWebhookID() WebhookID { return WebhookID(uuid.NewV7()) }

// NewNotificationID returns a fresh notification id.
func NewNotificationID() NotificationID { return NotificationID(uuid.NewV7()) }

// NewInstanceID returns the stable installation identity written at setup.
func NewInstanceID() string { return InstanceIDPrefix.Format(uuid.NewV7()) }

// NewConnectPeerID returns a fresh local connect peer id.
func NewConnectPeerID() ConnectPeerID { return ConnectPeerID(uuid.NewV7()) }

// NewCommentID returns a fresh comment id.
func NewCommentID() CommentID { return CommentID(uuid.NewV7()) }

func (id UserID) UUID() uuid.UUID         { return uuid.UUID(id) }
func (id UserID) String() string          { return uuid.UUID(id).String() }
func (id UserID) Format() string          { return UserIDPrefix.Format(uuid.UUID(id)) }
func (id EchoID) UUID() uuid.UUID         { return uuid.UUID(id) }
func (id EchoID) String() string          { return uuid.UUID(id).String() }
func (id EchoID) Format() string          { return EchoIDPrefix.Format(uuid.UUID(id)) }
func (id FileID) UUID() uuid.UUID         { return uuid.UUID(id) }
func (id FileID) String() string          { return uuid.UUID(id).String() }
func (id FileID) Format() string          { return FileIDPrefix.Format(uuid.UUID(id)) }
func (id TagID) UUID() uuid.UUID          { return uuid.UUID(id) }
func (id TagID) String() string           { return uuid.UUID(id).String() }
func (id TagID) Format() string           { return TagIDPrefix.Format(uuid.UUID(id)) }
func (id CommentID) UUID() uuid.UUID      { return uuid.UUID(id) }
func (id CommentID) String() string       { return uuid.UUID(id).String() }
func (id CommentID) Format() string       { return CommentIDPrefix.Format(uuid.UUID(id)) }
func (id CredentialID) UUID() uuid.UUID   { return uuid.UUID(id) }
func (id CredentialID) String() string    { return uuid.UUID(id).String() }
func (id CredentialID) Format() string    { return CredentialIDPrefix.Format(uuid.UUID(id)) }
func (id AuthIdentityID) UUID() uuid.UUID { return uuid.UUID(id) }
func (id AuthIdentityID) String() string  { return uuid.UUID(id).String() }
func (id AuthIdentityID) Format() string  { return AuthIdentityIDPrefix.Format(uuid.UUID(id)) }

func ParseUserID(s string) (UserID, bool) {
	if v, ok := UserIDPrefix.Parse(s); ok {
		return UserID(v), true
	}
	v, err := uuid.Parse(s)
	if err != nil {
		return UserID{}, false
	}
	return UserID(v), true
}

func ParseEchoID(s string) (EchoID, bool) {
	if v, ok := EchoIDPrefix.Parse(s); ok {
		return EchoID(v), true
	}
	v, err := uuid.Parse(s)
	if err != nil {
		return EchoID{}, false
	}
	return EchoID(v), true
}

func ParseFileID(s string) (FileID, bool) {
	if v, ok := FileIDPrefix.Parse(s); ok {
		return FileID(v), true
	}
	v, err := uuid.Parse(s)
	if err != nil {
		return FileID{}, false
	}
	return FileID(v), true
}

func ParseTagID(s string) (TagID, bool) {
	if v, ok := TagIDPrefix.Parse(s); ok {
		return TagID(v), true
	}
	v, err := uuid.Parse(s)
	if err != nil {
		return TagID{}, false
	}
	return TagID(v), true
}

func ParseCommentID(s string) (CommentID, bool) {
	if v, ok := CommentIDPrefix.Parse(s); ok {
		return CommentID(v), true
	}
	v, err := uuid.Parse(s)
	if err != nil {
		return CommentID{}, false
	}
	return CommentID(v), true
}

func ParseCredentialID(s string) (CredentialID, bool) {
	if v, ok := CredentialIDPrefix.Parse(s); ok {
		return CredentialID(v), true
	}
	v, err := uuid.Parse(s)
	if err != nil {
		return CredentialID{}, false
	}
	return CredentialID(v), true
}

func ParseAuthIdentityID(s string) (AuthIdentityID, bool) {
	if v, ok := AuthIdentityIDPrefix.Parse(s); ok {
		return AuthIdentityID(v), true
	}
	v, err := uuid.Parse(s)
	if err != nil {
		return AuthIdentityID{}, false
	}
	return AuthIdentityID(v), true
}

func (id WebhookID) UUID() uuid.UUID { return uuid.UUID(id) }
func (id WebhookID) String() string  { return uuid.UUID(id).String() }
func (id WebhookID) Format() string  { return WebhookIDPrefix.Format(uuid.UUID(id)) }

func ParseWebhookID(s string) (WebhookID, bool) {
	if v, ok := WebhookIDPrefix.Parse(s); ok {
		return WebhookID(v), true
	}
	v, err := uuid.Parse(s)
	if err != nil {
		return WebhookID{}, false
	}
	return WebhookID(v), true
}

func (id PasskeyID) UUID() uuid.UUID { return uuid.UUID(id) }
func (id PasskeyID) String() string  { return uuid.UUID(id).String() }
func (id PasskeyID) Format() string  { return PasskeyIDPrefix.Format(uuid.UUID(id)) }

func ParsePasskeyID(s string) (PasskeyID, bool) {
	if v, ok := PasskeyIDPrefix.Parse(s); ok {
		return PasskeyID(v), true
	}
	v, err := uuid.Parse(s)
	if err != nil {
		return PasskeyID{}, false
	}
	return PasskeyID(v), true
}

func (id NotificationID) UUID() uuid.UUID { return uuid.UUID(id) }
func (id NotificationID) String() string  { return uuid.UUID(id).String() }
func (id NotificationID) Format() string {
	return NotificationIDPrefix.Format(uuid.UUID(id))
}

func ParseNotificationID(s string) (NotificationID, bool) {
	if v, ok := NotificationIDPrefix.Parse(s); ok {
		return NotificationID(v), true
	}
	v, err := uuid.Parse(s)
	if err != nil {
		return NotificationID{}, false
	}
	return NotificationID(v), true
}

func (id ConnectPeerID) UUID() uuid.UUID { return uuid.UUID(id) }
func (id ConnectPeerID) String() string  { return uuid.UUID(id).String() }
func (id ConnectPeerID) Format() string {
	return ConnectPeerIDPrefix.Format(uuid.UUID(id))
}

func ParseConnectPeerID(s string) (ConnectPeerID, bool) {
	if v, ok := ConnectPeerIDPrefix.Parse(s); ok {
		return ConnectPeerID(v), true
	}
	v, err := uuid.Parse(s)
	if err != nil {
		return ConnectPeerID{}, false
	}
	return ConnectPeerID(v), true
}
