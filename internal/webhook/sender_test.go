package webhook

import (
	"context"
	"encoding/base64"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/lin-snow/ech0/internal/entity"
)

func TestSignKnownVector(t *testing.T) {
	key := []byte("0123456789abcdef0123456789abcdef")
	got := Sign(key, "evt_test", "1700000000", []byte(`{"id":"evt_test"}`))
	const want = "XLxUv5muczfkw0krSrjHeUt5Ozu5zI4qXe+G0q73AZA="
	if got != want {
		t.Fatalf("signature = %q, want %q", got, want)
	}
}

func TestGenerateAndDecodeSecret(t *testing.T) {
	secret, err := GenerateSecret()
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(secret, "whsec_") {
		t.Fatalf("secret = %q, want whsec_ prefix", secret)
	}
	key, err := DecodeSecret(secret)
	if err != nil {
		t.Fatal(err)
	}
	if len(key) != 32 {
		t.Fatalf("key length = %d, want 32", len(key))
	}
	if _, err := DecodeSecret("not-a-secret"); err == nil {
		t.Fatal("DecodeSecret accepted a malformed secret")
	}
}

func TestSenderSetsSignedHeaders(t *testing.T) {
	var gotID, gotTimestamp, gotSignature, gotBody string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		gotID = r.Header.Get("webhook-id")
		gotTimestamp = r.Header.Get("webhook-timestamp")
		gotSignature = r.Header.Get("webhook-signature")
		gotBody = string(body)
		w.WriteHeader(http.StatusNoContent)
	}))
	defer server.Close()

	key := []byte("0123456789abcdef0123456789abcdef")
	secret := "whsec_" + base64.StdEncoding.EncodeToString(key)
	sender := NewSenderWithClient(server.Client())
	sender.now = func() time.Time { return time.Unix(1700000000, 0) }
	body := []byte(`{"id":"evt_test"}`)
	result := sender.Send(context.Background(), Endpoint{
		ID:      entity.NewWebhookID(),
		URL:     server.URL,
		Events:  []string{TypeEchoCreated},
		Enabled: true,
		Secret:  []byte(secret),
	}, "evt_test", TypeEchoCreated, body)

	if !result.OK() {
		t.Fatalf("send result = %+v", result)
	}
	if gotID != "evt_test" || gotTimestamp != "1700000000" {
		t.Fatalf("headers id=%q timestamp=%q", gotID, gotTimestamp)
	}
	if gotBody != string(body) {
		t.Fatalf("body = %q, want %q", gotBody, body)
	}
	wantSignature := "v1," + Sign(key, "evt_test", "1700000000", body)
	if gotSignature != wantSignature {
		t.Fatalf("signature = %q, want %q", gotSignature, wantSignature)
	}
}

func TestResultRetryable(t *testing.T) {
	cases := []struct {
		name   string
		result Result
		want   bool
	}{
		{"ok", Result{StatusCode: 204}, false},
		{"timeout", Result{Class: "timeout"}, true},
		{"network", Result{Class: "network"}, true},
		{"408", Result{Class: "http", StatusCode: 408}, true},
		{"425", Result{Class: "http", StatusCode: 425}, true},
		{"429", Result{Class: "http", StatusCode: 429}, true},
		{"500", Result{Class: "http", StatusCode: 500}, true},
		{"501", Result{Class: "http", StatusCode: 501}, true},
		{"400", Result{Class: "http", StatusCode: 400}, false},
		{"302", Result{Class: "http", StatusCode: 302}, false},
		{"request", Result{Class: "request"}, false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := tc.result.Retryable(); got != tc.want {
				t.Fatalf("Retryable() = %v, want %v", got, tc.want)
			}
		})
	}
}
