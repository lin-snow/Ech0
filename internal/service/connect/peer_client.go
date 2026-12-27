// SPDX-License-Identifier: AGPL-3.0-or-later
// Copyright (C) 2025-2026 lin-snow

package service

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"

	commonModel "github.com/lin-snow/ech0/internal/model/common"
	model "github.com/lin-snow/ech0/internal/model/connect"
	urlUtil "github.com/lin-snow/ech0/internal/util/url"
	"github.com/lin-snow/ech0/pkg/egress"
)

const (
	connectProfileV1Path = "/api/v1/connect/profile"
	connectLegacyPath    = "/api/connect"
	maxProfileBodyBytes  = 1 << 20
	maxLogoURLLen        = 2048
	maxEndpointIDLen     = 128
)

// fetchPeerConnectInfo is the default protocol-negotiating peer fetcher:
// it tries ech0-connect/1 first and falls back to the legacy /api/connect
// envelope only when the peer does not expose a v1 profile.
func fetchPeerConnectInfo(peerConnectURL string, requestTimeout time.Duration) (model.Connect, error) {
	base := urlUtil.TrimURL(peerConnectURL)
	if err := egress.Validate(base + connectProfileV1Path); err != nil {
		return model.Connect{}, err
	}
	client := egress.NewClient(egress.Guard(), egress.Timeout(requestTimeout))
	return fetchPeerConnectInfoWithClient(client, base, requestTimeout, func(baseURL string, timeout time.Duration) (model.Connect, error) {
		return fetchPeerConnectLegacy(baseURL, timeout)
	})
}

func fetchPeerConnectInfoWithClient(
	client *http.Client,
	baseURL string,
	requestTimeout time.Duration,
	legacyFetcher func(baseURL string, timeout time.Duration) (model.Connect, error),
) (model.Connect, error) {
	base := urlUtil.TrimURL(baseURL)
	profile, canFallback, err := fetchPeerProfileV1WithClient(client, base, requestTimeout)
	if err == nil {
		return profileV1ToConnect(profile, base), nil
	}
	if canFallback && legacyFetcher != nil {
		return legacyFetcher(base, requestTimeout)
	}
	return model.Connect{}, err
}

func fetchPeerByProtocol(protocol, peerConnectURL string, requestTimeout time.Duration) (model.Connect, error) {
	base := urlUtil.TrimURL(peerConnectURL)
	switch protocol {
	case model.ProtocolV1:
		if err := egress.Validate(base + connectProfileV1Path); err != nil {
			return model.Connect{}, err
		}
		client := egress.NewClient(egress.Guard(), egress.Timeout(requestTimeout))
		profile, _, err := fetchPeerProfileV1WithClient(client, base, requestTimeout)
		if err != nil {
			return model.Connect{}, err
		}
		return profileV1ToConnect(profile, base), nil
	case model.ProtocolLegacy:
		return fetchPeerConnectLegacy(base, requestTimeout)
	default:
		return fetchPeerConnectInfo(base, requestTimeout)
	}
}

// fetchPeerProfileV1WithClient returns (profile, canFallbackToLegacy, err).
// canFallbackToLegacy is false when a peer explicitly declares protocol
// "ech0-connect/1" but fails identity or URL verification, so security errors
// are never downgraded silently to legacy.
func fetchPeerProfileV1WithClient(
	client *http.Client,
	baseURL string,
	requestTimeout time.Duration,
) (model.PeerProfileV1, bool, error) {
	endpoint := baseURL + connectProfileV1Path
	ctx, cancel := context.WithTimeout(context.Background(), requestTimeout)
	defer cancel()

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, endpoint, nil)
	if err != nil {
		return model.PeerProfileV1{}, false, err
	}
	req.Header.Set("Accept", "application/json")

	resp, err := client.Do(req)
	if err != nil {
		return model.PeerProfileV1{}, false, err
	}
	defer func() { _ = resp.Body.Close() }()

	if resp.StatusCode == http.StatusNotFound || resp.StatusCode == http.StatusMethodNotAllowed {
		return model.PeerProfileV1{}, true, fmt.Errorf("v1 profile returned HTTP %d", resp.StatusCode)
	}
	if resp.StatusCode != http.StatusOK {
		return model.PeerProfileV1{}, false, fmt.Errorf("v1 profile returned HTTP %d", resp.StatusCode)
	}

	body, err := io.ReadAll(io.LimitReader(resp.Body, maxProfileBodyBytes+1))
	if err != nil {
		return model.PeerProfileV1{}, false, err
	}
	if int64(len(body)) > maxProfileBodyBytes {
		return model.PeerProfileV1{}, false, fmt.Errorf("v1 profile exceeds %d bytes", maxProfileBodyBytes)
	}

	var profile model.PeerProfileV1
	if err := json.Unmarshal(body, &profile); err != nil {
		// Older OSS instances serve SPA HTML (HTTP 200) for unknown /api/v1/* paths.
		return model.PeerProfileV1{}, true, fmt.Errorf("v1 profile JSON parse failed: %w", err)
	}
	if profile.Protocol == "" {
		return model.PeerProfileV1{}, true, errors.New("missing connect protocol in v1 profile")
	}
	if profile.Protocol != model.ProtocolV1 {
		return model.PeerProfileV1{}, false, fmt.Errorf("unsupported connect protocol: %q", profile.Protocol)
	}
	profile.EndpointID = strings.TrimSpace(profile.EndpointID)
	if profile.EndpointID == "" || len(profile.EndpointID) > maxEndpointIDLen {
		return model.PeerProfileV1{}, false, errors.New("invalid endpointId in v1 profile")
	}
	profileURL := urlUtil.TrimURL(profile.URL)
	if profileURL == "" || profileURL != baseURL {
		return model.PeerProfileV1{}, false, fmt.Errorf("v1 profile url %q does not match peer base %q", profile.URL, baseURL)
	}
	profile.URL = profileURL
	profile.LogoURL = sanitizeLogoURL(profile.LogoURL, baseURL)
	return profile, false, nil
}

func fetchPeerConnectLegacy(baseURL string, requestTimeout time.Duration) (model.Connect, error) {
	endpoint := baseURL + connectLegacyPath
	resp, err := egress.Fetch(endpoint, "GET", egress.Header{
		Header:  "Ech0_URL",
		Content: baseURL,
	}, requestTimeout)
	if err != nil {
		return model.Connect{}, err
	}

	var connectInfo commonModel.Result[model.Connect]
	if err := json.Unmarshal(resp, &connectInfo); err != nil {
		return model.Connect{}, fmt.Errorf("JSON解析失败: %w", err)
	}
	if connectInfo.Code != 1 {
		return model.Connect{}, fmt.Errorf("响应码无效: %d, 消息: %s", connectInfo.Code, connectInfo.Message)
	}
	if connectInfo.Data.ServerURL == "" {
		return model.Connect{}, fmt.Errorf("服务器URL为空")
	}
	connectInfo.Data.ServerURL = urlUtil.TrimURL(connectInfo.Data.ServerURL)
	connectInfo.Data.Logo = sanitizeLogoURL(connectInfo.Data.Logo, baseURL)
	if connectInfo.Data.Protocol == "" {
		connectInfo.Data.Protocol = model.ProtocolLegacy
	}
	return connectInfo.Data, nil
}

func profileV1ToConnect(p model.PeerProfileV1, baseURL string) model.Connect {
	name := strings.TrimSpace(p.Name)
	if name == "" {
		name = strings.TrimSpace(p.Title)
	}
	return model.Connect{
		ServerName:  name,
		ServerURL:   baseURL,
		Logo:        sanitizeLogoURL(p.LogoURL, baseURL),
		Version:     p.Version,
		Protocol:    model.ProtocolV1,
		EndpointID:  p.EndpointID,
		Description: p.Description,
		Locale:      p.Locale,
	}
}

// sanitizeLogoURL keeps only safe http(s) URLs without userinfo. Root-relative
// peer paths are resolved against base (rejecting backslashes and protocol-
// relative prefixes) so they never point at the local origin.
func sanitizeLogoURL(raw, base string) string {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" || len(trimmed) > maxLogoURLLen || strings.Contains(trimmed, "\\") {
		return ""
	}
	if strings.HasPrefix(trimmed, "/") && !strings.HasPrefix(trimmed, "//") {
		if base == "" {
			return trimmed
		}
		baseURL, err := url.Parse(base)
		if err != nil || baseURL.Host == "" || (baseURL.Scheme != "https" && baseURL.Scheme != "http") {
			return ""
		}
		resolved := baseURL.ResolveReference(&url.URL{Path: trimmed})
		if resolved.User != nil || len(resolved.String()) > maxLogoURLLen {
			return ""
		}
		return resolved.String()
	}
	u, err := url.Parse(trimmed)
	if err != nil || u.Host == "" || u.User != nil {
		return ""
	}
	if u.Scheme != "https" && u.Scheme != "http" {
		return ""
	}
	return u.String()
}
