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

	"github.com/lin-snow/ech0/internal/db"
	"github.com/lin-snow/ech0/internal/entity"
	"github.com/lin-snow/ech0/internal/handler"
	"github.com/lin-snow/ech0/internal/repository"
	"github.com/lin-snow/ech0/internal/server/api"
	"github.com/lin-snow/ech0/internal/service"
	"github.com/lin-snow/ech0/internal/setting"
)

type handlerCommentSettings struct{ store *setting.Store }

func (s handlerCommentSettings) Snapshot() *setting.Snapshot { return s.store.Snapshot() }

func newCommentHandler(t *testing.T) (http.Handler, *repository.Echoes, entity.Echo, entity.User) {
	t.Helper()
	database, err := db.Open(context.Background(), db.Config{Path: filepath.Join(t.TempDir(), "comment-handler.db")})
	if err != nil {
		t.Fatalf("db: %v", err)
	}
	t.Cleanup(func() { _ = database.Close() })

	users := repository.NewUsers(database.DB())
	echoes := repository.NewEchoes(database.DB())
	comments := repository.NewComments(database.DB())
	now := time.Now().UTC().Truncate(time.Microsecond)
	owner := entity.User{
		Mutable:  entity.NewMutable(entity.UserID(uuid.NewV7()), now),
		Username: "owner",
		Email:    "owner@example.com",
		Role:     entity.UserRoleOwner,
		Status:   entity.UserStatusActive,
	}
	if err := users.Create(context.Background(), owner); err != nil {
		t.Fatalf("create owner: %v", err)
	}
	echo := entity.NewEcho(entity.EchoID(uuid.NewV7()), owner.ID, now)
	echo.Content = "post"
	if err := echoes.Create(context.Background(), echo); err != nil {
		t.Fatalf("create echo: %v", err)
	}
	comment := entity.NewComment(entity.CommentID(uuid.NewV7()), echo.ID, now)
	comment.AuthorName = "guest"
	comment.AuthorEmail = "guest@example.com"
	comment.Content = "hello"
	comment.Status = entity.CommentStatusApproved
	if err := comments.Create(context.Background(), comment); err != nil {
		t.Fatalf("create comment: %v", err)
	}

	store := setting.NewStore()
	store.Publish(setting.Entry{Key: setting.KeyComment, Revision: 1, Value: setting.DefaultComment()})
	commentSvc := service.NewCommentService(comments, echoes, users, handlerCommentSettings{store}, nil, nil, nil, "test-secret")
	apiSvc := service.NewAPIService(nil, nil)
	apiSvc.SetComment(commentSvc)
	mux := http.NewServeMux()
	if err := api.New(handler.NewAPIHandler(apiSvc, nil)).Register(mux); err != nil {
		t.Fatalf("register: %v", err)
	}
	return mux, echoes, echo, owner
}

func TestListEchoCommentsHTTP(t *testing.T) {
	mux, _, echo, _ := newCommentHandler(t)
	req := httptest.NewRequestWithContext(context.Background(), http.MethodGet,
		"/api/v1/echo/"+echo.ID.Format()+"/comments", nil)
	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, body = %s", rec.Code, rec.Body.String())
	}
	var body struct {
		Items []struct {
			Content string `json:"content"`
		} `json:"items"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if len(body.Items) != 1 || body.Items[0].Content != "hello" {
		t.Fatalf("body = %s", rec.Body.String())
	}
	if strings.Contains(rec.Body.String(), "authorEmail") || strings.Contains(rec.Body.String(), "guest@example.com") {
		t.Fatalf("public projection leaked email: %s", rec.Body.String())
	}
}

func TestListEchoCommentsHidesPrivateHTTP(t *testing.T) {
	mux, echoes, _, owner := newCommentHandler(t)
	now := time.Now().UTC().Truncate(time.Microsecond)
	private := entity.NewEcho(entity.EchoID(uuid.NewV7()), owner.ID, now)
	private.Content = "secret"
	private.Visibility = entity.VisibilityPrivate
	if err := echoes.Create(context.Background(), private); err != nil {
		t.Fatalf("create private echo: %v", err)
	}
	req := httptest.NewRequestWithContext(context.Background(), http.MethodGet,
		"/api/v1/echo/"+private.ID.Format()+"/comments", nil)
	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, req)
	if rec.Code != http.StatusNotFound {
		t.Fatalf("status = %d, body = %s", rec.Code, rec.Body.String())
	}
}
