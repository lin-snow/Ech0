package entity

import "time"

// Passkey is one WebAuthn credential. The credential id is the raw WebAuthn
// handle; the row id is ours. SignCount is updated after every assertion.
type Passkey struct {
	Base[PasskeyID]

	UserID         UserID
	CredentialID   []byte
	PublicKey      []byte
	SignCount      uint32
	Transports     []string
	BackupEligible bool
	BackupState    bool
	LastUsedAt     *time.Time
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
