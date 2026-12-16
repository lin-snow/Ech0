package auth

import (
	"net/http"

	"github.com/lin-snow/ech0/internal/apierror"
	"github.com/lin-snow/ech0/internal/auth/authz"
	"github.com/lin-snow/ech0/internal/entity"
	"github.com/lin-snow/ech0/internal/ratelimit"
)

type deviceStartRequest struct {
	Scopes   []string `json:"scopes"`
	Audience string   `json:"audience"`
}

type devicePollRequest struct {
	DeviceCode string `json:"deviceCode"`
}

type deviceApproveRequest struct {
	UserCode string `json:"userCode"`
}

func (s *Server) deviceStart(w http.ResponseWriter, r *http.Request) {
	flowTicket, ok := s.limitIP(w, r, ratelimit.ScopeAuthFlowIP)
	if !ok {
		return
	}
	if _, ok := s.limitIP(w, r, ratelimit.ScopeDeviceStartIP); !ok {
		flowTicket.Cancel()
		return
	}
	var req deviceStartRequest
	if err := decode(w, r, &req); err != nil {
		apierror.Write(w, r, err)
		return
	}
	start, err := s.device.Start(r.Context(), "", req.Scopes, req.Audience)
	if err != nil {
		apierror.Write(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"deviceCode":      start.DeviceCode,
		"userCode":        start.UserCode,
		"verificationUri": start.VerificationURI,
		"expiresIn":       start.ExpiresIn,
		"interval":        start.Interval,
	})
}

func (s *Server) devicePoll(w http.ResponseWriter, r *http.Request) {
	if _, ok := s.limitIP(w, r, ratelimit.ScopeDevicePollIP); !ok {
		return
	}
	var req devicePollRequest
	if err := decode(w, r, &req); err != nil {
		apierror.Write(w, r, err)
		return
	}
	poll, err := s.device.Poll(r.Context(), req.DeviceCode)
	if err != nil {
		apierror.Write(w, r, err)
		return
	}
	body := map[string]any{"status": poll.Status, "retryAfter": poll.RetryAfter}
	if poll.Token != "" {
		body["token"] = poll.Token
		var current entity.CredentialID
		body["credential"] = toCredential(poll.Credential, current)
	}
	writeJSON(w, http.StatusOK, body)
}

func (s *Server) deviceApprove(w http.ResponseWriter, r *http.Request) {
	principal, err := authz.Require(r.Context(), authz.DeviceApprove)
	if err != nil {
		apierror.Write(w, r, err)
		return
	}
	if _, ok := s.limitIP(w, r, ratelimit.ScopeAuthFlowIP); !ok {
		return
	}
	var req deviceApproveRequest
	if err := decode(w, r, &req); err != nil {
		apierror.Write(w, r, err)
		return
	}
	if err := s.device.Approve(r.Context(), principal, req.UserCode); err != nil {
		apierror.Write(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}
