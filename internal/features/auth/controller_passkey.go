package auth

import (
	"encoding/json"
	"net/http"
	"time"

	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	"github.com/lin-snow/ech0/internal/apierror"
	"github.com/lin-snow/ech0/internal/auth/authz"
	"github.com/lin-snow/ech0/internal/entity"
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
	passkey, err := s.passkey.RegisterFinish(
		r.Context(), principal.UserID(), ceremony, r.URL.Query().Get("name"), r,
	)
	if err != nil {
		apierror.Write(w, r, err)
		return
	}
	writeJSON(w, http.StatusCreated, map[string]any{
		"credentialId": passkey.ID.Format(),
		"createdAt":    passkey.CreatedAt,
	})
}

type passkeyRenameRequest struct {
	Name string `json:"name"`
}

type passkeyView struct {
	ID          string `json:"id"`
	Name        string `json:"name"`
	CreatedAt   string `json:"createdAt"`
	LastUsedAt  string `json:"lastUsedAt,omitempty"`
	BackupState bool   `json:"backupState"`
	Compromised bool   `json:"compromised"`
}

func toPasskeyView(passkey entity.Passkey) passkeyView {
	view := passkeyView{
		ID:          passkey.ID.Format(),
		Name:        passkey.Name,
		CreatedAt:   passkey.CreatedAt.UTC().Format(time.RFC3339Nano),
		BackupState: passkey.BackupState,
		Compromised: passkey.CompromisedAt != nil,
	}
	if passkey.LastUsedAt != nil {
		view.LastUsedAt = passkey.LastUsedAt.UTC().Format(time.RFC3339Nano)
	}
	return view
}

func (s *Server) passkeyList(w http.ResponseWriter, r *http.Request) {
	principal, err := authz.Require(r.Context(), authz.CredentialList)
	if err != nil {
		apierror.Write(w, r, err)
		return
	}
	passkeys, err := s.passkey.List(r.Context(), principal)
	if err != nil {
		apierror.Write(w, r, err)
		return
	}
	items := make([]passkeyView, 0, len(passkeys))
	for _, passkey := range passkeys {
		items = append(items, toPasskeyView(passkey))
	}
	writeJSON(w, http.StatusOK, map[string]any{"items": items})
}

func (s *Server) passkeyRename(w http.ResponseWriter, r *http.Request) {
	principal, err := authz.Require(r.Context(), authz.CredentialUpdate)
	if err != nil {
		apierror.Write(w, r, err)
		return
	}
	if !s.limitUser(w, r, ratelimit.ScopeCredentialUser, principal.UserID().String()) {
		return
	}
	id, ok := entity.ParsePasskeyID(r.PathValue("id"))
	if !ok {
		apierror.Write(w, r, apierror.InvalidField("id", "must be a passkey id"))
		return
	}
	var req passkeyRenameRequest
	if err := decode(w, r, &req); err != nil {
		apierror.Write(w, r, err)
		return
	}
	if err := s.passkey.Rename(r.Context(), principal, id, req.Name); err != nil {
		apierror.Write(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (s *Server) passkeyDelete(w http.ResponseWriter, r *http.Request) {
	principal, err := authz.Require(r.Context(), authz.PasskeyRevoke)
	if err != nil {
		apierror.Write(w, r, err)
		return
	}
	if !s.limitUser(w, r, ratelimit.ScopeCredentialUser, principal.UserID().String()) {
		return
	}
	id, ok := entity.ParsePasskeyID(r.PathValue("id"))
	if !ok {
		apierror.Write(w, r, apierror.InvalidField("id", "must be a passkey id"))
		return
	}
	if err := s.passkey.Delete(r.Context(), principal, id); err != nil {
		apierror.Write(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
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

func (s *Server) passkeyReauthBegin(w http.ResponseWriter, r *http.Request) {
	principal, err := authz.Require(r.Context(), authz.SessionReauth)
	if err != nil {
		apierror.Write(w, r, err)
		return
	}
	if _, ok := s.limitIP(w, r, ratelimit.ScopeAuthFlowIP); !ok {
		return
	}
	options, ceremony, err := s.passkey.ReauthBegin(r.Context(), principal)
	if err != nil {
		apierror.Write(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ceremony": ceremony, "options": options})
}

func (s *Server) passkeyReauthFinish(w http.ResponseWriter, r *http.Request) {
	principal, err := authz.Require(r.Context(), authz.SessionReauth)
	if err != nil {
		apierror.Write(w, r, err)
		return
	}
	ipTicket, ok := s.limitIP(w, r, ratelimit.ScopeSigninIP)
	if !ok {
		return
	}
	ceremony := r.URL.Query().Get("ceremony")
	if ceremony == "" {
		ipTicket.Cancel()
		apierror.Write(w, r, apierror.InvalidField("ceremony", "is required"))
		return
	}
	accountTicket, decision := s.reserve(ratelimit.ScopeSigninAccount, principal.UserID().Format())
	if !decision.Allowed {
		ipTicket.Cancel()
		apierror.Write(w, r, apierror.RateLimited(decision.RetryAfter, decision.Metadata()))
		return
	}
	session, err := s.passkey.ReauthFinish(r.Context(), principal, ceremony, r)
	if err != nil {
		//nolint:exhaustive // only credential-verification codes count against the budget
		switch status.Code(err) {
		case codes.Unauthenticated, codes.PermissionDenied:
		default:
			ipTicket.Cancel()
			accountTicket.Cancel()
		}
		apierror.Write(w, r, err)
		return
	}
	ipTicket.Cancel()
	accountTicket.Cancel()
	writeJSON(w, http.StatusOK, map[string]any{"session": toSession(session)})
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
