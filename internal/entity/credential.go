package entity

import "time"

// Credential is one session or API token. It is an auth aggregate, not part of
// User: a profile row never carries a secret. Scopes are the granted scopes
// emitted by the authz vocabulary.
type Credential struct {
	Base[CredentialID]

	UserID     UserID
	Kind       CredentialKind
	SecretHash []byte
	Name       string
	Scopes     []string
	Audience   string
	ExpiresAt  time.Time
	RevokedAt  *time.Time
	LastUsedAt *time.Time
	UpdatedAt  time.Time
}

type CredentialKind string

const (
	CredentialKindSession CredentialKind = "session"
	CredentialKindToken   CredentialKind = "token"
)

func (k CredentialKind) Valid() bool {
	return k == CredentialKindSession || k == CredentialKindToken
}

// UserPassword is the password verifier for one user. It is separate so an
// OAuth/passkey-only account has no password row at all.
type UserPassword struct {
	UserID    UserID
	Hash      string
	UpdatedAt time.Time
}

// AuthIdentity maps one external subject to a local user.
type AuthIdentity struct {
	Base[AuthIdentityID]

	UserID   UserID
	Provider string
	Subject  string
}

// CredentialRecord is the join a request resolver needs: the credential and the
// live account state. It is deliberately not stored as one table.
type CredentialRecord struct {
	Credential
	Role   UserRole
	Status UserStatus
}
