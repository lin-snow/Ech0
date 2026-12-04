package webhook

import (
	"encoding/base64"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/lin-snow/ech0/internal/entity"
	"github.com/lin-snow/ech0/internal/event"
)

func TestDispatcherDeliversSignedEnvelope(t *testing.T) {
	received := make(chan *http.Request, 1)
	body := make(chan string, 1)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var b strings.Builder
		buf := make([]byte, 512)
		for {
			n, err := r.Body.Read(buf)
			b.Write(buf[:n])
			if err != nil {
				break
			}
		}
		body <- b.String()
		received <- r
		w.WriteHeader(http.StatusNoContent)
	}))
	defer server.Close()

	key := []byte("0123456789abcdef0123456789abcdef")
	endpoint := Endpoint{
		ID:      entity.NewWebhookID(),
		URL:     server.URL,
		Events:  []string{TypeEchoCreated},
		Enabled: true,
		Secret:  []byte("whsec_" + base64.StdEncoding.EncodeToString(key)),
	}
	registry := NewRegistry()
	registry.Replace([]Endpoint{endpoint})
	dispatcher := NewDispatcher(registry, NewSenderWithClient(server.Client()), nil)
	dispatcher.Start()
	t.Cleanup(func() {
		dispatcher.Stop()
		dispatcher.Wait()
	})

	if err := dispatcher.accept(event.EchoCreated{Echo: entity.Echo{Content: "hello"}}); err != nil {
		t.Fatal(err)
	}

	select {
	case req := <-received:
		if !strings.HasPrefix(req.Header.Get("webhook-id"), "evt_") {
			t.Fatalf("webhook-id = %q", req.Header.Get("webhook-id"))
		}
		if req.Header.Get("webhook-timestamp") == "" || !strings.HasPrefix(req.Header.Get("webhook-signature"), "v1,") {
			t.Fatalf("missing signature headers: %+v", req.Header)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("timed out waiting for delivery")
	}

	select {
	case got := <-body:
		if !strings.Contains(got, `"echo.created"`) || !strings.Contains(got, `"hello"`) {
			t.Fatalf("body = %s", got)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("timed out waiting for body")
	}
}

func TestDispatcherDropsWhenStopped(t *testing.T) {
	registry := NewRegistry()
	dispatcher := NewDispatcher(registry, NewSenderWithClient(&http.Client{}), nil)
	dispatcher.Stop()
	dispatcher.Wait()
	if err := dispatcher.accept(event.EchoDeleted{Echo: entity.Echo{}}); err != nil {
		t.Fatalf("accept after stop: %v", err)
	}
}
