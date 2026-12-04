package authn

import (
	"errors"

	"github.com/lin-snow/ech0/internal/entity"
)

// Kind is the credential kind that authenticated the request. It is not a
// role and not a permission.
type Kind string

const (
	KindSession Kind = "session"
	KindToken   Kind = "token"
)

// Identity is the authenticated subject of one request. TokenScopes are the
// scopes stored on an API token, uninterpreted: authz decides how they combine
// with the account's live role. The zero value is anonymous.
type Identity struct {
	userID       entity.UserID
	kind         Kind
	role         entity.UserRole
	status       entity.UserStatus
	audience     string
	credentialID entity.CredentialID
	tokenScopes  []string
}

// NewIdentity builds an identity from a resolved credential. Callers pass the
// grant as stored; policy is applied above this package.
func NewIdentity(
	userID entity.UserID,
	kind Kind,
	role entity.UserRole,
	status entity.UserStatus,
	audience string,
	credentialID entity.CredentialID,
	tokenScopes []string,
) Identity {
	return Identity{
		userID:       userID,
		kind:         kind,
		role:         role,
		status:       status,
		audience:     audience,
		credentialID: credentialID,
		tokenScopes:  tokenScopes,
	}
}

// Anonymous is the explicit zero identity.
func Anonymous() Identity { return Identity{} }

func (i Identity) Authenticated() bool { return i.kind != "" }

func (i Identity) UserID() entity.UserID             { return i.userID }
func (i Identity) Kind() Kind                        { return i.kind }
func (i Identity) Role() entity.UserRole             { return i.role }
func (i Identity) Status() entity.UserStatus         { return i.status }
func (i Identity) Audience() string                  { return i.audience }
func (i Identity) CredentialID() entity.CredentialID { return i.credentialID }

// TokenScopes returns the raw stored grant. It is empty for sessions.
func (i Identity) TokenScopes() []string { return i.tokenScopes }

// ErrInvalidCredential means the credential does not resolve to an active
// account. A request with this error continues as anonymous.
var ErrInvalidCredential = errors.New("authn: invalid credential")
