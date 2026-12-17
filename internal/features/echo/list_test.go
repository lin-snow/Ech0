package echo

import (
	"context"
	"errors"
	"testing"
	"time"
	"uuid"

	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	"github.com/lin-snow/ech0/internal/auth"
	"github.com/lin-snow/ech0/internal/auth/authz"
	"github.com/lin-snow/ech0/internal/entity"
	"github.com/lin-snow/ech0/internal/pagination"
	apipb "github.com/lin-snow/ech0/proto/gen/ech0/api/v1"
)

type listEchoStore struct {
	EchoStore
	called bool
	filter EchoFilter
	page   pagination.Page[entity.Echo]
	err    error
}

func (s *listEchoStore) ListPage(_ context.Context, in EchoFilter) (pagination.Page[entity.Echo], error) {
	s.called = true
	s.filter = in
	return s.page, s.err
}

type listUserIndex struct {
	UserIndex
	user    entity.User
	found   bool
	err     error
	calls   int
	queried string
}

func (u *listUserIndex) LookupByUsername(_ context.Context, username string) (entity.User, bool, error) {
	u.calls++
	u.queried = username
	return u.user, u.found, u.err
}

func listService(store EchoStore, users UserIndex) *EchoService {
	return &EchoService{echoes: store, users: users}
}

func memberActor(id entity.UserID) authz.Actor {
	now := time.Now()
	return authz.NewActor(auth.IdentityFromCredential(entity.CredentialRecord{
		Credential: entity.Credential{
			Base:   entity.Base[entity.CredentialID]{ID: entity.CredentialID{1}},
			UserID: id,
			Kind:   entity.CredentialKindSession,
			AuthAt: now,
		},
		Role:   entity.UserRoleMember,
		Status: entity.UserStatusActive,
	}))
}

func TestListFiltersByAuthorUsername(t *testing.T) {
	authorID := entity.UserID(uuid.NewV7())
	store := &listEchoStore{}
	users := &listUserIndex{
		user:  entity.User{Base: entity.Base[entity.UserID]{ID: authorID}, Username: "test"},
		found: true,
	}
	page, err := listService(store, users).List(context.Background(), authz.Actor{}, EchoListInput{
		AuthorUsername: "  TeSt  ",
	})
	if err != nil {
		t.Fatalf("List: %v", err)
	}
	if !store.called {
		t.Fatal("store was not queried")
	}
	if store.filter.AuthorID == nil || *store.filter.AuthorID != authorID {
		t.Fatalf("AuthorID = %v, want %v", store.filter.AuthorID, authorID)
	}
	if store.filter.ViewerID != nil {
		t.Fatalf("ViewerID = %v, want nil for anonymous caller", store.filter.ViewerID)
	}
	if store.filter.Visibility == nil || *store.filter.Visibility != entity.VisibilityPublic {
		t.Fatalf("Visibility = %v, want public for anonymous caller", store.filter.Visibility)
	}
	if users.queried != "test" {
		t.Fatalf("LookupByUsername(%q), want normalized lowercase", users.queried)
	}
	if len(page.Items) != 0 {
		t.Fatalf("Items = %d, want 0", len(page.Items))
	}
}

func TestListUnknownAuthorReturnsEmptyPage(t *testing.T) {
	store := &listEchoStore{}
	users := &listUserIndex{}
	page, err := listService(store, users).List(context.Background(), authz.Actor{}, EchoListInput{
		AuthorUsername: "ghost",
	})
	if err != nil {
		t.Fatalf("List: %v", err)
	}
	if store.called {
		t.Fatal("store was queried for an unknown author")
	}
	if page.Items == nil || len(page.Items) != 0 || page.NextPageToken != "" {
		t.Fatalf("page = %+v, want empty page with empty token", page)
	}
	if users.calls != 1 {
		t.Fatalf("LookupByUsername calls = %d, want 1", users.calls)
	}
}

func TestListAuthorLookupFailureIsInternal(t *testing.T) {
	store := &listEchoStore{}
	users := &listUserIndex{err: errors.New("lookup failed")}
	_, err := listService(store, users).List(context.Background(), authz.Actor{}, EchoListInput{
		AuthorUsername: "test",
	})
	if status.Code(err) != codes.Internal {
		t.Fatalf("code = %v, err = %v, want Internal", status.Code(err), err)
	}
	if store.called {
		t.Fatal("store was queried after a lookup failure")
	}
}

func TestListRejectsMineWithAuthorUsername(t *testing.T) {
	store := &listEchoStore{}
	users := &listUserIndex{}
	actor := memberActor(entity.UserID(uuid.NewV7()))
	_, err := listService(store, users).List(context.Background(), actor, EchoListInput{
		Mine:           true,
		AuthorUsername: "test",
	})
	if status.Code(err) != codes.InvalidArgument {
		t.Fatalf("code = %v, err = %v, want InvalidArgument", status.Code(err), err)
	}
	if users.calls != 0 || store.called {
		t.Fatalf("lookup calls = %d, store called = %v; want neither", users.calls, store.called)
	}
}

func TestListPageTokenIsBoundToAuthor(t *testing.T) {
	authorID := entity.UserID(uuid.NewV7())
	next := pagination.Key{Sort: 1_700_000_000_000, ID: uuid.NewV7().String()}
	store := &listEchoStore{page: pagination.Page[entity.Echo]{Next: &next}}
	users := &listUserIndex{
		user:  entity.User{Base: entity.Base[entity.UserID]{ID: authorID}, Username: "test"},
		found: true,
	}
	svc := listService(store, users)
	ctx := context.Background()

	first, err := svc.List(ctx, authz.Actor{}, EchoListInput{AuthorUsername: "test", PageSize: 1})
	if err != nil {
		t.Fatalf("first page: %v", err)
	}
	if first.NextPageToken == "" {
		t.Fatal("first page returned no next_page_token")
	}

	if _, err := svc.List(ctx, authz.Actor{}, EchoListInput{
		AuthorUsername: "test",
		PageSize:       1,
		PageToken:      first.NextPageToken,
	}); err != nil {
		t.Fatalf("same-author token rejected: %v", err)
	}

	_, err = svc.List(ctx, authz.Actor{}, EchoListInput{
		AuthorUsername: "other",
		PageSize:       1,
		PageToken:      first.NextPageToken,
	})
	if status.Code(err) != codes.InvalidArgument {
		t.Fatalf("cross-author token: code = %v, err = %v, want InvalidArgument", status.Code(err), err)
	}
}

func TestHandlerListEchoesPassesAuthorUsername(t *testing.T) {
	authorID := entity.UserID(uuid.NewV7())
	store := &listEchoStore{}
	users := &listUserIndex{
		user:  entity.User{Base: entity.Base[entity.UserID]{ID: authorID}, Username: "test"},
		found: true,
	}
	h := &Handler{svc: listService(store, users)}
	if _, err := h.ListEchoes(context.Background(), &apipb.ListEchoesRequest{AuthorUsername: "test"}); err != nil {
		t.Fatalf("ListEchoes: %v", err)
	}
	if store.filter.AuthorID == nil || *store.filter.AuthorID != authorID {
		t.Fatalf("AuthorID = %v, want %v", store.filter.AuthorID, authorID)
	}
}
