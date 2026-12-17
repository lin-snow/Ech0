package authz

import (
	"slices"
	"time"

	"github.com/lin-snow/ech0/internal/setting"
)

// Access is the credential class an action requires. The zero value is the
// common case: any authenticated credential.
type Access uint8

const (
	AccessAuthenticated Access = iota
	AccessPublic
	AccessSession
	AccessFreshSession
)

// MaxAuthAge bounds AccessFreshSession: how old a session's authentication may
// be before a sensitive action demands a new sign-in. This is OIDC's max_age
// (the auth_time claim) and NIST SP 800-63B's reauthentication, reduced to the
// one case the server owns. Fifteen minutes is long enough for an ordinary
// admin flow and short enough that a stolen cookie cannot move ownership or
// mint a token.
const MaxAuthAge = 15 * time.Minute

// Decision is a record policy. "" means the action is permitted; any other
// value is the refusal cause. Policies are pure: no context, no I/O, no clock.
type Decision func(Actor, Resource) Reason

// Action is one authorization unit: the admission requirements plus an
// optional record policy. A nil policy means admission is the whole check.
type Action struct {
	name   string
	scopes []Scope
	access Access
	policy Decision
}

func (a Action) Name() string { return a.name }

// Scopes returns a copy so callers cannot mutate the action's requirement.
func (a Action) Scopes() []Scope { return slices.Clone(a.scopes) }

// registry holds every statically declared action. Dynamic actions
// (SettingRead/SettingUpdate, which are per key) stay out of it.
var registry []Action

func action(name string, access Access, scopes []Scope, policy Decision) Action {
	a := Action{name: name, access: access, scopes: scopes, policy: policy}
	registry = append(registry, a)
	return a
}

// All returns every statically declared action in declaration order. Tests use
// it to hold the declaration set to its own invariants; nothing in the request
// path iterates it.
func All() []Action { return slices.Clone(registry) }

var (
	EchoCreate = action("echo.create", AccessAuthenticated, []Scope{ScopeEchoWrite}, nil)
	EchoRead   = action("echo.read", AccessPublic, []Scope{ScopeEchoRead}, allowEchoRead)
	EchoUpdate = action("echo.update", AccessAuthenticated, []Scope{ScopeEchoWrite}, allowEchoUpdate)
	EchoDelete = action("echo.delete", AccessAuthenticated, []Scope{ScopeEchoWrite}, allowEchoDelete)

	FileCreate = action("file.create", AccessAuthenticated, []Scope{ScopeFileWrite}, nil)
	FileRead   = action("file.read", AccessPublic, []Scope{ScopeFileRead}, nil)
	FileUpdate = action("file.update", AccessAuthenticated, []Scope{ScopeFileWrite}, allowFileWrite)
	FileDelete = action("file.delete", AccessAuthenticated, []Scope{ScopeFileWrite}, allowFileWrite)
	FileManage = action("file.manage", AccessAuthenticated, []Scope{ScopeFileManage}, nil)

	TagCreate = action("tag.create", AccessAuthenticated, []Scope{ScopeEchoWrite}, nil)
	TagDelete = action("tag.delete", AccessAuthenticated, []Scope{ScopeTagManage}, nil)

	WebhookRead         = action("webhook.read", AccessAuthenticated, []Scope{ScopeWebhookRead}, nil)
	WebhookCreate       = action("webhook.create", AccessAuthenticated, []Scope{ScopeWebhookWrite}, nil)
	WebhookUpdate       = action("webhook.update", AccessAuthenticated, []Scope{ScopeWebhookWrite}, nil)
	WebhookDelete       = action("webhook.delete", AccessAuthenticated, []Scope{ScopeWebhookWrite}, nil)
	WebhookTest         = action("webhook.test", AccessAuthenticated, []Scope{ScopeWebhookWrite}, nil)
	WebhookRotateSecret = action("webhook.rotate_secret", AccessAuthenticated, []Scope{ScopeWebhookWrite}, nil)

	ConnectRead   = action("connect.read", AccessAuthenticated, []Scope{ScopeConnectRead}, nil)
	ConnectCreate = action("connect.create", AccessAuthenticated, []Scope{ScopeConnectWrite}, nil)
	ConnectDelete = action("connect.delete", AccessAuthenticated, []Scope{ScopeConnectWrite}, nil)
	ConnectProbe  = action("connect.probe", AccessAuthenticated, []Scope{ScopeConnectRead}, nil)
	ConnectFeed   = action("connect.feed", AccessAuthenticated, nil, nil)

	// Social writes are public: a browser Visitor may react or like without an
	// account. AccessPublic still runs Admit, and an authenticated token must
	// hold the scope; only "no credential at all" is allowed through.
	ReactionCreate = action("reaction.create", AccessPublic, []Scope{ScopeEchoWrite}, nil)
	ReactionDelete = action("reaction.delete", AccessPublic, []Scope{ScopeEchoWrite}, nil)
	LikeCreate     = action("like.create", AccessPublic, []Scope{ScopeEchoWrite}, nil)
	LikeDelete     = action("like.delete", AccessPublic, []Scope{ScopeEchoWrite}, nil)

	CommentCreate   = action("comment.create", AccessPublic, nil, nil)
	CommentModerate = action("comment.moderate", AccessAuthenticated, []Scope{ScopeCommentModerate}, allowCommentModerate)
	CommentDelete   = action("comment.delete", AccessAuthenticated, []Scope{ScopeCommentWrite}, allowCommentDelete)

	// Notifications are personal: the action admits any authenticated
	// credential, and every query is scoped to the actor's own user id.
	NotificationList  = action("notification.list", AccessAuthenticated, nil, nil)
	NotificationRead  = action("notification.read", AccessAuthenticated, nil, nil)
	NotificationPrefs = action("notification.preferences", AccessAuthenticated, nil, nil)

	UserList     = action("user.list", AccessAuthenticated, []Scope{ScopeUserRead}, nil)
	UserUpdate   = action("user.update", AccessAuthenticated, []Scope{ScopeUserWrite}, nil)
	UserStatus   = action("user.status", AccessAuthenticated, []Scope{ScopeUserManage}, allowUserAdmin)
	UserRole     = action("user.role", AccessAuthenticated, []Scope{ScopeUserManage}, allowUserAdmin)
	UserTransfer = action("user.transfer", AccessFreshSession, []Scope{ScopeUserTransfer}, allowUserTransfer)
	UserPurge    = action("user.purge", AccessFreshSession, []Scope{ScopeUserPurge}, allowUserPurge)

	SessionRead   = action("session.read", AccessAuthenticated, nil, nil)
	SessionRevoke = action("session.revoke", AccessSession, nil, nil)
	SessionReauth = action("session.reauth", AccessSession, nil, nil)
)

// SettingRead/SettingUpdate build the per-group action. There is deliberately
// no settings:write super-scope. They are not registered: one entry per key
// would grow the declaration set without adding a decision.
func SettingRead(key string) Action {
	return Action{name: "setting.read", scopes: []Scope{settingScope(key, "read")}}
}

// SettingUpdate writes one settings group. The two groups that carry a way to
// sign in (OAuth2, passkey) additionally require a recent session: replacing
// the login method is a credential change, not a preference.
func SettingUpdate(key string) Action {
	a := Action{name: "setting.update", scopes: []Scope{settingScope(key, "write")}}
	switch key {
	case setting.KeyOAuth2, setting.KeyPasskey:
		a.access = AccessFreshSession
	}
	return a
}

// SettingKey is re-exported so callers can build a group action without
// importing setting just for names.
const (
	SettingSystem       = setting.KeySystem
	SettingStorage      = setting.KeyStorage
	SettingS3           = setting.KeyS3
	SettingOAuth2       = setting.KeyOAuth2
	SettingPasskey      = setting.KeyPasskey
	SettingCaptcha      = setting.KeyCaptcha
	SettingComment      = setting.KeyComment
	SettingNotification = setting.KeyNotification
	SettingMail         = setting.KeyMail
	SettingEgress       = setting.KeyEgress
	SettingBackup       = setting.KeyBackup
)

var (
	CredentialList         = action("credential.list", AccessSession, nil, nil)
	CredentialCreate       = action("credential.create", AccessFreshSession, nil, nil)
	CredentialRevoke       = action("credential.revoke", AccessSession, nil, nil)
	CredentialUpdate       = action("credential.update", AccessSession, nil, nil)
	CredentialRevokeOthers = action("credential.revoke_others", AccessSession, nil, nil)
	IdentityRead           = action("identity.read", AccessSession, nil, nil)
	IdentityLink           = action("identity.link", AccessFreshSession, nil, nil)
	IdentityRevoke         = action("identity.revoke", AccessFreshSession, nil, nil)
	PasskeyRevoke          = action("passkey.revoke", AccessFreshSession, nil, nil)
	OAuthConsent           = action("oauth.consent", AccessSession, nil, nil)
	DeviceApprove          = action("device.approve", AccessSession, nil, nil)
)
