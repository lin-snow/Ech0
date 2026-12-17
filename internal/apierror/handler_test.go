package apierror_test

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/lin-snow/ech0/internal/apierror"
	"github.com/lin-snow/ech0/internal/auth"
	"github.com/lin-snow/ech0/internal/auth/audit"
	"github.com/lin-snow/ech0/internal/auth/authz"
	"github.com/lin-snow/ech0/internal/entity"
)

func TestSessionStaleAdvertisesMaxAge(t *testing.T) {
	rec := httptest.NewRecorder()
	req := httptest.NewRequestWithContext(t.Context(), "POST", "/api/v1/auth/tokens", nil)
	apierror.Write(rec, req, &authz.DenialError{Reason: authz.ReasonSessionStale})
	var body struct {
		Details []struct {
			Metadata map[string]string `json:"metadata"`
		} `json:"details"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if len(body.Details) == 0 {
		t.Fatalf("no details in %s", rec.Body.String())
	}
	if got := body.Details[0].Metadata["max_age"]; got != "900" {
		t.Fatalf("max_age = %q, want 900", got)
	}
}

func TestDenialMapping(t *testing.T) {
	cases := []struct {
		reason authz.Reason
		status int
		wire   string
	}{
		{authz.ReasonUnauthenticated, http.StatusUnauthorized, "UNAUTHENTICATED"},
		{authz.ReasonScopeMissing, http.StatusForbidden, "SCOPE_MISSING"},
		{authz.ReasonSessionRequired, http.StatusForbidden, "SESSION_REQUIRED"},
		{authz.ReasonSessionStale, http.StatusForbidden, "SESSION_STALE"},
		{authz.ReasonNotOwner, http.StatusForbidden, "NOT_OWNER"},
		{authz.ReasonRoleInsufficient, http.StatusForbidden, "ROLE_INSUFFICIENT"},
		{authz.ReasonHidden, http.StatusNotFound, "ECHO_NOT_FOUND"},
	}
	for _, tc := range cases {
		t.Run(string(tc.reason), func(t *testing.T) {
			rec := httptest.NewRecorder()
			req := httptest.NewRequestWithContext(t.Context(), "GET", "/api/v1/echoes/1", nil)
			apierror.Write(rec, req, &authz.DenialError{
				Action:   "echo.read",
				Resource: authz.ResourceEcho,
				Reason:   tc.reason,
			})
			if rec.Code != tc.status {
				t.Fatalf("status = %d, want %d", rec.Code, tc.status)
			}
			if got := reasonOf(t, rec.Body.Bytes()); got != tc.wire {
				t.Fatalf("reason = %q, want %q", got, tc.wire)
			}
		})
	}
}

func TestIndeterminateIsUnavailableAndNeverADenial(t *testing.T) {
	rec := httptest.NewRecorder()
	req := httptest.NewRequestWithContext(t.Context(), "GET", "/api/v1/echoes/1", nil)
	apierror.Write(rec, req, &authz.IndeterminateError{Err: context.DeadlineExceeded})
	if rec.Code != http.StatusServiceUnavailable {
		t.Fatalf("status = %d, want 503", rec.Code)
	}
	if got := reasonOf(t, rec.Body.Bytes()); got != string(apierror.ReasonUnavailable) {
		t.Fatalf("reason = %q, want %q", got, apierror.ReasonUnavailable)
	}
}

func TestWriteRecordsOneDenialPerRequest(t *testing.T) {
	sink := &recordingSink{}
	ctx := audit.With(context.Background(), sink, "req-1")
	ctx = authz.WithActor(ctx, actor(entity.UserID{7}))
	req := httptest.NewRequestWithContext(ctx, "GET", "/api/v1/echoes/1", nil)
	denial := &authz.DenialError{Action: "echo.delete", Resource: authz.ResourceEcho, Reason: authz.ReasonHidden}

	apierror.Write(httptest.NewRecorder(), req, denial)
	apierror.Write(httptest.NewRecorder(), req, denial)

	if len(sink.records) != 1 {
		t.Fatalf("records = %d, want 1 per request", len(sink.records))
	}
	got := sink.records[0]
	if got.Action != "echo.delete" || got.Reason != authz.ReasonHidden || got.RequestID != "req-1" {
		t.Fatalf("record = %+v", got)
	}
	if got.ActorID != (entity.UserID{7}) {
		t.Fatalf("actor = %v, want 7", got.ActorID)
	}
}

// reasonOf digs the ErrorInfo reason out of the protojson status body.
func reasonOf(t *testing.T, body []byte) string {
	t.Helper()
	var payload struct {
		Details []struct {
			Reason string `json:"reason"`
		} `json:"details"`
	}
	if err := json.Unmarshal(body, &payload); err != nil {
		t.Fatalf("decode body %s: %v", body, err)
	}
	for _, d := range payload.Details {
		if d.Reason != "" {
			return d.Reason
		}
	}
	return ""
}

type recordingSink struct {
	records []audit.Record
}

func (s *recordingSink) Emit(_ context.Context, r audit.Record) {
	s.records = append(s.records, r)
}

func actor(id entity.UserID) authz.Actor {
	return authz.NewActor(auth.IdentityFromCredential(entity.CredentialRecord{
		Credential: entity.Credential{
			Base:   entity.Base[entity.CredentialID]{CreatedAt: time.Now()},
			UserID: id,
			Kind:   entity.CredentialKindSession,
		},
		Role:   entity.UserRoleMember,
		Status: entity.UserStatusActive,
	}))
}
