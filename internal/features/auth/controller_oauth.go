package auth

import (
	"errors"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/lin-snow/ech0/internal/apierror"
	"github.com/lin-snow/ech0/internal/auth/authz"
	"github.com/lin-snow/ech0/internal/entity"
	"github.com/lin-snow/ech0/internal/ratelimit"
)

func (s *Server) oauthStart(w http.ResponseWriter, r *http.Request) {
	if _, ok := s.limitIP(w, r, ratelimit.ScopeAuthFlowIP); !ok {
		return
	}
	opts := OAuthStartOptions{
		LoginHint: r.URL.Query().Get("login_hint"),
		Prompt:    r.URL.Query().Get("prompt"),
		ACRValues: r.URL.Query().Get("acr_values"),
	}
	if raw := r.URL.Query().Get("max_age"); raw != "" {
		maxAge, err := strconv.Atoi(raw)
		if err != nil || maxAge < 0 {
			apierror.Write(w, r, apierror.InvalidField("max_age", "must be a non-negative integer"))
			return
		}
		opts.MaxAge = &maxAge
	}
	switch strings.ToLower(strings.TrimSpace(r.URL.Query().Get("step_up"))) {
	case "", "0", "false":
	case "1", "true":
		principal, err := authz.Require(r.Context(), authz.SessionReauth)
		if err != nil {
			apierror.Write(w, r, err)
			return
		}
		returnTo, err := stepUpReturnTo(r.URL.Query().Get("return_to"))
		if err != nil {
			apierror.Write(w, r, err)
			return
		}
		userID := principal.UserID()
		credentialID := principal.CredentialID()
		opts.StepUpUserID = &userID
		opts.StepUpCredentialID = &credentialID
		opts.ReturnTo = returnTo
	default:
		apierror.Write(w, r, apierror.InvalidField("step_up", "must be a boolean"))
		return
	}
	switch r.URL.Query().Get("link") {
	case "", "0", "false":
	case "1", "true":
		principal, err := authz.Require(r.Context(), authz.IdentityLink)
		if err != nil {
			apierror.Write(w, r, err)
			return
		}
		returnTo, err := stepUpReturnTo(r.URL.Query().Get("return_to"))
		if err != nil {
			apierror.Write(w, r, err)
			return
		}
		userID := principal.UserID()
		opts.LinkUserID = &userID
		opts.ReturnTo = returnTo
	default:
		apierror.Write(w, r, apierror.InvalidField("link", "must be a boolean"))
		return
	}
	target, err := s.oauth.Start(r.Context(), r.PathValue("provider"), opts)
	if err != nil {
		apierror.Write(w, r, err)
		return
	}
	http.Redirect(w, r, target, http.StatusFound)
}

func (s *Server) oauthCallback(w http.ResponseWriter, r *http.Request) {
	if _, ok := s.limitIP(w, r, ratelimit.ScopeAuthFlowIP); !ok {
		return
	}
	state := r.URL.Query().Get("state")
	result, err := s.oauth.Callback(
		r.Context(),
		r.PathValue("provider"),
		state,
		r.URL.Query().Get("code"),
	)
	if err != nil {
		var apiErr *apierror.Error
		if errors.As(err, &apiErr) && apiErr.Reason() == reasonOAuthIdentityUnlinked {
			// The browser lands here after a full-page provider redirect, so a
			// JSON body would be unreadable. Show the hint on the sign-in page.
			http.Redirect(w, r, "/login?oauth=unlinked", http.StatusFound)
			return
		}
		if strings.HasPrefix(state, "su_") {
			// The provider round-trip lost the SPA, but the state prefix still
			// tells the app that this was a step-up, not a sign-in.
			http.Redirect(w, r, stepUpResultURL("/", "failed"), http.StatusFound)
			return
		}
		if strings.HasPrefix(state, "lk_") {
			// A failed link returns to the security page, where the app can
			// report it; the state row (and its return_to) was consumed.
			http.Redirect(w, r, stepUpResultURL("/settings/security", "failed"), http.StatusFound)
			return
		}
		apierror.Write(w, r, err)
		return
	}
	if result.StepUp != nil {
		if _, refreshErr := s.auth.RefreshCredentialFreshness(
			r.Context(), result.StepUp.UserID, result.StepUp.CredentialID,
		); refreshErr != nil {
			http.Redirect(w, r, stepUpResultURL(result.StepUp.ReturnTo, "failed"), http.StatusFound)
			return
		}
		// A step-up proves the subject; it is not a new login, so no cookie.
		http.Redirect(w, r, stepUpResultURL(result.StepUp.ReturnTo, "oauth"), http.StatusFound)
		return
	}
	if result.Auth == nil {
		apierror.Write(w, r, apierror.Internal(errors.New("oauth callback returned no session")))
		return
	}
	s.cookie.Set(w, r, result.Auth.Secret)
	if result.LinkReturnTo != "" || strings.HasPrefix(state, "lk_") {
		target := result.LinkReturnTo
		if target == "" {
			target = "/settings/security"
		}
		http.Redirect(w, r, stepUpResultURL(target, "oauth"), http.StatusFound)
		return
	}
	http.Redirect(w, r, "/", http.StatusFound)
}

type identityView struct {
	ID        string `json:"id"`
	Provider  string `json:"provider"`
	CreatedAt string `json:"createdAt"`
}

func toIdentityView(identity entity.AuthIdentity) identityView {
	return identityView{
		ID:        identity.ID.Format(),
		Provider:  identity.Provider,
		CreatedAt: identity.CreatedAt.UTC().Format(time.RFC3339Nano),
	}
}

func (s *Server) identityList(w http.ResponseWriter, r *http.Request) {
	principal, err := authz.Require(r.Context(), authz.IdentityRead)
	if err != nil {
		apierror.Write(w, r, err)
		return
	}
	identities, err := s.oauth.Identities(r.Context(), principal)
	if err != nil {
		apierror.Write(w, r, err)
		return
	}
	items := make([]identityView, 0, len(identities))
	for _, identity := range identities {
		items = append(items, toIdentityView(identity))
	}
	writeJSON(w, http.StatusOK, map[string]any{"items": items})
}

func (s *Server) identityUnlink(w http.ResponseWriter, r *http.Request) {
	principal, err := authz.Require(r.Context(), authz.IdentityRevoke)
	if err != nil {
		apierror.Write(w, r, err)
		return
	}
	id, ok := entity.ParseAuthIdentityID(r.PathValue("id"))
	if !ok {
		apierror.Write(w, r, apierror.NotFound("identity", r.PathValue("id")))
		return
	}
	if err := s.oauth.Unlink(r.Context(), principal, id); err != nil {
		apierror.Write(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// stepUpReturnTo accepts only a same-origin path. A provider callback is a
// full-page navigation, so an absolute target would be an open redirect.
func stepUpReturnTo(raw string) (string, error) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return "/", nil
	}
	if strings.ContainsRune(raw, '\\') {
		return "", apierror.InvalidField("return_to", "must be a same-origin path")
	}
	parsed, err := url.Parse(raw)
	if err != nil || parsed.IsAbs() || parsed.Host != "" || !strings.HasPrefix(parsed.Path, "/") {
		return "", apierror.InvalidField("return_to", "must be a same-origin path")
	}
	return parsed.String(), nil
}

func stepUpResultURL(target, marker string) string {
	parsed, err := url.Parse(target)
	if err != nil {
		return "/?stepup=" + marker
	}
	query := parsed.Query()
	query.Set("stepup", marker)
	parsed.RawQuery = query.Encode()
	return parsed.String()
}
