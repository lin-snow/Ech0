package webhook

import (
	"bytes"
	"context"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"strconv"
	"strings"
	"time"
)

// Sender performs one HTTP attempt. Retry policy belongs to the dispatcher;
// this type only classifies one response so the policy is testable.
type Sender struct {
	client *http.Client
	now    func() time.Time
}

// Result is one attempt's outcome. Class is empty on success.
type Result struct {
	StatusCode int
	Class      string
	RetryAfter time.Duration
	Latency    time.Duration
}

func (r Result) OK() bool { return r.StatusCode >= 200 && r.StatusCode < 300 }

// Retryable reports whether the dispatcher may try again.
func (r Result) Retryable() bool {
	if r.OK() {
		return false
	}
	switch r.Class {
	case "timeout", "network":
		return true
	case "http":
		switch r.StatusCode {
		case http.StatusRequestTimeout, http.StatusTooEarly, http.StatusTooManyRequests:
			return true
		}
		return r.StatusCode >= 500 && r.StatusCode <= 599
	default:
		return false
	}
}

// ErrorString is the short, log-safe class written to last_error.
func (r Result) ErrorString() string {
	if r.Class == "http" {
		return "http " + strconv.Itoa(r.StatusCode)
	}
	if r.Class == "" {
		return ""
	}
	return r.Class
}

// NewSender builds the shared client through the egress guard.
func NewSender(guard interface {
	Client(time.Duration) *http.Client
},
) *Sender {
	return &Sender{client: guard.Client(15 * time.Second), now: time.Now}
}

// NewSenderWithClient is for tests and for a composition root that already
// owns a configured client.
func NewSenderWithClient(client *http.Client) *Sender {
	return &Sender{client: client, now: time.Now}
}

// Send posts one signed delivery. The body is never mutated.
func (s *Sender) Send(ctx context.Context, endpoint Endpoint, eventID, eventType string, body []byte) Result {
	key, err := DecodeSecret(string(endpoint.Secret))
	if err != nil {
		return Result{Class: "request"}
	}
	timestamp := strconv.FormatInt(s.now().Unix(), 10)
	signature := Sign(key, eventID, timestamp, body)

	req, err := http.NewRequestWithContext(ctx, http.MethodPost, endpoint.URL, bytes.NewReader(body))
	if err != nil {
		return Result{Class: "request"}
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("User-Agent", "Ech0-Webhook/1")
	req.Header.Set("webhook-id", eventID)
	req.Header.Set("webhook-timestamp", timestamp)
	req.Header.Set("webhook-signature", "v1,"+signature)

	start := time.Now()
	resp, err := s.client.Do(req)
	latency := time.Since(start)
	if err != nil {
		return Result{Class: classify(err), Latency: latency}
	}
	defer func() { _ = resp.Body.Close() }()
	_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, 4<<10))

	result := Result{StatusCode: resp.StatusCode, Latency: latency}
	if result.OK() {
		return result
	}
	result.Class = "http"
	result.RetryAfter = parseRetryAfter(resp.Header.Get("Retry-After"), s.now())
	return result
}

// Sign returns the Standard Webhooks v1 signature over the exact body bytes.
func Sign(key []byte, eventID, timestamp string, body []byte) string {
	mac := hmac.New(sha256.New, key)
	_, _ = mac.Write([]byte(eventID))
	_, _ = mac.Write([]byte("."))
	_, _ = mac.Write([]byte(timestamp))
	_, _ = mac.Write([]byte("."))
	_, _ = mac.Write(body)
	return base64.StdEncoding.EncodeToString(mac.Sum(nil))
}

// GenerateSecret returns whsec_<base64(32 random bytes)>.
func GenerateSecret() (string, error) {
	raw := make([]byte, 32)
	if _, err := rand.Read(raw); err != nil {
		return "", fmt.Errorf("webhook: secret: %w", err)
	}
	return "whsec_" + base64.StdEncoding.EncodeToString(raw), nil
}

// DecodeSecret strips the whsec_ prefix and returns the HMAC key.
func DecodeSecret(secret string) ([]byte, error) {
	secret = strings.TrimSpace(secret)
	if !strings.HasPrefix(secret, "whsec_") {
		return nil, errors.New("webhook: secret must start with whsec_")
	}
	key, err := base64.StdEncoding.DecodeString(strings.TrimPrefix(secret, "whsec_"))
	if err != nil {
		return nil, errors.New("webhook: secret is not valid base64")
	}
	if len(key) == 0 {
		return nil, errors.New("webhook: secret is empty")
	}
	return key, nil
}

func classify(err error) string {
	var netErr net.Error
	if errors.As(err, &netErr) && netErr.Timeout() {
		return "timeout"
	}
	if errors.Is(err, context.DeadlineExceeded) || errors.Is(err, context.Canceled) {
		return "timeout"
	}
	return "network"
}

func parseRetryAfter(raw string, now time.Time) time.Duration {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return 0
	}
	if seconds, err := strconv.Atoi(raw); err == nil {
		if seconds <= 0 {
			return 0
		}
		return time.Duration(seconds) * time.Second
	}
	if when, err := http.ParseTime(raw); err == nil {
		if delay := when.Sub(now); delay > 0 {
			return delay
		}
	}
	return 0
}
