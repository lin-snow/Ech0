package authz

import (
	"slices"
	"strings"

	"github.com/lin-snow/ech0/internal/setting"
)

// Scope is the public grant vocabulary. It is what a token carries, what a
// consent screen shows, and what ScopesForRole derives. Actions are the
// internal decision vocabulary; an Action embeds the scopes it needs.
type Scope string

const (
	ScopeEchoRead   Scope = "echo:read"
	ScopeEchoWrite  Scope = "echo:write"
	ScopeEchoManage Scope = "echo:manage"

	ScopeFileRead   Scope = "file:read"
	ScopeFileWrite  Scope = "file:write"
	ScopeFileManage Scope = "file:manage"

	ScopeUserRead     Scope = "user:read"
	ScopeUserWrite    Scope = "user:write"
	ScopeUserManage   Scope = "user:manage"
	ScopeUserTransfer Scope = "user:transfer"
	ScopeUserPurge    Scope = "user:purge"

	ScopeTagManage Scope = "tag:manage"

	ScopeCommentWrite    Scope = "comment:write"
	ScopeCommentModerate Scope = "comment:moderate"

	ScopeWebhookRead  Scope = "webhook:read"
	ScopeWebhookWrite Scope = "webhook:write"

	ScopeConnectRead  Scope = "connect:read"
	ScopeConnectWrite Scope = "connect:write"
)

// ScopeSet is a set of granted scopes. The zero value is empty.
type ScopeSet map[Scope]struct{}

func (s ScopeSet) Has(scope Scope) bool {
	_, ok := s[scope]
	return ok
}

func (s ScopeSet) HasAll(scopes []Scope) bool {
	for _, scope := range scopes {
		if !s.Has(scope) {
			return false
		}
	}
	return true
}

func (s ScopeSet) List() []string {
	out := make([]string, 0, len(s))
	for _, scope := range allScopes {
		if s.Has(scope) {
			out = append(out, string(scope))
		}
	}
	return out
}

// Clone returns an independent copy. Callers that hand a ScopeSet across a
// package boundary must not be able to mutate the actor or action that owns it.
func (s ScopeSet) Clone() ScopeSet {
	out := make(ScopeSet, len(s))
	for scope := range s {
		out[scope] = struct{}{}
	}
	return out
}

var allScopes = []Scope{
	ScopeEchoRead, ScopeEchoWrite, ScopeEchoManage,
	ScopeFileRead, ScopeFileWrite, ScopeFileManage,
	ScopeUserRead, ScopeUserWrite, ScopeUserManage, ScopeUserTransfer, ScopeUserPurge,
	ScopeTagManage,
	ScopeCommentWrite, ScopeCommentModerate,
	ScopeWebhookRead, ScopeWebhookWrite,
	ScopeConnectRead, ScopeConnectWrite,
	settingScope(setting.KeySystem, "read"), settingScope(setting.KeySystem, "write"),
	settingScope(setting.KeyStorage, "read"), settingScope(setting.KeyStorage, "write"),
	settingScope(setting.KeyS3, "read"), settingScope(setting.KeyS3, "write"),
	settingScope(setting.KeyOAuth2, "read"), settingScope(setting.KeyOAuth2, "write"),
	settingScope(setting.KeyPasskey, "read"), settingScope(setting.KeyPasskey, "write"),
	settingScope(setting.KeyCaptcha, "read"), settingScope(setting.KeyCaptcha, "write"),
	settingScope(setting.KeyComment, "read"), settingScope(setting.KeyComment, "write"),
	settingScope(setting.KeyNotification, "read"), settingScope(setting.KeyNotification, "write"),
	settingScope(setting.KeyMail, "read"), settingScope(setting.KeyMail, "write"),
	settingScope(setting.KeyEgress, "read"), settingScope(setting.KeyEgress, "write"),
	settingScope(setting.KeyBackup, "read"), settingScope(setting.KeyBackup, "write"),
}

// MCPScopes is the grant set an MCP client may request. It is the discovery
// documents' scopes_supported and the consent screen's menu; individual tools
// require a subset, so a role still bounds what a token can do.
var MCPScopes = []Scope{
	ScopeEchoRead, ScopeEchoWrite, ScopeEchoManage,
	ScopeFileRead, ScopeFileWrite,
	ScopeCommentWrite, ScopeCommentModerate,
	ScopeTagManage, ScopeWebhookRead, ScopeWebhookWrite, ScopeUserRead,
}

// MCPScopeStrings returns MCPScopes in wire order.
func MCPScopeStrings() []string {
	out := make([]string, 0, len(MCPScopes))
	for _, scope := range MCPScopes {
		out = append(out, string(scope))
	}
	return out
}

func settingScope(key, verb string) Scope {
	group := strings.TrimPrefix(key, "setting.")
	return Scope("setting." + group + ":" + verb)
}

// SettingScope returns the scope for one setting group and verb ("read" or
// "write").
func SettingScope(key, verb string) Scope { return settingScope(key, verb) }

// ScopesForRole is the only role→scope mapping. There is no scopes table and
// no role inheritance chain. An unknown role (including the empty role of an
// anonymous identity) holds nothing: the mapping must fail closed.
func ScopesForRole(role string) ScopeSet {
	member := ScopeSet{
		ScopeEchoRead:     {},
		ScopeEchoWrite:    {},
		ScopeFileRead:     {},
		ScopeFileWrite:    {},
		ScopeUserWrite:    {},
		ScopeCommentWrite: {},
	}
	switch role {
	case "member":
		return member
	case "admin":
		out := member.with()
		out[ScopeEchoManage] = struct{}{}
		out[ScopeFileManage] = struct{}{}
		out[ScopeUserRead] = struct{}{}
		out[ScopeUserManage] = struct{}{}
		out[ScopeTagManage] = struct{}{}
		out[ScopeCommentModerate] = struct{}{}
		out[ScopeWebhookRead] = struct{}{}
		out[ScopeWebhookWrite] = struct{}{}
		out[ScopeConnectRead] = struct{}{}
		out[ScopeConnectWrite] = struct{}{}
		for _, scope := range allScopes {
			if strings.HasPrefix(string(scope), "setting.") {
				out[scope] = struct{}{}
			}
		}
		return out
	case "owner":
		return ScopesForRole("admin").with(ScopeUserTransfer, ScopeUserPurge)
	}
	return ScopeSet{}
}

func (s ScopeSet) with(scopes ...Scope) ScopeSet {
	out := make(ScopeSet, len(s)+len(scopes))
	for scope := range s {
		out[scope] = struct{}{}
	}
	for _, scope := range scopes {
		out[scope] = struct{}{}
	}
	return out
}

// Intersect keeps only scopes granted by both sets. It is used for tokens,
// whose stored scopes must be re-checked against the user's live role.
func Intersect(a, b ScopeSet) ScopeSet {
	out := ScopeSet{}
	for scope := range a {
		if b.Has(scope) {
			out[scope] = struct{}{}
		}
	}
	return out
}

func ValidScope(scope Scope) bool {
	return slices.Contains(allScopes, scope)
}

// Scopes returns the set in canonical order for callers that need typed
// scopes rather than wire strings.
func (s ScopeSet) Scopes() []Scope {
	out := make([]Scope, 0, len(s))
	for _, scope := range allScopes {
		if s.Has(scope) {
			out = append(out, scope)
		}
	}
	return out
}

func (s ScopeSet) Add(scope Scope) { s[scope] = struct{}{} }
