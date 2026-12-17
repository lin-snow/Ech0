package auth

import (
	"context"
	"crypto/sha256"
	"encoding/base64"
	"errors"
	"net/http"
	"net/http/httptest"
	"net/url"
	"testing"
	"time"

	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	"github.com/lin-snow/ech0/internal/apierror"
	"github.com/lin-snow/ech0/internal/entity"
	"github.com/lin-snow/ech0/internal/setting"
)

type loginSettings struct{ snap *setting.Snapshot }

func (s loginSettings) Snapshot() *setting.Snapshot { return s.snap }

func (s loginSettings) Update(context.Context, string, setting.Patch) (setting.GroupView, error) {
	return setting.GroupView{}, nil
}

type loginStates struct{ created OAuthLoginState }

func (s *loginStates) Create(_ context.Context, state OAuthLoginState) error {
	s.created = state
	return nil
}

func (s *loginStates) Consume(context.Context, []byte, time.Time) (OAuthLoginState, error) {
	return s.created, nil
}

func loginService(
	t *testing.T,
	tokenURL, userInfoURL string,
	tweak ...func(*setting.OAuth2),
) (*OAuthLoginService, *loginStates) {
	t.Helper()
	registry, err := setting.DefaultRegistry()
	if err != nil {
		t.Fatal(err)
	}
	oauth := setting.OAuth2{
		Enabled:      true,
		Provider:     "github",
		ClientID:     "client",
		ClientSecret: "secret",
		AuthURL:      "https://id.example/authorize",
		TokenURL:     tokenURL,
		UserInfoURL:  userInfoURL,
		RedirectURL:  "https://ech0.example/api/v1/auth/oauth/github/callback",
	}
	for _, apply := range tweak {
		apply(&oauth)
	}
	registry.Publish(setting.Entry{Key: setting.KeyOAuth2, Revision: 1, Value: oauth})
	states := &loginStates{}
	svc := NewOAuthLoginService(
		loginSettings{registry.Snapshot()}, nil, nil, nil, states, nil, http.DefaultClient,
	)
	return svc, states
}

func TestOAuthLoginStartUsesS256PKCE(t *testing.T) {
	svc, states := loginService(t, "https://id.example/token", "")

	target, err := svc.Start(context.Background(), "github", OAuthStartOptions{})
	if err != nil {
		t.Fatal(err)
	}
	parsed, err := url.Parse(target)
	if err != nil {
		t.Fatal(err)
	}
	query := parsed.Query()
	if got := query.Get("code_challenge_method"); got != "S256" {
		t.Fatalf("code_challenge_method = %q, want S256", got)
	}
	if states.created.Verifier == "" {
		t.Fatal("verifier was not persisted with the login state")
	}
	sum := sha256.Sum256([]byte(states.created.Verifier))
	if challenge := query.Get("code_challenge"); challenge != base64.RawURLEncoding.EncodeToString(sum[:]) {
		t.Fatalf("code_challenge = %q, does not match the stored verifier", challenge)
	}
}

func TestOAuthLoginCallbackSendsVerifier(t *testing.T) {
	var gotVerifier string
	tokens := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if err := r.ParseForm(); err != nil {
			t.Errorf("parse token request: %v", err)
		}
		gotVerifier = r.PostForm.Get("code_verifier")
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"access_token":"access","token_type":"Bearer"}`))
	}))
	defer tokens.Close()
	userinfo := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusInternalServerError)
	}))
	defer userinfo.Close()

	svc, states := loginService(t, tokens.URL, userinfo.URL)
	if _, err := svc.Start(context.Background(), "github", OAuthStartOptions{}); err != nil {
		t.Fatal(err)
	}
	// The profile lookup fails on purpose: the token exchange already ran, and
	// the verifier it sent is what this test proves.
	if _, err := svc.Callback(context.Background(), "github", "state", "code"); err == nil {
		t.Fatal("callback succeeded without a usable userinfo endpoint")
	}
	if gotVerifier != states.created.Verifier {
		t.Fatalf("code_verifier = %q, want %q", gotVerifier, states.created.Verifier)
	}
}

type loginIdentities struct{}

func (loginIdentities) Get(context.Context, string, string) (entity.AuthIdentity, error) {
	return entity.AuthIdentity{}, entity.ErrNotFound
}

func (loginIdentities) Create(context.Context, entity.AuthIdentity) error { return nil }

func (loginIdentities) ListByUser(context.Context, entity.UserID) ([]entity.AuthIdentity, error) {
	return nil, nil
}

func (loginIdentities) Delete(context.Context, entity.AuthIdentityID, entity.UserID) error {
	return nil
}

func oauthProviderStubs(t *testing.T) (tokenURL, userInfoURL string) {
	t.Helper()
	tokens := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"access_token":"access","token_type":"Bearer"}`))
	}))
	t.Cleanup(tokens.Close)
	userinfo := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"sub":"user-1","preferred_username":"alice","name":"Alice"}`))
	}))
	t.Cleanup(userinfo.Close)
	return tokens.URL, userinfo.URL
}

func TestOAuthCallbackRejectsUnlinkedIdentity(t *testing.T) {
	tokenURL, userInfoURL := oauthProviderStubs(t)
	svc, _ := loginService(t, tokenURL, userInfoURL)
	svc.identites = loginIdentities{}

	_, err := svc.Callback(context.Background(), "github", "state", "code")
	if status.Code(err) != codes.PermissionDenied {
		t.Fatalf("code = %v, want PermissionDenied (err = %v)", status.Code(err), err)
	}
	var apiErr *apierror.Error
	if !errors.As(err, &apiErr) || apiErr.Reason() != reasonOAuthIdentityUnlinked {
		t.Fatalf("err = %v, want %s", err, reasonOAuthIdentityUnlinked)
	}
}

func TestOAuthCallbackProvisionsWhenEnabled(t *testing.T) {
	tokenURL, userInfoURL := oauthProviderStubs(t)
	svc, _ := loginService(t, tokenURL, userInfoURL, func(oauth *setting.OAuth2) {
		oauth.AutoProvision = true
	})
	svc.identites = loginIdentities{}
	users := &provisionUsers{createErr: entity.ErrDuplicate}
	svc.users = users
	svc.auth = &AuthService{users: users, setup: provisionSetup{}}

	// Provisioning runs and fails on the stubbed unique violation; a
	// link-only gate would have returned PermissionDenied before this point.
	_, err := svc.Callback(context.Background(), "github", "state", "code")
	if status.Code(err) != codes.AlreadyExists {
		t.Fatalf("code = %v, want AlreadyExists (err = %v)", status.Code(err), err)
	}
}
