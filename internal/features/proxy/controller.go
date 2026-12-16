// SPDX-License-Identifier: AGPL-3.0-or-later
// Copyright (C) 2025-2026 lin-snow

package proxy

import (
	"context"

	"github.com/lin-snow/ech0/internal/auth/authz"
	"github.com/lin-snow/ech0/internal/setting"
	apipb "github.com/lin-snow/ech0/proto/gen/ech0/api/v1"
)

// Handler adapts ProxyService.
type Handler struct {
	apipb.UnimplementedProxyServiceServer
	svc *Service
}

func NewHandler(svc *Service) *Handler {
	return &Handler{svc: svc}
}

func (h *Handler) GetProxyPolicy(ctx context.Context, _ *apipb.GetProxyPolicyRequest) (*apipb.ProxyPolicy, error) {
	if _, err := authz.Require(ctx, authz.SettingRead(setting.KeyEgress)); err != nil {
		return nil, err
	}
	policy := h.svc.Policy()
	return &apipb.ProxyPolicy{
		Source:        policy.Source,
		Mode:          policy.Mode,
		Proxy:         policy.Proxy,
		NoProxy:       policy.NoProxy,
		BypassPrivate: policy.BypassPrivate,
	}, nil
}
