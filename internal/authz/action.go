package authz

import (
	"slices"

	"github.com/lin-snow/ech0/internal/setting"
)

// Access is the credential level an action requires. The zero value is the
// common case: any authenticated credential.
type Access uint8

const (
	AccessAuthenticated Access = iota
	AccessPublic
	AccessSession
)

// Action is one authorization unit. It carries the scope requirement for
// admission, the credential level, and an optional record policy. A nil policy
// means admission is the whole check.
type Action struct {
	name   string
	scopes []Scope
	access Access
	policy func(Actor, Resource) error
}

func (a Action) Name() string { return a.name }

// Scopes returns a copy so callers cannot mutate the action's grant
// requirement.
func (a Action) Scopes() []Scope { return slices.Clone(a.scopes) }

var (
	EchoCreate = Action{name: "echo.create", scopes: []Scope{ScopeEchoWrite}}
	EchoRead   = Action{name: "echo.read", access: AccessPublic, policy: allowEchoRead}
	EchoUpdate = Action{name: "echo.update", scopes: []Scope{ScopeEchoWrite}, policy: allowEchoUpdate}
	EchoDelete = Action{name: "echo.delete", scopes: []Scope{ScopeEchoWrite}, policy: allowEchoDelete}

	FileCreate = Action{name: "file.create", scopes: []Scope{ScopeFileWrite}}
	FileRead   = Action{name: "file.read", access: AccessPublic}
	FileUpdate = Action{name: "file.update", scopes: []Scope{ScopeFileWrite}, policy: allowFileWrite}
	FileDelete = Action{name: "file.delete", scopes: []Scope{ScopeFileWrite}, policy: allowFileWrite}
	FileManage = Action{name: "file.manage", scopes: []Scope{ScopeFileManage}}

	TagCreate = Action{name: "tag.create", scopes: []Scope{ScopeEchoWrite}}
	TagDelete = Action{name: "tag.delete", scopes: []Scope{ScopeEchoManage}}

	WebhookRead         = Action{name: "webhook.read", scopes: []Scope{ScopeWebhookRead}}
	WebhookCreate       = Action{name: "webhook.create", scopes: []Scope{ScopeWebhookWrite}}
	WebhookUpdate       = Action{name: "webhook.update", scopes: []Scope{ScopeWebhookWrite}}
	WebhookDelete       = Action{name: "webhook.delete", scopes: []Scope{ScopeWebhookWrite}}
	WebhookTest         = Action{name: "webhook.test", scopes: []Scope{ScopeWebhookWrite}}
	WebhookRotateSecret = Action{name: "webhook.rotate_secret", scopes: []Scope{ScopeWebhookWrite}}

	ReactionCreate = Action{name: "reaction.create", scopes: []Scope{ScopeEchoWrite}}
	ReactionDelete = Action{name: "reaction.delete", scopes: []Scope{ScopeEchoWrite}}

	CommentCreate   = Action{name: "comment.create", access: AccessPublic}
	CommentModerate = Action{name: "comment.moderate", scopes: []Scope{ScopeCommentModerate}, policy: allowCommentModerate}
	CommentDelete   = Action{name: "comment.delete", scopes: []Scope{ScopeCommentWrite}, policy: allowCommentDelete}

	UserList     = Action{name: "user.list", scopes: []Scope{ScopeUserRead}}
	UserUpdate   = Action{name: "user.update", scopes: []Scope{ScopeUserWrite}}
	UserStatus   = Action{name: "user.status", scopes: []Scope{ScopeUserManage}, policy: allowUserAdmin}
	UserRole     = Action{name: "user.role", scopes: []Scope{ScopeUserManage}, policy: allowUserAdmin}
	UserTransfer = Action{name: "user.transfer", scopes: []Scope{ScopeUserTransfer}, policy: allowUserTransfer}

	SessionRead   = Action{name: "session.read"}
	SessionRevoke = Action{name: "session.revoke", access: AccessSession}
)

// SettingRead/SettingUpdate build the per-group action. There is deliberately
// no settings:write super-scope.
func SettingRead(key string) Action {
	return Action{name: "setting.read", scopes: []Scope{settingScope(key, "read")}}
}

func SettingUpdate(key string) Action {
	return Action{name: "setting.update", scopes: []Scope{settingScope(key, "write")}}
}

// SettingKey is re-exported so callers can build a group action without
// importing setting just for names.
const (
	SettingSystem    = setting.KeySystem
	SettingStorage   = setting.KeyStorage
	SettingOAuth2    = setting.KeyOAuth2
	SettingPasskey   = setting.KeyPasskey
	SettingCaptcha   = setting.KeyCaptcha
	SettingComment   = setting.KeyComment
	SettingAgent     = setting.KeyAgent
	SettingEmbedding = setting.KeyEmbedding
	SettingSnapshot  = setting.KeySnapshot
)

var (
	CredentialList         = Action{name: "credential.list", access: AccessSession}
	CredentialCreate       = Action{name: "credential.create", access: AccessSession}
	CredentialRevoke       = Action{name: "credential.revoke", access: AccessSession}
	CredentialRevokeOthers = Action{name: "credential.revoke_others", access: AccessSession}
	OAuthConsent           = Action{name: "oauth.consent", access: AccessSession}
	DeviceApprove          = Action{name: "device.approve", access: AccessSession}
)
