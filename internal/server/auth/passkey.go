package auth

import (
	"encoding/json"
	"net/http"

	"github.com/lin-snow/ech0/internal/apierror"
	"github.com/lin-snow/ech0/internal/authz"
	"github.com/lin-snow/ech0/internal/ratelimit"
)

type passkeyLoginBeginRequest struct {
	Username string `json:"username"`
}

func (s *Server) passkeyRegisterBegin(w http.ResponseWriter, r *http.Request) {
	principal, err := authz.Require(r.Context(), authz.CredentialCreate)
	if err != nil {
		apierror.Write(w, r, err)
		return
	}
	if !s.limitUser(w, r, ratelimit.ScopeCredentialUser, principal.UserID().String()) {
		return
	}
	options, ceremony, err := s.passkey.RegisterBegin(r.Context(), principal.UserID())
	if err != nil {
		apierror.Write(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ceremony": ceremony, "options": options})
}

func (s *Server) passkeyRegisterFinish(w http.ResponseWriter, r *http.Request) {
	principal, err := authz.Require(r.Context(), authz.CredentialCreate)
	if err != nil {
		apierror.Write(w, r, err)
		return
	}
	if !s.limitUser(w, r, ratelimit.ScopeCredentialUser, principal.UserID().String()) {
		return
	}
	ceremony := r.URL.Query().Get("ceremony")
	if ceremony == "" {
		apierror.Write(w, r, apierror.InvalidField("ceremony", "is required"))
		return
	}
	passkey, err := s.passkey.RegisterFinish(r.Context(), principal.UserID(), ceremony, r)
	if err != nil {
		apierror.Write(w, r, err)
		return
	}
	writeJSON(w, http.StatusCreated, map[string]any{
		"credentialId": passkey.ID.Format(),
		"createdAt":    passkey.CreatedAt,
	})
}

func (s *Server) passkeyLoginBegin(w http.ResponseWriter, r *http.Request) {
	if _, ok := s.limitIP(w, r, ratelimit.ScopeAuthFlowIP); !ok {
		return
	}
	var req passkeyLoginBeginRequest
	if r.ContentLength > 0 {
		if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<20)).Decode(&req); err != nil {
			apierror.Write(w, r, apierror.InvalidField("body", "must be a valid JSON object"))
			return
		}
	}
	options, ceremony, err := s.passkey.LoginBegin(r.Context(), req.Username)
	if err != nil {
		apierror.Write(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ceremony": ceremony, "options": options})
}

func (s *Server) passkeyLoginFinish(w http.ResponseWriter, r *http.Request) {
	if _, ok := s.limitIP(w, r, ratelimit.ScopeAuthFlowIP); !ok {
		return
	}
	ceremony := r.URL.Query().Get("ceremony")
	if ceremony == "" {
		apierror.Write(w, r, apierror.InvalidField("ceremony", "is required"))
		return
	}
	result, err := s.passkey.LoginFinish(r.Context(), ceremony, r)
	if err != nil {
		apierror.Write(w, r, err)
		return
	}
	s.cookie.Set(w, r, result.Secret)
	writeJSON(w, http.StatusOK, map[string]any{"session": toSession(result.Session)})
}
