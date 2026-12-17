package auth

import (
	"net/http"

	"github.com/lin-snow/ech0/internal/auth/authn"
	"github.com/lin-snow/ech0/internal/auth/authn/cimd"
	"github.com/lin-snow/ech0/internal/ratelimit"
)

// Server owns the hand-written auth routes. Cookie-setting endpoints cannot go
// through the gRPC gateway server adapters, so the JSON surface lives here
// while proto keeps the contract and OpenAPI.
type Server struct {
	auth       *AuthService
	limiter    ratelimit.Limiter
	ipv6Prefix int
	passkey    *PasskeyService
	device     *DeviceService
	oauth      *OAuthLoginService
	grants     *OAuthGrantService
	settings   Settings
	cookie     authn.Cookie
	cimd       *cimd.Resolver
	captcha    Captcha
}

func New(
	authSvc *AuthService,
	passkeySvc *PasskeyService,
	deviceSvc *DeviceService,
	oauthSvc *OAuthLoginService,
	grants *OAuthGrantService,
	settings Settings,
	limiter ratelimit.Limiter,
	ipv6Prefix int,
	captcha Captcha,
	cimdClient *http.Client,
) *Server {
	return &Server{
		auth: authSvc, passkey: passkeySvc, device: deviceSvc,
		oauth: oauthSvc, grants: grants,
		limiter: limiter, ipv6Prefix: ipv6Prefix,
		settings: settings, cookie: authn.NewCookie(),
		cimd:    cimd.NewResolver(cimd.Options{Client: cimdClient}),
		captcha: captcha,
	}
}

func (s *Server) Register(mux *http.ServeMux) error {
	if s.auth == nil {
		return nil
	}
	mux.HandleFunc("POST /api/v1/auth/register", s.register)
	mux.HandleFunc("POST /api/v1/auth/login", s.login)
	mux.HandleFunc("POST /api/v1/auth/logout", s.logout)
	mux.HandleFunc("GET /api/v1/auth/session", s.session)
	mux.HandleFunc("POST /api/v1/auth/password", s.changePassword)
	mux.HandleFunc("POST /api/v1/auth/reauth", s.reauth)
	mux.HandleFunc("GET /api/v1/auth/credentials", s.listCredentials)
	mux.HandleFunc("POST /api/v1/auth/tokens", s.createToken)
	mux.HandleFunc("DELETE /api/v1/auth/credentials", s.revokeOtherSessions)
	mux.HandleFunc("DELETE /api/v1/auth/credentials/{id}", s.revokeCredential)
	mux.HandleFunc("GET /api/v1/auth/methods", s.methods)
	if s.passkey != nil {
		mux.HandleFunc("POST /api/v1/auth/passkey/register:begin", s.passkeyRegisterBegin)
		mux.HandleFunc("POST /api/v1/auth/passkey/register:finish", s.passkeyRegisterFinish)
		mux.HandleFunc("POST /api/v1/auth/passkey/login:begin", s.passkeyLoginBegin)
		mux.HandleFunc("POST /api/v1/auth/passkey/login:finish", s.passkeyLoginFinish)
		mux.HandleFunc("POST /api/v1/auth/reauth/passkey:begin", s.passkeyReauthBegin)
		mux.HandleFunc("POST /api/v1/auth/reauth/passkey:finish", s.passkeyReauthFinish)
		mux.HandleFunc("GET /api/v1/auth/passkeys", s.passkeyList)
		mux.HandleFunc("PATCH /api/v1/auth/passkeys/{id}", s.passkeyRename)
		mux.HandleFunc("DELETE /api/v1/auth/passkeys/{id}", s.passkeyDelete)
	}
	if s.device != nil {
		mux.HandleFunc("POST /api/v1/auth/device:start", s.deviceStart)
		mux.HandleFunc("POST /api/v1/auth/device:poll", s.devicePoll)
		mux.HandleFunc("POST /api/v1/auth/device:approve", s.deviceApprove)
	}
	if s.oauth != nil {
		mux.HandleFunc("GET /api/v1/auth/oauth/{provider}/start", s.oauthStart)
		mux.HandleFunc("GET /api/v1/auth/oauth/{provider}/callback", s.oauthCallback)
		mux.HandleFunc("GET /api/v1/auth/identities", s.identityList)
		mux.HandleFunc("DELETE /api/v1/auth/identities/{id}", s.identityUnlink)
	}
	if s.grants != nil && s.auth != nil {
		mux.HandleFunc("GET /.well-known/oauth-authorization-server", s.oauthMetadata)
		mux.HandleFunc("GET /.well-known/oauth-protected-resource", s.oauthProtectedResource)
		mux.HandleFunc("GET /.well-known/oauth-protected-resource/mcp", s.oauthProtectedResource)
		mux.HandleFunc("GET /oauth/authorize", s.oauthAuthorize)
		mux.HandleFunc("POST /oauth/authorize", s.oauthAuthorizeDecision)
		mux.HandleFunc("POST /oauth/token", s.oauthToken)
		mux.HandleFunc("POST /oauth/device_authorization", s.oauthDeviceAuthorization)
		mux.HandleFunc("POST /oauth/revoke", s.oauthRevoke)
	}
	return nil
}
