// SPDX-License-Identifier: AGPL-3.0-or-later
// Copyright (C) 2025-2026 lin-snow

package auth

import "github.com/lin-snow/ech0/internal/setting"

// Captcha is the credential entry-point guard. The implementation lives in
// internal/server/captcha; auth needs only the policy and one verification so
// the two packages stay independent.
type Captcha interface {
	Config() setting.Captcha

	// Endpoint is the mounted challenge transport prefix the browser calls.
	Endpoint() string

	// Verify consumes one solved challenge. A token is single-use, so a caller
	// that rejects the request afterwards must ask the client for a new one.
	Verify(token string) error
}

// requireCaptcha enforces the challenge for one entry point. protect reports
// whether the current policy covers that point; a missing guard or a disabled
// module makes this a no-op.
func (s *Server) requireCaptcha(token string, protect func(setting.Captcha) bool) error {
	if s.captcha == nil {
		return nil
	}
	cfg := s.captcha.Config()
	if !cfg.Enabled || !protect(cfg) {
		return nil
	}
	return s.captcha.Verify(token)
}
