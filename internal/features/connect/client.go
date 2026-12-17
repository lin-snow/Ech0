package connect

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
)

const (
	protocolV1        = "ech0-connect/1"
	profilePath       = "/api/v1/connect/profile"
	profileBodyLimit  = 1 << 20
	feedPath          = "/api/v1/echoes"
	feedBodyLimit     = 4 << 20
	peerRequestAccept = "application/json"
)

// PeerProfile is the peer's public identity as read over HTTP. It is the
// external contract, deliberately not a local wire type.
type PeerProfile struct {
	Protocol    string `json:"protocol"`
	InstanceID  string `json:"instanceId"`
	URL         string `json:"url"`
	Name        string `json:"name"`
	Title       string `json:"title"`
	Description string `json:"description"`
	LogoURL     string `json:"logoUrl"`
	Version     string `json:"version"`
	Locale      string `json:"locale"`
}

// profileClient fetches the peer contract with one guarded HTTP client.
type profileClient struct {
	client   *http.Client
	maxBytes int64
}

func NewProfileClient(client *http.Client) ProfileFetcher {
	if client == nil {
		panic("connect: nil profile client")
	}
	return &profileClient{client: client, maxBytes: profileBodyLimit}
}

func (c *profileClient) FetchProfile(ctx context.Context, baseURL string) (PeerProfile, error) {
	endpoint := strings.TrimRight(baseURL, "/") + profilePath
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, endpoint, nil)
	if err != nil {
		return PeerProfile{}, fmt.Errorf("connect: build profile request: %w", err)
	}
	req.Header.Set("Accept", peerRequestAccept)
	resp, err := c.client.Do(req)
	if err != nil {
		return PeerProfile{}, fmt.Errorf("connect: fetch profile: %w", err)
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode != http.StatusOK {
		return PeerProfile{}, fmt.Errorf("connect: profile returned HTTP %d", resp.StatusCode)
	}
	body, err := io.ReadAll(io.LimitReader(resp.Body, c.maxBytes+1))
	if err != nil {
		return PeerProfile{}, fmt.Errorf("connect: read profile: %w", err)
	}
	if int64(len(body)) > c.maxBytes {
		return PeerProfile{}, fmt.Errorf("connect: profile exceeds %d bytes", c.maxBytes)
	}
	var profile PeerProfile
	if err := json.Unmarshal(body, &profile); err != nil {
		return PeerProfile{}, fmt.Errorf("connect: decode profile: %w", err)
	}
	return profile, nil
}
