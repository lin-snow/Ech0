package auth

import (
	"bytes"
	"crypto/subtle"
	"html/template"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/lin-snow/ech0/internal/apierror"
	"github.com/lin-snow/ech0/internal/auth/authz"
)

// The consent screen is a server-rendered page: the browser already carries
// the session cookie, and a JSON API would only add a second origin to defend.
const (
	consentCookieName = "ech0_oauth_consent"
	consentCookieTTL  = 10 * time.Minute
)

type consentScope struct {
	Name        string
	Description string
}

type consentPage struct {
	ClientName   string
	RedirectHost string
	Scopes       []consentScope
	CSRF         string
	ClientID     string
	RedirectURI  string
	State        string
	Scope        string
	Resource     string
	Challenge    string
}

var consentTemplate = template.Must(template.New("consent").Parse(`<!doctype html>
<html lang="en">
<head>
<meta charset="utf-8">
<meta name="viewport" content="width=device-width, initial-scale=1">
<title>Authorize · Ech0</title>
<style>
:root{color-scheme:light dark}
*{box-sizing:border-box}
body{margin:0;min-height:100vh;display:grid;place-items:center;background:Canvas;color:CanvasText;font:15px/1.5 ui-sans-serif,system-ui,-apple-system,"Segoe UI",sans-serif}
main{width:min(440px,calc(100vw - 32px));padding:28px;border:1px solid color-mix(in srgb,CanvasText 16%,transparent);border-radius:14px;background:Canvas}
h1{margin:0 0 6px;font-size:20px;letter-spacing:-.01em}
p{margin:0 0 16px}
.muted{color:color-mix(in srgb,CanvasText 62%,transparent);font-size:13px}
.client{font-weight:600}
ul{list-style:none;padding:0;margin:0 0 20px;display:grid;gap:8px}
li{display:grid;gap:2px;padding:10px 12px;border-radius:10px;background:color-mix(in srgb,CanvasText 6%,transparent)}
code{font:12px/1.4 ui-monospace,SFMono-Regular,Menlo,monospace}
.actions{display:flex;gap:10px;justify-content:flex-end}
button{font:inherit;padding:9px 16px;border-radius:9px;border:1px solid transparent;cursor:pointer}
.approve{background:AccentColor;color:AccentColorText}
.deny{background:transparent;color:CanvasText;border-color:color-mix(in srgb,CanvasText 25%,transparent)}
</style>
</head>
<body>
<main>
<h1>Authorize access</h1>
<p><span class="client">{{.ClientName}}</span> wants to connect to this Ech0 instance.</p>
<p class="muted">Redirects to <code>{{.RedirectHost}}</code></p>
<ul>{{range .Scopes}}<li><code>{{.Name}}</code><span class="muted">{{.Description}}</span></li>{{end}}</ul>
<form method="post" action="/oauth/authorize">
<input type="hidden" name="csrf" value="{{.CSRF}}">
<input type="hidden" name="client_id" value="{{.ClientID}}">
<input type="hidden" name="redirect_uri" value="{{.RedirectURI}}">
<input type="hidden" name="response_type" value="code">
<input type="hidden" name="code_challenge" value="{{.Challenge}}">
<input type="hidden" name="code_challenge_method" value="S256">
<input type="hidden" name="scope" value="{{.Scope}}">
{{if .State}}<input type="hidden" name="state" value="{{.State}}">{{end}}
{{if .Resource}}<input type="hidden" name="resource" value="{{.Resource}}">{{end}}
<div class="actions">
<button class="deny" type="submit" name="decision" value="deny">Deny</button>
<button class="approve" type="submit" name="decision" value="approve">Authorize</button>
</div>
</form>
</main>
</body>
</html>`))

var scopeDescriptions = map[authz.Scope]string{
	authz.ScopeEchoRead:        "Read the timeline",
	authz.ScopeEchoWrite:       "Create and edit your posts; react",
	authz.ScopeEchoManage:      "Delete any public or login-only post",
	authz.ScopeFileRead:        "List files and read their metadata",
	authz.ScopeFileWrite:       "Upload, attach, rename, and delete your files",
	authz.ScopeFileManage:      "Manage any file",
	authz.ScopeCommentWrite:    "Comment as your account and delete your comments",
	authz.ScopeCommentModerate: "Review and delete any comment",
	authz.ScopeTagManage:       "Delete tags",
	authz.ScopeWebhookRead:     "List webhooks",
	authz.ScopeWebhookWrite:    "Create, test, and delete webhooks",
	authz.ScopeUserRead:        "List accounts",
}

func (s *Server) renderConsent(w http.ResponseWriter, r *http.Request, grant *oauthGrant, csrf string) {
	host := grant.redirectURI
	if parsed, err := url.Parse(grant.redirectURI); err == nil && parsed.Host != "" {
		host = parsed.Host
	}
	data := consentPage{
		ClientName:   grant.client.Name,
		RedirectHost: host,
		Scopes:       make([]consentScope, 0, len(grant.scopes)),
		CSRF:         csrf,
		ClientID:     grant.client.ID,
		RedirectURI:  grant.redirectURI,
		State:        grant.state,
		Scope:        strings.Join(grant.scopes, " "),
		Resource:     grant.resource,
		Challenge:    grant.challenge,
	}
	for _, scope := range grant.scopes {
		description := scopeDescriptions[authz.Scope(scope)]
		if description == "" {
			description = "Access granted by this instance"
		}
		data.Scopes = append(data.Scopes, consentScope{Name: scope, Description: description})
	}

	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("X-Frame-Options", "DENY")
	w.Header().Set("Referrer-Policy", "no-referrer")
	w.Header().Set("Content-Security-Policy", "default-src 'none'; style-src 'unsafe-inline'; form-action 'self'; base-uri 'none'; frame-ancestors 'none'")
	var page bytes.Buffer
	if err := consentTemplate.Execute(&page, data); err != nil {
		apierror.Write(w, r, apierror.Internal(err))
		return
	}
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write(page.Bytes())
}

func setConsentCookie(w http.ResponseWriter, r *http.Request, value string) {
	http.SetCookie(w, &http.Cookie{
		Name:     consentCookieName,
		Value:    value,
		Path:     "/oauth",
		HttpOnly: true,
		Secure:   secureRequest(r),
		SameSite: http.SameSiteLaxMode,
		MaxAge:   int(consentCookieTTL / time.Second),
	})
}

func clearConsentCookie(w http.ResponseWriter, r *http.Request) {
	http.SetCookie(w, &http.Cookie{
		Name:     consentCookieName,
		Value:    "",
		Path:     "/oauth",
		HttpOnly: true,
		Secure:   secureRequest(r),
		SameSite: http.SameSiteLaxMode,
		MaxAge:   -1,
		Expires:  time.Unix(1, 0),
	})
}

// consentCookieMatches implements the double-submit check. SameSite=Lax keeps
// the cookie off cross-site POSTs, and the Origin check in the shared chain
// rejects them independently.
func consentCookieMatches(r *http.Request, submitted string) bool {
	if submitted == "" {
		return false
	}
	cookie, err := r.Cookie(consentCookieName)
	if err != nil || cookie.Value == "" {
		return false
	}
	return subtle.ConstantTimeCompare([]byte(cookie.Value), []byte(submitted)) == 1
}

func secureRequest(r *http.Request) bool {
	if r.TLS != nil {
		return true
	}
	return strings.EqualFold(r.Header.Get("X-Forwarded-Proto"), "https")
}
