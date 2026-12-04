package auth

import (
	"encoding/json"
	"net/http"
	"time"

	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	"github.com/lin-snow/ech0/internal/apierror"
	"github.com/lin-snow/ech0/internal/authz"
	"github.com/lin-snow/ech0/internal/entity"
	"github.com/lin-snow/ech0/internal/ratelimit"
	"github.com/lin-snow/ech0/internal/service"
	"github.com/lin-snow/ech0/internal/setting"
)

type registerRequest struct {
	Username     string `json:"username"`
	Password     string `json:"password"`
	Email        string `json:"email"`
	Locale       string `json:"locale"`
	Timezone     string `json:"timezone"`
	CaptchaToken string `json:"captchaToken"`
}

type loginRequest struct {
	Username     string `json:"username"`
	Password     string `json:"password"`
	CaptchaToken string `json:"captchaToken"`
}

type changePasswordRequest struct {
	CurrentPassword string `json:"currentPassword"`
	NewPassword     string `json:"newPassword"`
}

type tokenRequest struct {
	Name          string   `json:"name"`
	Scopes        []string `json:"scopes"`
	Audience      string   `json:"audience"`
	ExpiresInDays int32    `json:"expiresInDays"`
}

type userView struct {
	ID           string `json:"id"`
	Username     string `json:"username"`
	Email        string `json:"email"`
	Role         string `json:"role"`
	Status       string `json:"status"`
	AvatarFileID string `json:"avatarFileId"`
	Locale       string `json:"locale"`
	Timezone     string `json:"timezone"`
	Version      uint64 `json:"version"`
	CreatedAt    string `json:"createdAt"`
	UpdatedAt    string `json:"updatedAt"`
}

type sessionView struct {
	Kind         string   `json:"kind"`
	CredentialID string   `json:"credentialId"`
	Scopes       []string `json:"scopes"`
	Audience     string   `json:"audience"`
	CreatedAt    string   `json:"createdAt"`
	ExpiresAt    string   `json:"expiresAt"`
	User         userView `json:"user"`
}

type credentialView struct {
	ID        string   `json:"id"`
	Kind      string   `json:"kind"`
	Name      string   `json:"name"`
	Scopes    []string `json:"scopes"`
	Audience  string   `json:"audience"`
	CreatedAt string   `json:"createdAt"`
	ExpiresAt string   `json:"expiresAt"`
	Current   bool     `json:"current"`
}

func (s *Server) register(w http.ResponseWriter, r *http.Request) {
	if _, ok := s.limitIP(w, r, ratelimit.ScopeRegisterIP); !ok {
		return
	}
	var req registerRequest
	if err := decode(w, r, &req); err != nil {
		apierror.Write(w, r, err)
		return
	}
	if err := s.requireCaptcha(req.CaptchaToken, func(c setting.Captcha) bool { return c.ProtectRegister }); err != nil {
		apierror.Write(w, r, err)
		return
	}
	result, err := s.auth.Register(r.Context(), service.RegisterInput{
		Username: req.Username, Password: req.Password, Email: req.Email,
		Locale: req.Locale, Timezone: req.Timezone,
	})
	if err != nil {
		apierror.Write(w, r, err)
		return
	}
	s.cookie.Set(w, r, result.Secret)
	writeJSON(w, http.StatusCreated, map[string]any{"session": toSession(result.Session)})
}

func (s *Server) login(w http.ResponseWriter, r *http.Request) {
	ipTicket, ok := s.limitIP(w, r, ratelimit.ScopeSigninIP)
	if !ok {
		return
	}
	var req loginRequest
	if err := decode(w, r, &req); err != nil {
		apierror.Write(w, r, err)
		return
	}
	// Checked before the account budget is reserved: a failed challenge must
	// not spend a credential attempt. The IP ticket stays charged, so failed
	// challenges still draw from the address budget.
	if err := s.requireCaptcha(req.CaptchaToken, func(c setting.Captcha) bool { return c.ProtectLogin }); err != nil {
		apierror.Write(w, r, err)
		return
	}
	accountTicket, decision := s.reserve(ratelimit.ScopeSigninAccount, ratelimit.AccountKey(req.Username))
	if !decision.Allowed {
		ipTicket.Cancel()
		apierror.Write(w, r, apierror.RateLimited(decision.RetryAfter, decision.Metadata()))
		return
	}
	result, err := s.auth.Login(r.Context(), req.Username, req.Password)
	if err != nil {
		//nolint:exhaustive // only credential-verification codes count against the budget
		switch status.Code(err) {
		case codes.Unauthenticated, codes.PermissionDenied:
			// The attempt reached credential verification: both budgets count
			// it. Storage failures did not, so return both reservations.
		default:
			ipTicket.Cancel()
			accountTicket.Cancel()
		}
		apierror.Write(w, r, err)
		return
	}
	ipTicket.Cancel()
	accountTicket.Cancel()
	s.cookie.Set(w, r, result.Secret)
	writeJSON(w, http.StatusOK, map[string]any{"session": toSession(result.Session)})
}

func (s *Server) logout(w http.ResponseWriter, r *http.Request) {
	principal, err := authz.Require(r.Context(), authz.SessionRevoke)
	if err != nil {
		apierror.Write(w, r, err)
		return
	}
	if err := s.auth.Logout(r.Context(), principal); err != nil {
		apierror.Write(w, r, err)
		return
	}
	s.cookie.Clear(w, r)
	w.WriteHeader(http.StatusNoContent)
}

func (s *Server) session(w http.ResponseWriter, r *http.Request) {
	principal, err := authz.Require(r.Context(), authz.SessionRead)
	if err != nil {
		apierror.Write(w, r, err)
		return
	}
	session, err := s.auth.Session(r.Context(), principal)
	if err != nil {
		apierror.Write(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"session": toSession(session)})
}

func (s *Server) changePassword(w http.ResponseWriter, r *http.Request) {
	principal, err := authz.Require(r.Context(), authz.CredentialCreate)
	if err != nil {
		apierror.Write(w, r, err)
		return
	}
	var req changePasswordRequest
	if err := decode(w, r, &req); err != nil {
		apierror.Write(w, r, err)
		return
	}
	result, err := s.auth.ChangePassword(r.Context(), principal, req.CurrentPassword, req.NewPassword)
	if err != nil {
		apierror.Write(w, r, err)
		return
	}
	s.cookie.Set(w, r, result.Secret)
	writeJSON(w, http.StatusOK, map[string]any{"session": toSession(result.Session)})
}

func (s *Server) listCredentials(w http.ResponseWriter, r *http.Request) {
	principal, err := authz.Require(r.Context(), authz.CredentialList)
	if err != nil {
		apierror.Write(w, r, err)
		return
	}
	items, err := s.auth.ListCredentials(r.Context(), principal)
	if err != nil {
		apierror.Write(w, r, err)
		return
	}
	out := make([]credentialView, 0, len(items))
	for _, item := range items {
		out = append(out, toCredential(item, principal.CredentialID()))
	}
	writeJSON(w, http.StatusOK, map[string]any{"items": out, "currentId": principal.CredentialID().Format()})
}

func (s *Server) createToken(w http.ResponseWriter, r *http.Request) {
	principal, err := authz.Require(r.Context(), authz.CredentialCreate)
	if err != nil {
		apierror.Write(w, r, err)
		return
	}
	if !s.limitUser(w, r, ratelimit.ScopeCredentialUser, principal.UserID().String()) {
		return
	}
	var req tokenRequest
	if err := decode(w, r, &req); err != nil {
		apierror.Write(w, r, err)
		return
	}
	secret, credential, err := s.auth.CreateToken(r.Context(), principal, service.TokenInput{
		Name: req.Name, Scopes: req.Scopes, Audience: req.Audience, ExpiresInDays: req.ExpiresInDays,
	})
	if err != nil {
		apierror.Write(w, r, err)
		return
	}
	writeJSON(w, http.StatusCreated, map[string]any{
		"token":      secret,
		"credential": toCredential(credential, principal.CredentialID()),
	})
}

func (s *Server) revokeOtherSessions(w http.ResponseWriter, r *http.Request) {
	principal, err := authz.Require(r.Context(), authz.CredentialRevokeOthers)
	if err != nil {
		apierror.Write(w, r, err)
		return
	}
	if !s.limitUser(w, r, ratelimit.ScopeCredentialUser, principal.UserID().String()) {
		return
	}
	if err := s.auth.RevokeOtherSessions(r.Context(), principal); err != nil {
		apierror.Write(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (s *Server) revokeCredential(w http.ResponseWriter, r *http.Request) {
	principal, err := authz.Require(r.Context(), authz.CredentialRevoke)
	if err != nil {
		apierror.Write(w, r, err)
		return
	}
	if !s.limitUser(w, r, ratelimit.ScopeCredentialUser, principal.UserID().String()) {
		return
	}
	id, ok := entity.ParseCredentialID(r.PathValue("id"))
	if !ok {
		apierror.Write(w, r, apierror.InvalidField("id", "must be a credential id"))
		return
	}
	if err := s.auth.RevokeCredential(r.Context(), principal, id); err != nil {
		apierror.Write(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (s *Server) methods(w http.ResponseWriter, r *http.Request) {
	methods := map[string]any{
		"password":      true,
		"passkey":       false,
		"providers":     []any{},
		"allowRegister": true,
		"captcha": map[string]any{
			"enabled":         false,
			"protectLogin":    false,
			"protectRegister": false,
		},
	}
	if s.settings != nil {
		snapshot := s.settings.Snapshot()
		if system, ok := setting.Value[setting.System](snapshot, setting.KeySystem); ok {
			methods["allowRegister"] = system.AllowRegister
		}
		if passkey, ok := setting.Value[setting.Passkey](snapshot, setting.KeyPasskey); ok {
			methods["passkey"] = passkey.Enabled
		}
		if oauth, ok := setting.Value[setting.OAuth2](snapshot, setting.KeyOAuth2); ok && oauth.Enabled {
			methods["providers"] = []any{map[string]any{"id": "oauth2", "name": oauth.Provider}}
		}
	}
	if s.captcha != nil {
		cfg := s.captcha.Config()
		methods["captcha"] = map[string]any{
			"enabled":         cfg.Enabled,
			"protectLogin":    cfg.Enabled && cfg.ProtectLogin,
			"protectRegister": cfg.Enabled && cfg.ProtectRegister,
		}
	}
	writeJSON(w, http.StatusOK, map[string]any{"methods": methods})
}

func toSession(session service.Session) sessionView {
	return sessionView{
		Kind:         string(session.Kind),
		CredentialID: session.CredentialID.Format(),
		Scopes:       session.Scopes,
		Audience:     session.Audience,
		CreatedAt:    session.CreatedAt.UTC().Format(time.RFC3339Nano),
		ExpiresAt:    session.ExpiresAt.UTC().Format(time.RFC3339Nano),
		User:         toUser(session.User),
	}
}

func toUser(user entity.User) userView {
	out := userView{
		ID:        user.ID.Format(),
		Username:  user.Username,
		Email:     user.Email,
		Role:      string(user.Role),
		Status:    string(user.Status),
		Locale:    user.Locale,
		Timezone:  user.Timezone,
		Version:   user.Version,
		CreatedAt: user.CreatedAt.UTC().Format(time.RFC3339Nano),
		UpdatedAt: user.UpdatedAt.UTC().Format(time.RFC3339Nano),
	}
	if user.AvatarFileID != nil {
		out.AvatarFileID = user.AvatarFileID.Format()
	}
	return out
}

func toCredential(credential entity.Credential, current entity.CredentialID) credentialView {
	return credentialView{
		ID:        credential.ID.Format(),
		Kind:      string(credential.Kind),
		Name:      credential.Name,
		Scopes:    credential.Scopes,
		Audience:  credential.Audience,
		CreatedAt: credential.CreatedAt.UTC().Format(time.RFC3339Nano),
		ExpiresAt: credential.ExpiresAt.UTC().Format(time.RFC3339Nano),
		Current:   credential.ID == current,
	}
}

func decode(w http.ResponseWriter, r *http.Request, dst any) error {
	dec := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<20))
	dec.DisallowUnknownFields()
	if err := dec.Decode(dst); err != nil {
		return apierror.InvalidField("body", "must be a valid JSON object")
	}
	return nil
}

func writeJSON(w http.ResponseWriter, status int, value any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(value)
}
