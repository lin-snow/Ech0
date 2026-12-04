package auth

import (
	"net/http"

	"github.com/lin-snow/ech0/internal/apierror"
	"github.com/lin-snow/ech0/internal/ratelimit"
)

func (s *Server) oauthStart(w http.ResponseWriter, r *http.Request) {
	if _, ok := s.limitIP(w, r, ratelimit.ScopeAuthFlowIP); !ok {
		return
	}
	target, err := s.oauth.Start(r.Context(), r.PathValue("provider"))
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
	result, err := s.oauth.Callback(
		r.Context(),
		r.PathValue("provider"),
		r.URL.Query().Get("state"),
		r.URL.Query().Get("code"),
	)
	if err != nil {
		apierror.Write(w, r, err)
		return
	}
	s.cookie.Set(w, r, result.Secret)
	http.Redirect(w, r, "/", http.StatusFound)
}
