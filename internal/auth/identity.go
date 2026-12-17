package auth

import (
	"time"

	"github.com/lin-snow/ech0/internal/entity"
)

// Identity is the authenticated subject of one request. TokenScopes are the
// scopes stored on an API token, uninterpreted: authz decides how they combine
// with the account's live role. The zero value is anonymous.
type Identity struct {
	userID          entity.UserID
	kind            entity.CredentialKind
	role            entity.UserRole
	audience        string
	credentialID    entity.CredentialID
	tokenScopes     []string
	authenticatedAt time.Time
}

// IdentityFromCredential is the only conversion from a stored credential to a
// request identity. AuthenticatedAt is auth_at, the last time the subject
// proved possession of the secret: login sets it, a step-up moves it, and the
// row's creation time is deliberately not used.
//
// The account's current role and status come from the join, not from the
// credential: a role change takes effect on the next request.
func IdentityFromCredential(record entity.CredentialRecord) Identity {
	if record.Kind == "" {
		return Identity{}
	}
	return Identity{
		userID:          record.UserID,
		kind:            record.Kind,
		role:            record.Role,
		audience:        record.Audience,
		credentialID:    record.ID,
		tokenScopes:     record.Scopes,
		authenticatedAt: record.AuthAt,
	}
}

// Anonymous is the explicit zero identity.
func Anonymous() Identity { return Identity{} }

// Authenticated reports whether the request carried a resolved credential.
func (i Identity) Authenticated() bool { return i.kind != "" }

func (i Identity) UserID() entity.UserID             { return i.userID }
func (i Identity) Kind() entity.CredentialKind       { return i.kind }
func (i Identity) Role() entity.UserRole             { return i.role }
func (i Identity) Audience() string                  { return i.audience }
func (i Identity) CredentialID() entity.CredentialID { return i.credentialID }

// AuthenticatedAt is when the credential proved the subject's identity. It is
// zero for an anonymous identity.
func (i Identity) AuthenticatedAt() time.Time { return i.authenticatedAt }

// TokenScopes returns the raw stored grant. It is empty for sessions.
func (i Identity) TokenScopes() []string { return i.tokenScopes }
