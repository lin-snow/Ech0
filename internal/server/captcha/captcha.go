// SPDX-License-Identifier: AGPL-3.0-or-later
// Copyright (C) 2025-2026 lin-snow

// Package captcha owns the proof-of-work challenge surface. It mounts the
// gocap transport at /cap/{site}/... and exposes the one check the auth
// handlers need. Rate limiting stays with the process limiter: this module
// disables the engine's own limiter so an operator has a single budget.
package captcha

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"fmt"
	"net/http"
	"strings"
	"sync"

	"github.com/lin-snow/ech0/internal/apierror"
	"github.com/lin-snow/ech0/internal/setting"
	gocap "github.com/lin-snow/ech0/pkg/gocap/cap"
)

const (
	// SiteKey is the only site this instance registers. The widget endpoint is
	// /cap/SiteKey; there is no multi-tenant challenge surface.
	SiteKey = "ech0"

	// Endpoint is the URL prefix a browser widget points at.
	Endpoint = "/cap/" + SiteKey

	challengeCount = 50
	saltSize       = 32
)

// Service implements server.Module and the auth package's Captcha contract.
// Settings is the consumer-side read surface the challenge policy needs.
type Settings interface {
	Snapshot() *setting.Snapshot
}

type Service struct {
	settings Settings
	engine   *gocap.Engine
	secret   string

	mu         sync.Mutex
	difficulty int
}

// New builds the engine and registers the fixed site with the default
// difficulty. The site secret lives only in this process, matching the
// in-memory challenge store: a restart invalidates every outstanding token.
func New(settings Settings) (*Service, error) {
	engine, err := gocap.New(gocap.WithRateLimit(0, 0))
	if err != nil {
		return nil, fmt.Errorf("captcha: engine: %w", err)
	}
	secret, err := newSecret()
	if err != nil {
		_ = engine.Close()
		return nil, err
	}
	svc := &Service{settings: settings, engine: engine, secret: secret, difficulty: setting.DefaultCaptcha().Difficulty}
	if err := svc.register(svc.difficulty); err != nil {
		_ = engine.Close()
		return nil, err
	}
	return svc, nil
}

// Endpoint reports the transport prefix the browser widget points at.
func (s *Service) Endpoint() string { return Endpoint }

// Register mounts the challenge/redeem transport. siteverify stays reachable
// but useless without the process secret, which never leaves this package.
func (s *Service) Register(mux *http.ServeMux) error {
	mux.Handle("/cap/", http.StripPrefix("/cap", s.engine.Handler()))
	return nil
}

// Apply is the hot-group applier. The engine has no in-place update, so a
// difficulty change re-registers the site and rotates its token secret; the
// store is per-process anyway, so in-flight challenges are already disposable.
func (s *Service) Apply(_ context.Context, value any) error {
	cfg, ok := value.(setting.Captcha)
	if !ok {
		return fmt.Errorf("captcha: unexpected setting type %T", value)
	}
	difficulty := cfg.Difficulty
	if difficulty < 2 || difficulty > 6 {
		difficulty = setting.DefaultCaptcha().Difficulty
	}

	s.mu.Lock()
	defer s.mu.Unlock()
	if difficulty == s.difficulty {
		return nil
	}
	if err := s.register(difficulty); err != nil {
		return err
	}
	s.difficulty = difficulty
	return nil
}

// Config returns the current policy. The snapshot read is lock-free and cheap
// enough for the login path.
func (s *Service) Config() setting.Captcha {
	if s.settings == nil {
		return setting.DefaultCaptcha()
	}
	cfg, ok := setting.Value[setting.Captcha](s.settings.Snapshot(), setting.KeyCaptcha)
	if !ok {
		return setting.DefaultCaptcha()
	}
	return cfg
}

// Verify consumes one redeem token. A token is single-use, so a caller that
// rejects the request afterwards (wrong password) must solve a new challenge.
func (s *Service) Verify(token string) error {
	if strings.TrimSpace(token) == "" {
		return apierror.InvalidField("captchaToken", "is required")
	}
	ok, err := s.engine.SiteVerify(SiteKey, s.secret, token)
	if err != nil {
		return apierror.Internal(err)
	}
	if !ok {
		return apierror.FailedPrecondition(apierror.ReasonPreconditionFailed, "captcha verification failed; solve the challenge again")
	}
	return nil
}

// Close stops the challenge store's garbage collector.
func (s *Service) Close() error { return s.engine.Close() }

func (s *Service) register(difficulty int) error {
	err := s.engine.RegisterSite(gocap.SiteRegistration{
		SiteKey:        SiteKey,
		Secret:         s.secret,
		Difficulty:     difficulty,
		ChallengeCount: challengeCount,
		SaltSize:       saltSize,
	})
	if err != nil {
		return fmt.Errorf("captcha: register site: %w", err)
	}
	return nil
}

func newSecret() (string, error) {
	buf := make([]byte, 32)
	if _, err := rand.Read(buf); err != nil {
		return "", fmt.Errorf("captcha: secret: %w", err)
	}
	return hex.EncodeToString(buf), nil
}
