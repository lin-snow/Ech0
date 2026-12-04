package handler_test

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"
	"time"
	"uuid"

	"github.com/lin-snow/ech0/internal/authn"
	"github.com/lin-snow/ech0/internal/authz"
	"github.com/lin-snow/ech0/internal/db"
	"github.com/lin-snow/ech0/internal/entity"
	eventbus "github.com/lin-snow/ech0/internal/event/bus"
	"github.com/lin-snow/ech0/internal/handler"
	"github.com/lin-snow/ech0/internal/repository"
	"github.com/lin-snow/ech0/internal/server/api"
	"github.com/lin-snow/ech0/internal/service"
)

func newUserHandler(t *testing.T) (http.Handler, *repository.Users, entity.User) {
	t.Helper()
	database, err := db.Open(context.Background(), db.Config{Path: filepath.Join(t.TempDir(), "handler.db")})
	if err != nil {
		t.Fatalf("db: %v", err)
	}
	t.Cleanup(func() { _ = database.Close() })

	users := repository.NewUsers(database.DB())
	now := time.Now().UTC().Truncate(time.Microsecond)
	owner := entity.User{
		Mutable:  entity.NewMutable(entity.UserID(uuid.NewV7()), now),
		Username: "owner",
		Email:    "owner@example.com",
		Role:     entity.UserRoleOwner,
		Status:   entity.UserStatusActive,
	}
	member := entity.User{
		Mutable:  entity.NewMutable(entity.UserID(uuid.NewV7()), now.Add(time.Second)),
		Username: "member",
		Email:    "member@example.com",
		Role:     entity.UserRoleMember,
		Status:   entity.UserStatusActive,
	}
	for _, user := range []entity.User{owner, member} {
		if err := users.Create(context.Background(), user); err != nil {
			t.Fatalf("create %s: %v", user.Username, err)
		}
	}

	userSvc := service.NewUserService(users, nil, nil, eventbus.New(eventbus.Options{}))
	h := handler.NewAPIHandler(service.NewAPIService(nil, userSvc), nil)
	mux := http.NewServeMux()
	if err := api.New(h).Register(mux); err != nil {
		t.Fatalf("register: %v", err)
	}
	return mux, users, owner
}

func requestAs(user entity.User, req *http.Request) *http.Request {
	actor := authz.NewActor(authn.NewIdentity(user.ID, authn.KindSession, user.Role, user.Status, "web", entity.CredentialID{}, nil))
	return req.WithContext(authz.WithActor(req.Context(), actor))
}

func TestListUsersHTTP(t *testing.T) {
	mux, _, owner := newUserHandler(t)
	req := requestAs(owner, httptest.NewRequestWithContext(context.Background(), http.MethodGet, "/api/v1/users?page_size=1", nil))
	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, body = %s", rec.Code, rec.Body.String())
	}
	var body struct {
		Items []struct {
			ID       string `json:"id"`
			Username string `json:"username"`
		} `json:"items"`
		NextPageToken string `json:"nextPageToken"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if len(body.Items) != 1 || body.Items[0].Username != "member" || body.NextPageToken == "" {
		t.Fatalf("body = %s", rec.Body.String())
	}
}

func TestUpdateCurrentUserHTTP(t *testing.T) {
	mux, _, owner := newUserHandler(t)
	payload := `{"username":"renamed","email":"renamed@example.com","locale":"zh-CN","timezone":"Asia/Shanghai"}`
	req := requestAs(owner, httptest.NewRequestWithContext(context.Background(), http.MethodPut, "/api/v1/users/me", strings.NewReader(payload)))
	req.Header.Set("Content-Type", "application/json")
	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, body = %s", rec.Code, rec.Body.String())
	}
	var resp struct {
		User struct {
			Username string `json:"username"`
			Email    string `json:"email"`
			Version  string `json:"version"`
		} `json:"user"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &resp); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if resp.User.Username != "renamed" || resp.User.Email != "renamed@example.com" || resp.User.Version != "2" {
		t.Fatalf("user = %+v", resp.User)
	}
}

func TestListUsersHTTPRejectsMember(t *testing.T) {
	mux, users, _ := newUserHandler(t)
	member, err := users.GetByUsername(context.Background(), "member")
	if err != nil {
		t.Fatalf("get member: %v", err)
	}
	req := requestAs(member, httptest.NewRequestWithContext(context.Background(), http.MethodGet, "/api/v1/users", nil))
	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, req)
	if rec.Code != http.StatusForbidden {
		t.Fatalf("status = %d, body = %s", rec.Code, rec.Body.String())
	}
}
