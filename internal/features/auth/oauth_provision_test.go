package auth

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"strings"
	"testing"
	"time"

	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	"github.com/lin-snow/ech0/internal/apierror"
	"github.com/lin-snow/ech0/internal/entity"
)

type provisionUsers struct {
	users      map[string]entity.User
	createErr  error
	duplicates int
	created    *entity.User
}

func (f *provisionUsers) Count(context.Context) (int, error) { return len(f.users), nil }

func (f *provisionUsers) CreateWithPassword(context.Context, entity.User, string, time.Time) error {
	return nil
}

func (f *provisionUsers) CreateWithIdentity(_ context.Context, u entity.User, _ entity.AuthIdentity) error {
	if f.duplicates > 0 {
		f.duplicates--
		return entity.ErrDuplicate
	}
	if f.createErr != nil {
		return f.createErr
	}
	f.created = &u
	return nil
}

func (f *provisionUsers) Get(context.Context, entity.UserID) (entity.User, error) {
	return entity.User{}, entity.ErrNotFound
}

func (f *provisionUsers) LookupByUsername(_ context.Context, username string) (entity.User, bool, error) {
	u, ok := f.users[username]
	return u, ok, nil
}

func (f *provisionUsers) HasIdentity(context.Context, entity.UserID) (bool, error) {
	return false, nil
}

func (f *provisionUsers) LookupByEmail(_ context.Context, email string) (entity.User, bool, error) {
	for _, u := range f.users {
		if strings.EqualFold(u.Email, email) {
			return u, true, nil
		}
	}
	return entity.User{}, false, nil
}

type provisionSetup struct{}

func (provisionSetup) Initialized(context.Context) (bool, error) { return true, nil }

func (provisionSetup) Claim(context.Context, entity.User, string, string, time.Time) error {
	return nil
}

func provisionService(users UserStore) *OAuthLoginService {
	return &OAuthLoginService{
		users: users,
		auth:  &AuthService{users: users, setup: provisionSetup{}},
		now:   time.Now,
	}
}

func TestOAuthProvisionRejectsEmailOwnedByAnotherAccount(t *testing.T) {
	users := &provisionUsers{users: map[string]entity.User{
		"alice": {Email: "alice@example.com"},
	}}
	svc := provisionService(users)

	_, err := svc.provision(context.Background(), oauthProfile{
		Subject: "provider-subject", Handle: "alice2", Email: "Alice@Example.com",
	}, "github")
	if status.Code(err) != codes.AlreadyExists {
		t.Fatalf("code = %v, want AlreadyExists (err = %v)", status.Code(err), err)
	}
	var apiErr *apierror.Error
	if !errors.As(err, &apiErr) || apiErr.Reason() != "EMAIL_ALREADY_EXISTS" {
		t.Fatalf("err = %v, want EMAIL_ALREADY_EXISTS", err)
	}
	if users.created != nil {
		t.Fatal("created an account despite the email conflict")
	}
}

func TestOAuthProvisionDropsMalformedProviderEmail(t *testing.T) {
	users := &provisionUsers{}
	svc := provisionService(users)

	user, err := svc.provision(context.Background(), oauthProfile{
		Subject: "provider-subject", Handle: "alice", Email: "not-an-address",
	}, "github")
	if err != nil {
		t.Fatalf("provision: %v", err)
	}
	if user.Email != "" {
		t.Fatalf("email = %q, want empty", user.Email)
	}
	if users.created == nil {
		t.Fatal("account was not created")
	}
}

func TestOAuthProvisionMapsUniqueRaceToConflict(t *testing.T) {
	users := &provisionUsers{createErr: entity.ErrDuplicate}
	svc := provisionService(users)

	_, err := svc.provision(context.Background(), oauthProfile{
		Subject: "provider-subject", Handle: "alice", Email: "alice@example.com",
	}, "github")
	if status.Code(err) != codes.AlreadyExists {
		t.Fatalf("code = %v, want AlreadyExists (err = %v)", status.Code(err), err)
	}
}

func TestOAuthProvisionDerivesHandleAndNickname(t *testing.T) {
	users := &provisionUsers{}
	svc := provisionService(users)

	user, err := svc.provision(context.Background(), oauthProfile{
		Subject: "provider-subject", Handle: "Alice", DisplayName: "Alice Zhang",
	}, "github")
	if err != nil {
		t.Fatalf("provision: %v", err)
	}
	if user.Username != "alice" {
		t.Fatalf("username = %q, want alice", user.Username)
	}
	if user.Nickname != "Alice Zhang" {
		t.Fatalf("nickname = %q, want the display name", user.Nickname)
	}
	if users.created == nil || users.created.Nickname != "Alice Zhang" {
		t.Fatalf("stored user = %+v, want the nickname persisted", users.created)
	}
}

func TestOAuthProvisionFallsBackToProviderAndHash(t *testing.T) {
	profile := oauthProfile{Subject: "user-1", DisplayName: "张三"}
	base, _ := provisionUsername(profile, "github", "")
	if !strings.HasPrefix(base, "github"+provisionSuffix("github", "user-1")) {
		t.Fatalf("username = %q, want the provider plus the subject hash", base)
	}
	if again, _ := provisionUsername(profile, "github", ""); again != base {
		t.Fatalf("username is not deterministic: %q then %q", base, again)
	}
	if !entity.ValidUsername(base) {
		t.Fatalf("username = %q is not a valid handle", base)
	}
	if strings.ContainsRune(base, '张') {
		t.Fatalf("username = %q kept a non-ASCII display name", base)
	}
}

func TestOAuthProvisionSuffixesCollidingHandle(t *testing.T) {
	users := &provisionUsers{duplicates: 1}
	svc := provisionService(users)

	user, err := svc.provision(context.Background(), oauthProfile{
		Subject: "user-1", Handle: "alice",
	}, "github")
	if err != nil {
		t.Fatalf("provision: %v", err)
	}
	want := "alice" + provisionSuffix("github", "user-1")
	if user.Username != want {
		t.Fatalf("username = %q, want the retried suffix %q", user.Username, want)
	}
}

func TestOAuthProvisionUsernameStaysWithinTheHandleLimit(t *testing.T) {
	profile := oauthProfile{Subject: "user-1", Handle: strings.Repeat("a", 40)}
	base, suffixed := provisionUsername(profile, "github", "")
	if len(base) != provisionUsernameMax-len(provisionSuffix("github", "user-1")) {
		t.Fatalf("base length = %d, want the suffix to be reserved", len(base))
	}
	for _, name := range []string{base, suffixed} {
		if !entity.ValidUsername(name) {
			t.Fatalf("username = %q is not a valid handle", name)
		}
	}
}

func TestOAuthProvisionNicknameIsSanitized(t *testing.T) {
	cases := []struct {
		input string
		want  string
	}{
		{"  Alice\u0000 Zhang ", "Alice Zhang"},
		{"", ""},
		{strings.Repeat("张", entity.MaxNicknameRunes+5), strings.Repeat("张", entity.MaxNicknameRunes)},
	}
	for _, tc := range cases {
		if got := provisionNickname(oauthProfile{DisplayName: tc.input}); got != tc.want {
			t.Fatalf("nickname(%q) = %q, want %q", tc.input, got, tc.want)
		}
	}
}

func provisionSuffix(provider, subject string) string {
	sum := sha256.Sum256([]byte(provider + "\x00" + subject))
	return "-" + hex.EncodeToString(sum[:4])
}
