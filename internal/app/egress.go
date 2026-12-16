package app

import (
	"context"
	"fmt"
	"strings"

	"github.com/lin-snow/ech0/internal/config"
	"github.com/lin-snow/ech0/internal/egress"
	"github.com/lin-snow/ech0/internal/features/settings"
	"github.com/lin-snow/ech0/internal/setting"
)

// buildEgress resolves the bootstrap policy. A persisted setting.egress row
// always wins; otherwise ECH0_EGRESS_PROXY is used, and when that is unset the
// standard HTTP(S)_PROXY environment is inherited.
func buildEgress(cfg *config.Config, settingSvc *settings.SettingService) (*egress.Manager, error) {
	proxyConfig, err := bootstrapEgressConfig(cfg, settingSvc)
	if err != nil {
		return nil, err
	}
	manager, err := egress.NewManager(proxyConfig, egress.Options{
		AllowPrivate: cfg.Egress.AllowPrivate,
	})
	if err != nil {
		return nil, fmt.Errorf("egress: %w", err)
	}
	return manager, nil
}

func bootstrapEgressConfig(cfg *config.Config, settingSvc *settings.SettingService) (egress.ProxyConfig, error) {
	if entry, ok := settingSvc.Snapshot().Get(setting.KeyEgress); ok && entry.Revision > 0 {
		value, ok := entry.Value.(setting.Egress)
		if !ok {
			return egress.ProxyConfig{}, fmt.Errorf("egress: unexpected setting type %T", entry.Value)
		}
		return egressConfigFromSetting(value)
	}
	raw := strings.TrimSpace(cfg.Egress.Proxy)
	switch {
	case raw == "":
		return egress.InheritedProxyConfig(cfg.Egress.NoProxy), nil
	case strings.EqualFold(raw, "off"):
		return egress.DirectProxyConfig(), nil
	default:
		return egress.BuildProxyConfig(raw, "", "", cfg.Egress.NoProxy, true)
	}
}

func egressConfigFromSetting(value setting.Egress) (egress.ProxyConfig, error) {
	switch value.Mode {
	case "direct":
		return egress.DirectProxyConfig(), nil
	case "inherit":
		return egress.InheritedProxyConfig(value.NoProxy), nil
	case "proxy":
		return egress.BuildProxyConfig(value.URL, value.Username, value.Password, value.NoProxy, value.BypassPrivate)
	default:
		return egress.ProxyConfig{}, fmt.Errorf("egress: unknown mode %q", value.Mode)
	}
}

// registerEgressApplier rebuilds the whole transport generation and swaps it
// atomically. A validation error reaches the setting's apply_error instead of
// replacing the active stack.
func registerEgressApplier(svc *settings.SettingService, manager *egress.Manager) {
	svc.SetApplier(setting.KeyEgress, func(_ context.Context, value any) error {
		cfg, ok := value.(setting.Egress)
		if !ok {
			return fmt.Errorf("egress: unexpected setting type %T", value)
		}
		proxyConfig, err := egressConfigFromSetting(cfg)
		if err != nil {
			return err
		}
		return manager.Replace(proxyConfig)
	})
}
