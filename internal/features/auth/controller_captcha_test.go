// SPDX-License-Identifier: AGPL-3.0-or-later
// Copyright (C) 2025-2026 lin-snow

package auth

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"google.golang.org/grpc/codes"

	"github.com/lin-snow/ech0/internal/apierror"
	"github.com/lin-snow/ech0/internal/setting"
)

type stubCaptcha struct {
	cfg     setting.Captcha
	token   string
	checked int
}

func (s *stubCaptcha) Config() setting.Captcha { return s.cfg }

func (s *stubCaptcha) Endpoint() string { return "/cap/ech0" }

func (s *stubCaptcha) Verify(token string) error {
	s.checked++
	if token == "" {
		return apierror.InvalidField("captchaToken", "is required")
	}
	if token != s.token {
		return apierror.FailedPrecondition(apierror.ReasonPreconditionFailed, "captcha verification failed")
	}
	return nil
}

func TestLoginRejectsMissingCaptchaBeforeCredentials(t *testing.T) {
	guard := &stubCaptcha{
		cfg:   setting.Captcha{Enabled: true, ProtectLogin: true},
		token: "solved",
	}
	srv := &Server{captcha: guard}

	rec := httptest.NewRecorder()
	req := httptest.NewRequestWithContext(context.Background(), http.MethodPost, "/api/v1/auth/login",
		strings.NewReader(`{"username":"alice","password":"secret"}`))
	srv.login(rec, req)

	// auth is nil: reaching credential verification would panic. A captcha
	// rejection proves the gate runs first.
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("status = %d, want 400: %s", rec.Code, rec.Body.String())
	}
	var body struct {
		Code    int `json:"code"`
		Details []struct {
			Reason string `json:"reason"`
		} `json:"details"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if body.Code != int(codes.InvalidArgument) {
		t.Fatalf("code = %d, want InvalidArgument", body.Code)
	}
	if !hasReason(body.Details, "FIELD_INVALID") {
		t.Fatalf("reason = %+v, want FIELD_INVALID", body.Details)
	}
	if guard.checked != 1 {
		t.Fatalf("verify called %d times, want 1", guard.checked)
	}
}

func hasReason(details []struct {
	Reason string `json:"reason"`
}, want string,
) bool {
	for _, d := range details {
		if d.Reason == want {
			return true
		}
	}
	return false
}

func TestRegisterRejectsMissingCaptcha(t *testing.T) {
	guard := &stubCaptcha{cfg: setting.Captcha{Enabled: true, ProtectRegister: true}, token: "solved"}
	srv := &Server{captcha: guard}

	rec := httptest.NewRecorder()
	req := httptest.NewRequestWithContext(context.Background(), http.MethodPost, "/api/v1/auth/register",
		strings.NewReader(`{"username":"alice","password":"secret"}`))
	srv.register(rec, req)

	if rec.Code != http.StatusBadRequest {
		t.Fatalf("status = %d, want 400: %s", rec.Code, rec.Body.String())
	}
	if guard.checked != 1 {
		t.Fatalf("verify called %d times, want 1", guard.checked)
	}
}

func TestRequireCaptchaPolicy(t *testing.T) {
	login := func(c setting.Captcha) bool { return c.ProtectLogin }
	enabled := &stubCaptcha{cfg: setting.Captcha{Enabled: true, ProtectLogin: true}, token: "solved"}

	cases := []struct {
		name    string
		guard   Captcha
		token   string
		wantErr bool
	}{
		{"no guard", nil, "", false},
		{"disabled", &stubCaptcha{cfg: setting.Captcha{Enabled: false, ProtectLogin: true}}, "", false},
		{"unprotected point", &stubCaptcha{cfg: setting.Captcha{Enabled: true, ProtectRegister: true}}, "", false},
		{"missing token", enabled, "", true},
		{"wrong token", enabled, "forged", true},
		{"solved token", enabled, "solved", false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			srv := &Server{captcha: tc.guard}
			err := srv.requireCaptcha(tc.token, login)
			if (err != nil) != tc.wantErr {
				t.Fatalf("err = %v, wantErr %v", err, tc.wantErr)
			}
		})
	}
}
