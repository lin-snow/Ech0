package entity

import (
	"time"
)

// Passkey is one WebAuthn credential. The credential id is the raw WebAuthn
// handle; the row id is ours. SignCount is updated after every assertion.
type Passkey struct {
	Base[PasskeyID]

	UserID       UserID
	CredentialID []byte
	PublicKey    []byte
	SignCount    uint32
	// Name is the user-chosen label shown in account settings.
	Name string
	// AAGUID identifies the authenticator model for display only.
	AAGUID         []byte
	Transports     []string
	BackupEligible bool
	BackupState    bool
	LastUsedAt     *time.Time
	// CompromisedAt marks a credential whose signature counter regressed. It is
	// advisory: the credential still authenticates, and the account page asks
	// the user to replace it.
	CompromisedAt *time.Time
}

// WebAuthnCeremony is the short-lived server-side challenge state. CeremonyID
// is the opaque value the browser sends back.
type WebAuthnCeremony struct {
	ID        string
	Kind      string // registration | login
	UserID    *UserID
	Data      []byte
	ExpiresAt time.Time
	CreatedAt time.Time
}
