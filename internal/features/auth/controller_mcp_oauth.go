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
	"github.com/lin-snow/ech0/internal/auth/authn"
	"github.com/lin-snow/ech0/internal/auth/authn/cimd"
	"github.com/lin-snow/ech0/internal/auth/authz"
	"github.com/lin-snow/ech0/internal/entity"
	"github.com/lin-snow/ech0/internal/ratelimit"
)

const (
	oauthCodeTTL      = 5 * time.Minute
	oauthTokenTTL     = time.Hour
	oauthRefreshTTL   = 30 * 24 * time.Hour
	maxCredentialName = 64
	// deviceGrantType is RFC 8628's device authorization grant.
	deviceGrantType = "urn:ietf:params:oauth:grant-type:device_code"
)

// authorizationServerMetadata is the RFC 8414 document. It is a struct rather
// than a map so a missing or renamed field fails the golden test.
type authorizationServerMetadata struct {
	Issuer                                     string   `json:"issuer"`
	AuthorizationEndpoint                      string   `json:"authorization_endpoint"`
	TokenEndpoint                              string   `json:"token_endpoint"`
	DeviceAuthorizationEndpoint                string   `json:"device_authorization_endpoint"`
	RevocationEndpoint                         string   `json:"revocation_endpoint"`
	ResponseTypesSupported                     []string `json:"response_types_supported"`
	GrantTypesSupported                        []string `json:"grant_types_supported"`
	CodeChallengeMethodsSupported              []string `json:"code_challenge_methods_supported"`
	ClientIDMetadataDocumentSupported          bool     `json:"client_id_metadata_document_supported"`
	AuthorizationResponseISSParameterSupported bool     `json:"authorization_response_iss_parameter_supported"`
	TokenEndpointAuthMethodsSupported          []string `json:"token_endpoint_auth_methods_supported"`
	RevocationEndpointAuthMethodsSupported     []string `json:"revocation_endpoint_auth_methods_supported"`
	ScopesSupported                            []string `json:"scopes_supported"`
}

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

// oauthRequestParams are the authorization parameters worth carrying across a
// sign-in. Anything else in the form is dropped rather than forwarded.
var oauthRequestParams = []string{
	"client_id", "redirect_uri", "response_type",
	"state", "scope", "resource",
	"code_challenge", "code_challenge_method",
}

// authorizeRequestPath rebuilds the consent GET from a decision form.
func authorizeRequestPath(values url.Values) string {
	query := url.Values{}
	for _, key := range oauthRequestParams {
		if value := values.Get(key); value != "" {
			query.Set(key, value)
		}
	}
	return "/oauth/authorize?" + query.Encode()
}

// unauthenticated reports whether the refusal is the absence of a session, as
// opposed to a valid session that lacks the scope.
func unauthenticated(err error) bool {
	denial, ok := errors.AsType[*authz.DenialError](err)
	return ok && denial.Reason == authz.ReasonUnauthenticated
}

// redirectToLogin hands the browser to the SPA sign-in page and keeps a local
// path to resume after login. Off-site targets are discarded.
func redirectToLogin(w http.ResponseWriter, r *http.Request, target string) {
	if !strings.HasPrefix(target, "/") || strings.HasPrefix(target, "//") {
		target = "/"
	}
	http.Redirect(w, r, "/auth?redirect="+url.QueryEscape(target), http.StatusFound)
}

func (s *Server) oauthMetadata(w http.ResponseWriter, r *http.Request) {
	issuer, err := Issuer(s.settings, r)
	if err != nil {
		apierror.Write(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, authorizationServerMetadata{
		Issuer:                                     issuer,
		AuthorizationEndpoint:                      issuer + "/oauth/authorize",
		TokenEndpoint:                              issuer + "/oauth/token",
		DeviceAuthorizationEndpoint:                issuer + "/oauth/device_authorization",
		RevocationEndpoint:                         issuer + "/oauth/revoke",
		ResponseTypesSupported:                     []string{"code"},
		GrantTypesSupported:                        []string{"authorization_code", "refresh_token", deviceGrantType},
		CodeChallengeMethodsSupported:              []string{"S256"},
		ClientIDMetadataDocumentSupported:          true,
		AuthorizationResponseISSParameterSupported: true,
		TokenEndpointAuthMethodsSupported:          []string{"none"},
		RevocationEndpointAuthMethodsSupported:     []string{"none"},
		ScopesSupported:                            authz.MCPScopeStrings(),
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
		if unauthenticated(err) {
			redirectToLogin(w, r, r.URL.RequestURI())
			return
		}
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
		if unauthenticated(err) {
			// A POST cannot be replayed after login. Rebuild the consent
			// request as a GET from the untrusted hidden fields; the resumed
			// GET revalidates every parameter against the client registry.
			_ = r.ParseForm()
			redirectToLogin(w, r, authorizeRequestPath(r.PostForm))
			return
		}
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
	if err := s.grants.CreateCode(r.Context(), OAuthCode{
		CodeHash: authn.HashSecret(code), ClientID: grant.client.ID, UserID: principal.UserID(),
		RedirectURI: grant.redirectURI, Scopes: grant.scopes, Audience: oauthAudience(issuer, grant.resource),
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
	if !client.allowsRedirect(redirectURI) || !isValidRedirectURI(redirectURI) {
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
	case deviceGrantType:
		s.oauthTokenDevice(w, r)
	default:
		writeOAuthError(w, "unsupported_grant_type", "grant_type is not supported")
	}
}

func (s *Server) oauthTokenCode(w http.ResponseWriter, r *http.Request) {
	now := time.Now().UTC()
	hash := authn.HashSecret(r.PostForm.Get("code"))

	// Verify against a lookup before spending the code, so a bad verifier or
	// client cannot burn a code the legitimate client still owns.
	code, err := s.grants.LookupCode(r.Context(), hash, now)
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
	if _, err := s.grants.ConsumeCode(r.Context(), hash, now); err != nil {
		writeOAuthError(w, "invalid_grant", "authorization code is invalid or expired")
		return
	}
	secret, credential, err := s.auth.IssueTokenForUser(
		r.Context(), code.UserID, credentialName(client.Name), code.ClientID, code.Scopes, code.Audience, oauthTokenTTL,
	)
	if err != nil {
		apierror.Write(w, r, err)
		return
	}
	refreshSecret, err := s.newRefresh(r, code.ClientID, code.UserID, credential.Scopes, code.Audience)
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
	next := OAuthRefreshToken{
		TokenHash: authn.HashSecret(nextSecret),
		ExpiresAt: now.Add(oauthRefreshTTL),
		CreatedAt: now,
	}
	old, err := s.grants.RotateRefresh(r.Context(), authn.HashSecret(raw), now, next)
	if errors.Is(err, ErrOAuthReuse) {
		writeOAuthError(w, "invalid_grant", "refresh token reuse detected")
		return
	}
	if err != nil {
		writeOAuthError(w, "invalid_grant", "refresh token is invalid or expired")
		return
	}
	if old.ClientID != clientID {
		_ = s.grants.RevokeFamily(r.Context(), old.FamilyID, now)
		writeOAuthError(w, "invalid_grant", "client mismatch")
		return
	}
	client, err := s.resolveOAuthClient(r.Context(), old.ClientID)
	if err != nil {
		_ = s.grants.RevokeFamily(r.Context(), old.FamilyID, now)
		writeOAuthErrorStatus(w, http.StatusUnauthorized, "invalid_client", "client is invalid")
		return
	}
	if rejectsClientAuthentication(r) {
		_ = s.grants.RevokeFamily(r.Context(), old.FamilyID, now)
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
			_ = s.grants.RevokeFamily(r.Context(), old.FamilyID, now)
			writeOAuthError(w, "invalid_scope", "refresh scope must be a subset of the original grant")
			return
		}
	}
	secret, credential, err := s.auth.IssueTokenForUser(
		r.Context(), old.UserID, credentialName(client.Name), old.ClientID, scopes, old.Audience, oauthTokenTTL,
	)
	if err != nil {
		_ = s.grants.RevokeFamily(r.Context(), old.FamilyID, now)
		apierror.Write(w, r, err)
		return
	}
	writeToken(w, secret, nextSecret, credential.Scopes)
}

// oauthDeviceAuthorization starts RFC 8628's device flow for a registered
// client. The device code is bound to that client and can only be redeemed by
// it at the token endpoint.
func (s *Server) oauthDeviceAuthorization(w http.ResponseWriter, r *http.Request) {
	flowTicket, ok := s.limitIP(w, r, ratelimit.ScopeAuthFlowIP)
	if !ok {
		return
	}
	if _, ok := s.limitIP(w, r, ratelimit.ScopeDeviceStartIP); !ok {
		flowTicket.Cancel()
		return
	}
	if err := r.ParseForm(); err != nil {
		writeOAuthError(w, "invalid_request", "body must be form encoded")
		return
	}
	clientID := strings.TrimSpace(r.PostForm.Get("client_id"))
	if clientID == "" {
		writeOAuthError(w, "invalid_request", "client_id is required")
		return
	}
	client, err := s.resolveOAuthClient(r.Context(), clientID)
	if err != nil {
		writeOAuthErrorStatus(w, http.StatusUnauthorized, "invalid_client", "unknown or invalid client")
		return
	}
	if rejectsClientAuthentication(r) {
		writeOAuthErrorStatus(w, http.StatusUnauthorized, "invalid_client", "this client must use token_endpoint_auth_method=none")
		return
	}
	scopes, ok := oauthRequestedScopes(r.PostForm.Get("scope"))
	if !ok {
		writeOAuthError(w, "invalid_scope", "scope contains an unknown scope")
		return
	}
	audience := "device"
	if resource := r.PostForm.Get("resource"); resource != "" {
		issuer, err := Issuer(s.settings, r)
		if err != nil {
			apierror.Write(w, r, err)
			return
		}
		if strings.TrimRight(resource, "/") != ResourceURL(issuer) {
			writeOAuthError(w, "invalid_target", "resource does not identify this MCP server")
			return
		}
		audience = strings.TrimRight(resource, "/")
	}
	start, err := s.device.Start(r.Context(), client.ID, scopes, audience)
	if err != nil {
		apierror.Write(w, r, err)
		return
	}
	complete, err := url.Parse(start.VerificationURI)
	if err != nil {
		apierror.Write(w, r, apierror.Internal(err))
		return
	}
	query := complete.Query()
	query.Set("user_code", start.UserCode)
	complete.RawQuery = query.Encode()
	writeJSON(w, http.StatusOK, map[string]any{
		"device_code":               start.DeviceCode,
		"user_code":                 start.UserCode,
		"verification_uri":          start.VerificationURI,
		"verification_uri_complete": complete.String(),
		"expires_in":                start.ExpiresIn,
		"interval":                  start.Interval,
	})
}

// oauthTokenDevice redeems an approved device code. Pending polls are OAuth
// errors, not transport failures, so RFC 8628 clients can back off.
func (s *Server) oauthTokenDevice(w http.ResponseWriter, r *http.Request) {
	deviceCode := r.PostForm.Get("device_code")
	clientID := r.PostForm.Get("client_id")
	if deviceCode == "" || clientID == "" {
		writeOAuthError(w, "invalid_request", "device_code and client_id are required")
		return
	}
	if _, err := s.resolveOAuthClient(r.Context(), clientID); err != nil {
		writeOAuthErrorStatus(w, http.StatusUnauthorized, "invalid_client", "unknown or invalid client")
		return
	}
	if rejectsClientAuthentication(r) {
		writeOAuthErrorStatus(w, http.StatusUnauthorized, "invalid_client", "this client must use token_endpoint_auth_method=none")
		return
	}
	poll, err := s.device.Grant(r.Context(), deviceCode, clientID)
	if err != nil {
		writeOAuthError(w, "invalid_grant", "device code is invalid")
		return
	}
	switch poll.Status {
	case "authorization_pending":
		writeOAuthError(w, "authorization_pending", "the user has not approved the device yet")
		return
	case "slow_down":
		writeOAuthError(w, "slow_down", "poll less frequently")
		return
	case "expired":
		writeOAuthError(w, "expired_token", "device code expired")
		return
	case "consumed":
		writeOAuthError(w, "invalid_grant", "device code was already redeemed")
		return
	}
	credential := poll.Credential
	refreshSecret, err := s.newRefresh(r, clientID, credential.UserID, credential.Scopes, credential.Audience)
	if err != nil {
		apierror.Write(w, r, err)
		return
	}
	writeToken(w, poll.Token, refreshSecret, credential.Scopes)
}

// oauthRevoke implements RFC 7009. Unknown tokens answer 200 so the endpoint
// cannot be used to probe which secrets exist.
func (s *Server) oauthRevoke(w http.ResponseWriter, r *http.Request) {
	if _, ok := s.limitIP(w, r, ratelimit.ScopeAuthFlowIP); !ok {
		return
	}
	if err := r.ParseForm(); err != nil {
		writeOAuthError(w, "invalid_request", "body must be form encoded")
		return
	}
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("Pragma", "no-cache")
	raw := r.PostForm.Get("token")
	if raw == "" {
		writeOAuthError(w, "invalid_request", "token is required")
		return
	}
	clientID := r.PostForm.Get("client_id")
	hint := r.PostForm.Get("token_type_hint")
	now := time.Now().UTC()
	if hint != "refresh_token" {
		record, found, err := s.auth.LookupToken(r.Context(), raw)
		if err != nil {
			apierror.Write(w, r, err)
			return
		}
		if found {
			if record.ClientID != "" && record.ClientID != clientID {
				writeOAuthErrorStatus(w, http.StatusUnauthorized, "invalid_client", "token was not issued to this client")
				return
			}
			if err := s.auth.RevokeRecord(r.Context(), record); err != nil {
				apierror.Write(w, r, err)
				return
			}
			w.WriteHeader(http.StatusOK)
			return
		}
	}
	if hint != "access_token" {
		token, err := s.grants.LookupRefresh(r.Context(), authn.HashSecret(raw))
		if err != nil {
			if errors.Is(err, entity.ErrNotFound) {
				w.WriteHeader(http.StatusOK)
				return
			}
			apierror.Write(w, r, err)
			return
		}
		if token.ClientID != clientID {
			writeOAuthErrorStatus(w, http.StatusUnauthorized, "invalid_client", "token was not issued to this client")
			return
		}
		if token.Status == "active" || token.Status == "rotated" {
			if err := s.grants.RevokeFamily(r.Context(), token.FamilyID, now); err != nil {
				apierror.Write(w, r, err)
				return
			}
			if err := s.grants.RevokeByClient(r.Context(), token.UserID, token.ClientID, now); err != nil {
				apierror.Write(w, r, err)
				return
			}
			if err := s.auth.RevokeClientTokens(r.Context(), token.UserID, token.ClientID); err != nil {
				apierror.Write(w, r, err)
				return
			}
		}
	}
	w.WriteHeader(http.StatusOK)
}

// oauthAudience is the token audience for an authorization request. A client
// that names a resource gets exactly that value; it was already validated
// against this deployment's MCP resource URL.
func oauthAudience(issuer, resource string) string {
	if resource != "" {
		return strings.TrimRight(resource, "/")
	}
	return ResourceURL(issuer)
}

// oauthRequestedScopes validates a device-flow scope string against the scope
// catalog. The account's role still bounds what approval can grant.
func oauthRequestedScopes(raw string) ([]string, bool) {
	values := strings.Fields(raw)
	if len(values) == 0 {
		values = []string{string(authz.ScopeEchoRead)}
	}
	out := authz.ScopeSet{}
	for _, value := range values {
		scope := authz.Scope(value)
		if !authz.ValidScope(scope) {
			return nil, false
		}
		out.Add(scope)
	}
	return out.List(), true
}

func (s *Server) newRefresh(
	r *http.Request,
	clientID string,
	userID entity.UserID,
	scopes []string,
	audience string,
) (string, error) {
	secret, err := oauthRandom(32)
	if err != nil {
		return "", apierror.Internal(err)
	}
	family, err := oauthRandom(16)
	if err != nil {
		return "", apierror.Internal(err)
	}
	now := time.Now().UTC()
	if err := s.grants.CreateRefresh(r.Context(), OAuthRefreshToken{
		TokenHash: authn.HashSecret(secret), FamilyID: family,
		ClientID: clientID, UserID: userID, Scopes: scopes, Audience: audience,
		ExpiresAt: now.Add(oauthRefreshTTL), CreatedAt: now,
	}); err != nil {
		return "", err
	}
	return secret, nil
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
	out := authz.ScopeSet{}
	for _, value := range values {
		scope := authz.Scope(value)
		if !authz.ValidScope(scope) || !granted.Has(scope) {
			return nil, apierror.PermissionDenied(apierror.ReasonPermissionDenied, "scope not granted")
		}
		out.Add(scope)
	}
	return out.List(), nil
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
	location := target.String()
	if !isValidRedirectURI(location) {
		apierror.Write(w, r, apierror.InvalidField("redirect_uri", "must be a safe redirect URI"))
		return
	}
	http.Redirect(w, r, location, http.StatusFound)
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
	location := target.String()
	if !isValidRedirectURI(location) {
		apierror.Write(w, r, apierror.InvalidField("redirect_uri", "must be a safe redirect URI"))
		return
	}
	http.Redirect(w, r, location, http.StatusFound)
}

// isValidRedirectURI reports whether raw is an absolute http(s) redirect target
// without userinfo or a fragment; plain http is allowed only on loopback.
func isValidRedirectURI(raw string) bool {
	return cimd.ValidateRedirectURI(raw) == nil
}

func oauthRandom(size int) (string, error) {
	buf := make([]byte, size)
	if _, err := rand.Read(buf); err != nil {
		return "", err
	}
	return base64.RawURLEncoding.EncodeToString(buf), nil
}
