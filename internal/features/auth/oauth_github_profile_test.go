package auth

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"

	"golang.org/x/oauth2"
)

func TestOAuthProfileReadsGitHubUserinfo(t *testing.T) {
	t.Parallel()

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if got := r.Header.Get("Authorization"); got != "Bearer token" {
			t.Errorf("Authorization = %q, want bearer token", got)
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"id":12345,"login":"octocat","name":"The Octocat","email":null}`))
	}))
	t.Cleanup(server.Close)

	s := &OAuthLoginService{client: server.Client()}
	profile, err := s.profile(context.Background(), oauthConfig{UserInfoURL: server.URL}, &oauth2.Token{AccessToken: "token"}, "")
	if err != nil {
		t.Fatalf("profile: %v", err)
	}
	if profile.Subject != "12345" {
		t.Errorf("Subject = %q, want 12345", profile.Subject)
	}
	if profile.Handle != "octocat" {
		t.Errorf("Handle = %q, want octocat", profile.Handle)
	}
}
