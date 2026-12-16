package connect

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"
	"uuid"

	"google.golang.org/protobuf/encoding/protojson"
	"google.golang.org/protobuf/types/known/timestamppb"

	"github.com/lin-snow/ech0/internal/apierror"
	"github.com/lin-snow/ech0/internal/entity"
	apipb "github.com/lin-snow/ech0/proto/gen/ech0/api/v1"
)

func fakeEcho(id uuid.UUID, at time.Time, visibility string) *apipb.Echo {
	return &apipb.Echo{
		Id:             entity.EchoIDPrefix.Format(id),
		AuthorId:       "user_remote",
		Content:        "hello",
		Visibility:     visibility,
		CreateTime:     timestamppb.New(at),
		UpdateTime:     timestamppb.New(at),
		AuthorUsername: "peer-user",
	}
}

func echoPageServer(t *testing.T, respond func(token string) *apipb.ListEchoesResponse) *httptest.Server {
	t.Helper()
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/api/v1/echoes" {
			http.NotFound(w, r)
			return
		}
		if got := r.URL.Query().Get("visibility"); got != "public" {
			t.Errorf("visibility = %q", got)
		}
		page := respond(r.URL.Query().Get("page_token"))
		body, err := protojson.Marshal(page)
		if err != nil {
			t.Fatalf("marshal page: %v", err)
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write(body)
	}))
	t.Cleanup(server.Close)
	return server
}

func testPeer(t *testing.T, instanceID, url string) entity.ConnectPeer {
	t.Helper()
	now := time.Now().UTC()
	return entity.ConnectPeer{
		Mutable:     entity.NewMutable(entity.NewConnectPeerID(), now),
		InstanceID:  instanceID,
		URL:         url,
		Name:        instanceID,
		Status:      entity.ConnectPeerOK,
		Enabled:     true,
		LastProbeAt: &now,
	}
}

func TestFeedMergesPeersAndPagesTheSession(t *testing.T) {
	t1 := time.Unix(1_000, 0).UTC()
	t2 := t1.Add(time.Second)
	t3 := t2.Add(time.Second)

	aEcho2 := fakeEcho(uuid.NewV7(), t2, "public")
	aEcho1 := fakeEcho(uuid.NewV7(), t1, "public")
	bEcho3 := fakeEcho(uuid.NewV7(), t3, "public")
	bEcho0 := fakeEcho(uuid.NewV7(), t1.Add(-time.Second), "public")

	serverA := echoPageServer(t, func(string) *apipb.ListEchoesResponse {
		return &apipb.ListEchoesResponse{Echoes: []*apipb.Echo{aEcho2, aEcho1}}
	})
	serverB := echoPageServer(t, func(string) *apipb.ListEchoesResponse {
		return &apipb.ListEchoesResponse{Echoes: []*apipb.Echo{bEcho3, bEcho0}}
	})

	store := newFakePeerStore(
		testPeer(t, "ins_a", serverA.URL),
		testPeer(t, "ins_b", serverB.URL),
	)
	feed := NewFeed(store, fakeEgress{client: http.DefaultClient})

	first, err := feed.Page(context.Background(), 3, "")
	if err != nil {
		t.Fatalf("first page: %v", err)
	}
	if len(first.Items) != 3 || first.NextPageToken == "" {
		t.Fatalf("first page = %d items, token %q", len(first.Items), first.NextPageToken)
	}
	want := []*apipb.Echo{bEcho3, aEcho2, aEcho1}
	for i, item := range first.Items {
		if item.GetEcho().GetId() != want[i].GetId() {
			t.Fatalf("item %d = %s, want %s", i, item.GetEcho().GetId(), want[i].GetId())
		}
		if item.GetEcho().GetAuthorId() != "" {
			t.Fatal("remote author_id was not cleared")
		}
	}

	second, err := feed.Page(context.Background(), 3, first.NextPageToken)
	if err != nil {
		t.Fatalf("second page: %v", err)
	}
	if len(second.Items) != 1 || second.Items[0].GetEcho().GetId() != bEcho0.GetId() {
		t.Fatalf("second page = %+v", second.Items)
	}
	if second.NextPageToken != "" {
		t.Fatalf("second next token = %q", second.NextPageToken)
	}
}

func TestFeedPartialPageFromFailedPeer(t *testing.T) {
	okEcho := fakeEcho(uuid.NewV7(), time.Unix(2_000, 0).UTC(), "public")
	bad := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		http.Error(w, "boom", http.StatusInternalServerError)
	}))
	t.Cleanup(bad.Close)
	good := echoPageServer(t, func(string) *apipb.ListEchoesResponse {
		return &apipb.ListEchoesResponse{Echoes: []*apipb.Echo{okEcho}}
	})

	store := newFakePeerStore(
		testPeer(t, "ins_bad", bad.URL),
		testPeer(t, "ins_ok", good.URL),
	)
	feed := NewFeed(store, fakeEgress{client: http.DefaultClient})

	page, err := feed.Page(context.Background(), 10, "")
	if err != nil {
		t.Fatalf("page: %v", err)
	}
	if !page.GetPartial() || len(page.GetErrors()) != 1 {
		t.Fatalf("partial = %v errors = %d", page.GetPartial(), len(page.GetErrors()))
	}
	if len(page.Items) != 1 || page.Items[0].GetEcho().GetId() != okEcho.GetId() {
		t.Fatalf("items = %+v", page.Items)
	}
}

func TestFeedDropsNonPublicEchoAndMarksPeer(t *testing.T) {
	leak := fakeEcho(uuid.NewV7(), time.Unix(3_000, 0).UTC(), "protected")
	server := echoPageServer(t, func(string) *apipb.ListEchoesResponse {
		return &apipb.ListEchoesResponse{Echoes: []*apipb.Echo{leak}}
	})
	store := newFakePeerStore(testPeer(t, "ins_leak", server.URL))
	feed := NewFeed(store, fakeEgress{client: http.DefaultClient})

	page, err := feed.Page(context.Background(), 10, "")
	if err != nil {
		t.Fatalf("page: %v", err)
	}
	if len(page.Items) != 0 || !page.GetPartial() {
		t.Fatalf("items = %d partial = %v", len(page.Items), page.GetPartial())
	}
}

func TestFeedKeepsAttachmentLocatorRelative(t *testing.T) {
	fileID := entity.FileIDPrefix.Format(uuid.NewV7())
	echo := fakeEcho(uuid.NewV7(), time.Unix(4_000, 0).UTC(), "public")
	echo.Attachments = []*apipb.Attachment{{
		Position: 0,
		File:     &apipb.File{Id: fileID, ExternalUrl: ""},
	}}
	server := echoPageServer(t, func(string) *apipb.ListEchoesResponse {
		return &apipb.ListEchoesResponse{Echoes: []*apipb.Echo{echo}}
	})
	store := newFakePeerStore(testPeer(t, "ins_media", server.URL))
	feed := NewFeed(store, fakeEgress{client: http.DefaultClient})

	page, err := feed.Page(context.Background(), 10, "")
	if err != nil {
		t.Fatalf("page: %v", err)
	}
	if len(page.Items) != 1 {
		t.Fatalf("items = %d", len(page.Items))
	}
	item := page.Items[0]
	// A File id is only meaningful on its own instance. The feed keeps it and
	// names the origin, so the client joins them; no peer origin is baked in.
	if got := item.GetEcho().GetAttachments()[0].GetFile().GetId(); got != fileID {
		t.Fatalf("file id = %q, want %q", got, fileID)
	}
	if item.GetEcho().GetAuthorId() != "" {
		t.Fatalf("author id = %q, want empty", item.GetEcho().GetAuthorId())
	}
	if item.GetOrigin().GetUrl() != server.URL {
		t.Fatalf("origin url = %q, want %q", item.GetOrigin().GetUrl(), server.URL)
	}
	if item.GetRemoteUrl() != server.URL+"/echo/"+echo.GetId() {
		t.Fatalf("remote_url = %q", item.GetRemoteUrl())
	}
}

func TestFeedExpiredCursor(t *testing.T) {
	feed := NewFeed(newFakePeerStore(), fakeEgress{client: http.DefaultClient})
	_, err := feed.Page(context.Background(), 10, "expired")
	var apiErr *apierror.Error
	if !errors.As(err, &apiErr) || apiErr.Reason() != reasonCursorExpired {
		t.Fatalf("error = %v", err)
	}
}
