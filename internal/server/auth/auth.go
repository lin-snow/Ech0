package auth

import (
	"net/http"

	"github.com/lin-snow/ech0/internal/authn"
	"github.com/lin-snow/ech0/internal/authn/cimd"
	"github.com/lin-snow/ech0/internal/ratelimit"
	"github.com/lin-snow/ech0/internal/repository"
	"github.com/lin-snow/ech0/internal/service"
)

// Server owns the hand-written auth routes. Cookie-setting endpoints cannot go
// through the gRPC gateway server adapters, so the JSON surface lives here
// while proto keeps the contract and OpenAPI.
type Server struct {
	auth       *service.AuthService
	limiter    ratelimit.Limiter
	ipv6Prefix int
	passkey    *service.PasskeyService
	device     *service.DeviceService
	oauth      *service.OAuthLoginService
	codes      *repository.OAuthCodes
	refresh    *repository.OAuthRefreshTokens
	settings   *service.SettingService
	cookie     authn.Cookie
	cimd       *cimd.Resolver
	captcha    Captcha
}

func New(
	authSvc *service.AuthService,
	passkeySvc *service.PasskeyService,
	deviceSvc *service.DeviceService,
	oauthSvc *service.OAuthLoginService,
	codes *repository.OAuthCodes,
	refresh *repository.OAuthRefreshTokens,
	settings *service.SettingService,
	limiter ratelimit.Limiter,
	ipv6Prefix int,
	captcha Captcha,
) *Server {
	return &Server{
		auth: authSvc, passkey: passkeySvc, device: deviceSvc,
		oauth: oauthSvc, codes: codes, refresh: refresh,
		limiter: limiter, ipv6Prefix: ipv6Prefix,
		settings: settings, cookie: authn.NewCookie(), cimd: cimd.NewResolver(cimd.Options{}),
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
	}
	if s.device != nil {
		mux.HandleFunc("POST /api/v1/auth/device:start", s.deviceStart)
		mux.HandleFunc("POST /api/v1/auth/device:poll", s.devicePoll)
		mux.HandleFunc("POST /api/v1/auth/device:approve", s.deviceApprove)
	}
	if s.oauth != nil {
		mux.HandleFunc("GET /api/v1/auth/oauth/{provider}/start", s.oauthStart)
		mux.HandleFunc("GET /api/v1/auth/oauth/{provider}/callback", s.oauthCallback)
	}
	if s.codes != nil && s.refresh != nil && s.auth != nil {
		mux.HandleFunc("GET /.well-known/oauth-authorization-server", s.oauthMetadata)
		mux.HandleFunc("GET /.well-known/oauth-protected-resource", s.oauthProtectedResource)
		mux.HandleFunc("GET /.well-known/oauth-protected-resource/mcp", s.oauthProtectedResource)
		mux.HandleFunc("GET /oauth/authorize", s.oauthAuthorize)
		mux.HandleFunc("POST /oauth/authorize", s.oauthAuthorizeDecision)
		mux.HandleFunc("POST /oauth/token", s.oauthToken)
	}
	return nil
}
