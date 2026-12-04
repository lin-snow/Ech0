package auth

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/base64"
	"errors"
	"net/http"
	"net/url"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/lin-snow/ech0/internal/apierror"
	"github.com/lin-snow/ech0/internal/authn"
	"github.com/lin-snow/ech0/internal/authz"
	"github.com/lin-snow/ech0/internal/entity"
	"github.com/lin-snow/ech0/internal/ratelimit"
	"github.com/lin-snow/ech0/internal/repository"
)

const (
	oauthCodeTTL      = 5 * time.Minute
	oauthTokenTTL     = time.Hour
	oauthRefreshTTL   = 30 * 24 * time.Hour
	maxCredentialName = 64
)

type oauthGrant struct {
	client      resolvedClient
	redirectURI string
	state       string
	scopes      []string
	challenge   string
	resource    string
}

// oauthFailure is an authorization error. Once the client and redirect URI are
// validated, failures go back to the client as an OAuth error; before that,
// redirecting would be an open redirect, so they stay a JSON 400.
type oauthFailure struct {
	field       string
	redirectURI string
	state       string
	code        string
	description string
}

func (f *oauthFailure) write(w http.ResponseWriter, r *http.Request, issuer string) {
	if f.redirectURI == "" {
		apierror.Write(w, r, apierror.InvalidField(f.field, f.description))
		return
	}
	redirectOAuthError(w, r, f.redirectURI, f.state, f.code, f.description, issuer)
}

func (s *Server) oauthMetadata(w http.ResponseWriter, r *http.Request) {
	issuer, err := Issuer(s.settings, r)
	if err != nil {
		apierror.Write(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"issuer":                                         issuer,
		"authorization_endpoint":                         issuer + "/oauth/authorize",
		"token_endpoint":                                 issuer + "/oauth/token",
		"response_types_supported":                       []string{"code"},
		"grant_types_supported":                          []string{"authorization_code", "refresh_token"},
		"code_challenge_methods_supported":               []string{"S256"},
		"client_id_metadata_document_supported":          true,
		"authorization_response_iss_parameter_supported": true,
		"token_endpoint_auth_methods_supported":          []string{"none"},
		"scopes_supported":                               authz.MCPScopeStrings(),
	})
}

func (s *Server) oauthProtectedResource(w http.ResponseWriter, r *http.Request) {
	issuer, err := Issuer(s.settings, r)
	if err != nil {
		apierror.Write(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"resource":                 ResourceURL(issuer),
		"resource_name":            "Ech0 MCP",
		"authorization_servers":    []string{issuer},
		"bearer_methods_supported": []string{"header"},
		"scopes_supported":         authz.MCPScopeStrings(),
	})
}

// oauthAuthorize validates the request and renders the consent screen. It
// never issues a code: a top-level GET must not mint a credential.
func (s *Server) oauthAuthorize(w http.ResponseWriter, r *http.Request) {
	principal, err := authz.Require(r.Context(), authz.OAuthConsent)
	if err != nil {
		apierror.Write(w, r, err)
		return
	}
	if !s.limitUser(w, r, ratelimit.ScopeOAuthUser, principal.UserID().String()) {
		return
	}
	issuer, err := Issuer(s.settings, r)
	if err != nil {
		apierror.Write(w, r, err)
		return
	}
	grant, failure := s.resolveGrant(r.Context(), principal, r.URL.Query(), issuer)
	if failure != nil {
		failure.write(w, r, issuer)
		return
	}
	csrf, err := oauthRandom(32)
	if err != nil {
		apierror.Write(w, r, apierror.Internal(err))
		return
	}
	setConsentCookie(w, r, csrf)
	s.renderConsent(w, r, grant, csrf)
}

// oauthAuthorizeDecision spends the consent decision. Every parameter is
// revalidated from the form; the hidden fields are untrusted input.
func (s *Server) oauthAuthorizeDecision(w http.ResponseWriter, r *http.Request) {
	principal, err := authz.Require(r.Context(), authz.OAuthConsent)
	if err != nil {
		apierror.Write(w, r, err)
		return
	}
	if !s.limitUser(w, r, ratelimit.ScopeOAuthUser, principal.UserID().String()) {
		return
	}
	if err := r.ParseForm(); err != nil {
		apierror.Write(w, r, apierror.InvalidField("body", "body must be form encoded"))
		return
	}
	if !consentCookieMatches(r, r.PostForm.Get("csrf")) {
		apierror.Write(w, r, apierror.PermissionDenied(apierror.ReasonPermissionDenied, "consent form expired; reopen the authorization link"))
		return
	}
	issuer, err := Issuer(s.settings, r)
	if err != nil {
		apierror.Write(w, r, err)
		return
	}
	grant, failure := s.resolveGrant(r.Context(), principal, r.PostForm, issuer)
	if failure != nil {
		failure.write(w, r, issuer)
		return
	}
	clearConsentCookie(w, r)
	if r.PostForm.Get("decision") != "approve" {
		redirectOAuthError(w, r, grant.redirectURI, grant.state, "access_denied", "the user denied the request", issuer)
		return
	}
	code, err := oauthRandom(32)
	if err != nil {
		apierror.Write(w, r, apierror.Internal(err))
		return
	}
	now := time.Now().UTC()
	if err := s.codes.Create(r.Context(), repository.OAuthCode{
		CodeHash: authn.HashSecret(code), ClientID: grant.client.ID, UserID: principal.UserID(),
		RedirectURI: grant.redirectURI, Scopes: grant.scopes, Audience: ResourceURL(issuer),
		CodeChallenge: grant.challenge, ExpiresAt: now.Add(oauthCodeTTL), CreatedAt: now,
	}); err != nil {
		apierror.Write(w, r, err)
		return
	}
	redirectOAuthSuccess(w, r, grant.redirectURI, code, grant.state, issuer)
}

func (s *Server) resolveGrant(
	ctx context.Context,
	principal authz.Actor,
	values url.Values,
	issuer string,
) (*oauthGrant, *oauthFailure) {
	client, err := s.resolveOAuthClient(ctx, values.Get("client_id"))
	if err != nil {
		return nil, &oauthFailure{field: "client_id", code: "invalid_client", description: "unknown or invalid client"}
	}
	redirectURI := values.Get("redirect_uri")
	if !client.allowsRedirect(redirectURI) {
		return nil, &oauthFailure{field: "redirect_uri", code: "invalid_request", description: "is not registered for this client"}
	}
	fail := func(code, description string) (*oauthGrant, *oauthFailure) {
		return nil, &oauthFailure{
			redirectURI: redirectURI, state: values.Get("state"),
			code: code, description: description,
		}
	}
	if values.Get("response_type") != "code" {
		return fail("unsupported_response_type", "response_type must be code")
	}
	challenge := values.Get("code_challenge")
	if challenge == "" || values.Get("code_challenge_method") != "S256" {
		return fail("invalid_request", "S256 PKCE is required")
	}
	scopes, err := s.oauthScopes(values.Get("scope"), principal.Scopes())
	if err != nil {
		return fail("invalid_scope", "scope is not available to this account")
	}
	resource := values.Get("resource")
	if resource != "" && strings.TrimRight(resource, "/") != ResourceURL(issuer) {
		return fail("invalid_target", "resource does not identify this MCP server")
	}
	return &oauthGrant{
		client: client, redirectURI: redirectURI, state: values.Get("state"),
		scopes: scopes, challenge: challenge, resource: resource,
	}, nil
}

func (s *Server) oauthToken(w http.ResponseWriter, r *http.Request) {
	if _, ok := s.limitIP(w, r, ratelimit.ScopeAuthFlowIP); !ok {
		return
	}
	if err := r.ParseForm(); err != nil {
		writeOAuthError(w, "invalid_request", "body must be form encoded")
		return
	}
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("Pragma", "no-cache")
	switch r.PostForm.Get("grant_type") {
	case "authorization_code":
		s.oauthTokenCode(w, r)
	case "refresh_token":
		s.oauthTokenRefresh(w, r)
	default:
		writeOAuthError(w, "unsupported_grant_type", "grant_type must be authorization_code or refresh_token")
	}
}

func (s *Server) oauthTokenCode(w http.ResponseWriter, r *http.Request) {
	now := time.Now().UTC()
	hash := authn.HashSecret(r.PostForm.Get("code"))

	// Verify against a lookup before spending the code, so a bad verifier or
	// client cannot burn a code the legitimate client still owns.
	code, err := s.codes.Lookup(r.Context(), hash, now)
	if err != nil {
		writeOAuthError(w, "invalid_grant", "authorization code is invalid or expired")
		return
	}
	if r.PostForm.Get("client_id") != code.ClientID || r.PostForm.Get("redirect_uri") != code.RedirectURI {
		writeOAuthError(w, "invalid_grant", "client or redirect URI mismatch")
		return
	}
	if resource := r.PostForm.Get("resource"); resource != "" && strings.TrimRight(resource, "/") != code.Audience {
		writeOAuthError(w, "invalid_target", "resource does not match the authorization request")
		return
	}
	client, err := s.resolveOAuthClient(r.Context(), code.ClientID)
	if err != nil {
		writeOAuthErrorStatus(w, http.StatusUnauthorized, "invalid_client", "client is invalid")
		return
	}
	if rejectsClientAuthentication(r) {
		writeOAuthErrorStatus(w, http.StatusUnauthorized, "invalid_client", "this client must use token_endpoint_auth_method=none")
		return
	}
	verifier := r.PostForm.Get("code_verifier")
	sum := sha256.Sum256([]byte(verifier))
	expected := base64.RawURLEncoding.EncodeToString(sum[:])
	if subtle.ConstantTimeCompare([]byte(expected), []byte(code.CodeChallenge)) != 1 {
		writeOAuthError(w, "invalid_grant", "PKCE verification failed")
		return
	}
	if _, err := s.codes.Consume(r.Context(), hash, now); err != nil {
		writeOAuthError(w, "invalid_grant", "authorization code is invalid or expired")
		return
	}
	secret, credential, err := s.auth.IssueTokenForUser(
		r.Context(), code.UserID, credentialName(client.Name), code.Scopes, code.Audience, oauthTokenTTL,
	)
	if err != nil {
		apierror.Write(w, r, err)
		return
	}
	refreshSecret, _, err := s.newRefresh(r, code.ClientID, code.UserID, credential.Scopes, code.Audience)
	if err != nil {
		apierror.Write(w, r, err)
		return
	}
	writeToken(w, secret, refreshSecret, credential.Scopes)
}

func (s *Server) oauthTokenRefresh(w http.ResponseWriter, r *http.Request) {
	raw := r.PostForm.Get("refresh_token")
	clientID := r.PostForm.Get("client_id")
	if raw == "" || clientID == "" {
		writeOAuthError(w, "invalid_request", "refresh_token and client_id are required")
		return
	}
	nextSecret, err := oauthRandom(32)
	if err != nil {
		apierror.Write(w, r, apierror.Internal(err))
		return
	}
	now := time.Now().UTC()
	next := repository.OAuthRefreshToken{
		TokenHash: authn.HashSecret(nextSecret),
		ExpiresAt: now.Add(oauthRefreshTTL),
		CreatedAt: now,
	}
	old, err := s.refresh.Rotate(r.Context(), authn.HashSecret(raw), now, next)
	if errors.Is(err, repository.ErrOAuthReuse) {
		writeOAuthError(w, "invalid_grant", "refresh token reuse detected")
		return
	}
	if err != nil {
		writeOAuthError(w, "invalid_grant", "refresh token is invalid or expired")
		return
	}
	if old.ClientID != clientID {
		_ = s.refresh.RevokeFamily(r.Context(), old.FamilyID)
		writeOAuthError(w, "invalid_grant", "client mismatch")
		return
	}
	client, err := s.resolveOAuthClient(r.Context(), old.ClientID)
	if err != nil {
		_ = s.refresh.RevokeFamily(r.Context(), old.FamilyID)
		writeOAuthErrorStatus(w, http.StatusUnauthorized, "invalid_client", "client is invalid")
		return
	}
	if rejectsClientAuthentication(r) {
		_ = s.refresh.RevokeFamily(r.Context(), old.FamilyID)
		writeOAuthErrorStatus(w, http.StatusUnauthorized, "invalid_client", "this client must use token_endpoint_auth_method=none")
		return
	}
	scopes := old.Scopes
	if requested := r.PostForm.Get("scope"); requested != "" {
		granted := authz.ScopeSet{}
		for _, value := range old.Scopes {
			granted.Add(authz.Scope(value))
		}
		scopes, err = s.oauthScopes(requested, granted)
		if err != nil {
			_ = s.refresh.RevokeFamily(r.Context(), old.FamilyID)
			writeOAuthError(w, "invalid_scope", "refresh scope must be a subset of the original grant")
			return
		}
	}
	secret, credential, err := s.auth.IssueTokenForUser(
		r.Context(), old.UserID, credentialName(client.Name), scopes, old.Audience, oauthTokenTTL,
	)
	if err != nil {
		_ = s.refresh.RevokeFamily(r.Context(), old.FamilyID)
		apierror.Write(w, r, err)
		return
	}
	writeToken(w, secret, nextSecret, credential.Scopes)
}

func (s *Server) newRefresh(
	r *http.Request,
	clientID string,
	userID entity.UserID,
	scopes []string,
	audience string,
) (string, string, error) {
	secret, err := oauthRandom(32)
	if err != nil {
		return "", "", apierror.Internal(err)
	}
	family, err := oauthRandom(16)
	if err != nil {
		return "", "", apierror.Internal(err)
	}
	now := time.Now().UTC()
	if err := s.refresh.Create(r.Context(), repository.OAuthRefreshToken{
		TokenHash: authn.HashSecret(secret), FamilyID: family,
		ClientID: clientID, UserID: userID, Scopes: scopes, Audience: audience,
		ExpiresAt: now.Add(oauthRefreshTTL), CreatedAt: now,
	}); err != nil {
		return "", "", err
	}
	return secret, family, nil
}

func writeToken(w http.ResponseWriter, access, refresh string, scopes []string) {
	writeJSON(w, http.StatusOK, map[string]any{
		"access_token":  access,
		"refresh_token": refresh,
		"token_type":    "Bearer",
		"expires_in":    int64(oauthTokenTTL.Seconds()),
		"scope":         strings.Join(scopes, " "),
	})
}

func writeOAuthError(w http.ResponseWriter, code, description string) {
	writeOAuthErrorStatus(w, http.StatusBadRequest, code, description)
}

func writeOAuthErrorStatus(w http.ResponseWriter, status int, code, description string) {
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("Pragma", "no-cache")
	writeJSON(w, status, map[string]any{
		"error":             code,
		"error_description": description,
	})
}

func (s *Server) oauthScopes(raw string, granted authz.ScopeSet) ([]string, error) {
	values := strings.Fields(raw)
	if len(values) == 0 {
		values = []string{string(authz.ScopeEchoRead)}
	}
	out := make([]string, 0, len(values))
	for _, value := range values {
		scope := authz.Scope(value)
		if !authz.ValidScope(scope) || !granted.Has(scope) {
			return nil, apierror.PermissionDenied(apierror.ReasonPermissionDenied, "scope not granted")
		}
		out = append(out, value)
	}
	return out, nil
}

// credentialName labels the issued token in the account's credential list.
// The client name is untrusted, but it is stored and rendered, never executed.
func credentialName(clientName string) string {
	name := strings.TrimSpace(clientName)
	if name == "" {
		return "MCP client"
	}
	name = "MCP: " + name
	if utf8.RuneCountInString(name) <= maxCredentialName {
		return name
	}
	return string([]rune(name)[:maxCredentialName])
}

func redirectOAuthSuccess(w http.ResponseWriter, r *http.Request, redirectURI, code, state, issuer string) {
	target, err := url.Parse(redirectURI)
	if err != nil {
		apierror.Write(w, r, apierror.InvalidField("redirect_uri", "must be an absolute URL"))
		return
	}
	values := target.Query()
	values.Set("code", code)
	if state != "" {
		values.Set("state", state)
	}
	values.Set("iss", issuer)
	target.RawQuery = values.Encode()
	http.Redirect(w, r, target.String(), http.StatusFound)
}

func redirectOAuthError(w http.ResponseWriter, r *http.Request, redirectURI, state, code, description, issuer string) {
	target, err := url.Parse(redirectURI)
	if err != nil {
		apierror.Write(w, r, apierror.InvalidField("redirect_uri", "must be an absolute URL"))
		return
	}
	values := target.Query()
	values.Set("error", code)
	if description != "" {
		values.Set("error_description", description)
	}
	if state != "" {
		values.Set("state", state)
	}
	values.Set("iss", issuer)
	target.RawQuery = values.Encode()
	http.Redirect(w, r, target.String(), http.StatusFound)
}

func oauthRandom(size int) (string, error) {
	buf := make([]byte, size)
	if _, err := rand.Read(buf); err != nil {
		return "", err
	}
	return base64.RawURLEncoding.EncodeToString(buf), nil
}
