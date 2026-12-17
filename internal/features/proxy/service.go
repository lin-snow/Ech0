// SPDX-License-Identifier: AGPL-3.0-or-later
// Copyright (C) 2025-2026 lin-snow

// Package proxy reports the outbound proxy policy the process is currently
// using: the effective values after environment overrides, with credentials
// redacted. Apply status belongs to the setting resource, not here.
package proxy

import (
	"github.com/lin-snow/ech0/internal/config"
	"github.com/lin-snow/ech0/internal/egress"
	"github.com/lin-snow/ech0/internal/setting"
)

// Policy is the redacted runtime view of the outbound proxy policy.
type Policy struct {
	Source        string
	Mode          string
	Proxy         string
	NoProxy       string
	BypassPrivate bool
}

// Settings is the consumer-side read surface for this feature: the policy
// needs the committed snapshot to attribute its source.
type Settings interface {
	Snapshot() *setting.Snapshot
}

// Service joins the live proxy generation with the persisted setting's source
// attribution. It never returns credentials or revision bookkeeping.
type Service struct {
	manager  *egress.Manager
	settings Settings
	cfg      *config.Config
}

func NewService(manager *egress.Manager, settings Settings, cfg *config.Config) *Service {
	return &Service{manager: manager, settings: settings, cfg: cfg}
}

func (s *Service) Policy() Policy {
	proxy := s.manager.Config()
	mode := "direct"
	if proxy.Enabled() {
		mode = "proxy"
	}
	return Policy{
		Source:        s.source(),
		Mode:          mode,
		Proxy:         proxy.Summary(),
		NoProxy:       proxy.EffectiveNoProxy(),
		BypassPrivate: proxy.BypassPrivate,
	}
}

func (s *Service) source() string {
	if entry, ok := s.settings.Snapshot().Get(setting.KeyEgress); ok && entry.Revision > 0 {
		return "setting"
	}
	if s.cfg != nil && s.cfg.Egress.Proxy != "" {
		return "env"
	}
	return "system"
}
