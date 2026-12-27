// SPDX-License-Identifier: AGPL-3.0-or-later
// Copyright (C) 2025-2026 lin-snow

package service

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"strings"
	"testing"
	"time"
	"unicode/utf8"

	"github.com/lin-snow/ech0/internal/kvstore"
	commonModel "github.com/lin-snow/ech0/internal/model/common"
	model "github.com/lin-snow/ech0/internal/model/connect"
	echoModel "github.com/lin-snow/ech0/internal/model/echo"
	fileModel "github.com/lin-snow/ech0/internal/model/file"
	userModel "github.com/lin-snow/ech0/internal/model/user"
	"github.com/lin-snow/ech0/internal/test/helpers"
	"github.com/lin-snow/ech0/internal/test/mocks/commonmock"
	"github.com/lin-snow/ech0/internal/test/mocks/connectmock"
	"github.com/lin-snow/ech0/internal/test/mocks/kvmock"
	"github.com/lin-snow/ech0/internal/test/mocks/txmock"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"
	"gorm.io/gorm"
)

func TestGetConnectProfile_Success(t *testing.T) {
	kv := kvmock.NewMockStore(t)
	kv.EXPECT().Get(mock.Anything, commonModel.InstanceEndpointIDKey).Return("ep_01900000-0000-7000-8000-000000000001", nil).Once()
	kv.EXPECT().Get(mock.Anything, commonModel.SystemSettingsKey).Return(`{"server_name":"OSS","site_title":"OSS Blog","server_url":"https://oss.example/","server_logo":"/logo.png","default_locale":"zh-CN"}`, nil).Once()

	svc := NewConnectService(nil, nil, nil, nil, kv)
	profile, err := svc.GetConnectProfile(context.Background())

	require.NoError(t, err)
	assert.Equal(t, model.ProtocolV1, profile.Protocol)
	assert.Equal(t, "ep_01900000-0000-7000-8000-000000000001", profile.EndpointID)
	assert.Equal(t, "https://oss.example", profile.URL)
	assert.Equal(t, "OSS", profile.Name)
	assert.Equal(t, "OSS Blog", profile.Title)
	assert.Equal(t, "https://oss.example/logo.png", profile.LogoURL)
	assert.Equal(t, "zh-CN", profile.Locale)
}

func TestGetConnectProfile_Errors(t *testing.T) {
	t.Run("missing endpoint id returns not ready", func(t *testing.T) {
		kv := kvmock.NewMockStore(t)
		kv.EXPECT().Get(mock.Anything, commonModel.InstanceEndpointIDKey).Return("", kvstore.ErrNotFound).Once()

		svc := NewConnectService(nil, nil, nil, nil, kv)
		_, err := svc.GetConnectProfile(context.Background())
		require.ErrorIs(t, err, ErrConnectProfileNotReady)
	})

	t.Run("empty server_url returns precondition error", func(t *testing.T) {
		kv := kvmock.NewMockStore(t)
		kv.EXPECT().Get(mock.Anything, commonModel.InstanceEndpointIDKey).Return("ep_123", nil).Once()
		kv.EXPECT().Get(mock.Anything, commonModel.SystemSettingsKey).Return(`{"server_name":"OSS","server_url":""}`, nil).Once()

		svc := NewConnectService(nil, nil, nil, nil, kv)
		_, err := svc.GetConnectProfile(context.Background())
		require.ErrorIs(t, err, ErrConnectServerURLMissing)
	})
}

func TestListPublicEchoesV1_FiltersAndPaginates(t *testing.T) {
	created := time.Date(2026, 12, 27, 10, 0, 0, 0, time.UTC).Unix()
	isPrivate := false
	emptyCursor := ""

	t.Run("emits nextPageToken only when more rows exist and maps TagRef.Label", func(t *testing.T) {
		echoRepo := connectmock.NewMockEchoRepository(t)
		echoRepo.EXPECT().
			QueryEchos(commonModel.EchoQueryDto{
				PageSize:  3, // pageSize + 1 lookahead
				SortBy:    "created_at",
				SortOrder: "desc",
				Private:   &isPrivate,
				Cursor:    &emptyCursor,
			}, echoModel.PrivateScope{}).
			Return([]echoModel.Echo{
				{ID: "01900000-0000-7000-8000-000000000003", Username: "alice", Content: "hi", Layout: "waterfall", CreatedAt: created, Tags: []echoModel.Tag{{ID: "t1", Name: "go"}}},
				{ID: "01900000-0000-7000-8000-000000000002", Username: "alice", Content: "secret", Private: true, CreatedAt: created - 10},
				{ID: "01900000-0000-7000-8000-000000000001", Username: "alice", Content: "older", CreatedAt: created - 20},
			}, int64(3), nil).
			Once()

		svc := NewConnectService(nil, nil, echoRepo, nil, nil)
		resp, err := svc.ListPublicEchoesV1(context.Background(), 2, "")

		require.NoError(t, err)
		require.Len(t, resp.Echoes, 1)
		assert.Equal(t, "public", resp.Echoes[0].Visibility)
		assert.Equal(t, "2026-12-27T10:00:00Z", resp.Echoes[0].CreateTime)
		require.Len(t, resp.Echoes[0].Tags, 1)
		assert.Equal(t, "t1", resp.Echoes[0].Tags[0].ID)
		assert.Equal(t, "go", resp.Echoes[0].Tags[0].Label)
		assert.NotEmpty(t, resp.NextPageToken)
	})

	t.Run("exact pageSize rows yields empty nextPageToken", func(t *testing.T) {
		echoRepo := connectmock.NewMockEchoRepository(t)
		echoRepo.EXPECT().
			QueryEchos(commonModel.EchoQueryDto{
				PageSize:  3, // pageSize + 1 lookahead
				SortBy:    "created_at",
				SortOrder: "desc",
				Private:   &isPrivate,
				Cursor:    &emptyCursor,
			}, echoModel.PrivateScope{}).
			Return([]echoModel.Echo{
				{ID: "01900000-0000-7000-8000-000000000002", Username: "alice", Content: "two", CreatedAt: created},
				{ID: "01900000-0000-7000-8000-000000000001", Username: "alice", Content: "one", CreatedAt: created - 10},
			}, int64(2), nil).
			Once()

		svc := NewConnectService(nil, nil, echoRepo, nil, nil)
		resp, err := svc.ListPublicEchoesV1(context.Background(), 2, "")

		require.NoError(t, err)
		require.Len(t, resp.Echoes, 2)
		assert.Empty(t, resp.NextPageToken)
	})
}

func TestListPublicEchoesV1_InvalidParams(t *testing.T) {
	svc := NewConnectService(nil, nil, nil, nil, nil)
	_, err := svc.ListPublicEchoesV1(context.Background(), -1, "")
	require.ErrorIs(t, err, ErrInvalidFeedParam)
}

func TestAddConnect_V1IdentityRules(t *testing.T) {
	adminCtx := helpers.CtxAsUser("u-admin")

	t.Run("same endpoint_id at new url moves existing peer", func(t *testing.T) {
		tx := txmock.NewMockTransactor(t)
		tx.EXPECT().Run(mock.Anything, mock.Anything).RunAndReturn(func(ctx context.Context, fn func(context.Context) error) error {
			return fn(ctx)
		}).Once()

		cs := commonmock.NewMockService(t)
		cs.EXPECT().CommonGetUserByUserId(mock.Anything, "u-admin").Return(userModel.User{ID: "u-admin", IsAdmin: true}, nil).Once()

		repo := connectmock.NewMockRepository(t)
		repo.EXPECT().GetConnectByEndpointID(mock.Anything, "ep_1").Return(&model.Connected{
			ID:         "c1",
			ConnectURL: "https://old.example",
			EndpointID: "ep_1",
			Protocol:   model.ProtocolV1,
		}, nil).Once()
		repo.EXPECT().GetConnectByURL(mock.Anything, "https://new.example").Return(nil, gorm.ErrRecordNotFound).Once()
		repo.EXPECT().UpdateConnect(mock.Anything, mock.MatchedBy(func(c *model.Connected) bool {
			return c.ID == "c1" && c.ConnectURL == "https://new.example" && c.EndpointID == "ep_1" && c.Status == model.StatusOK
		})).Return(nil).Once()

		svc := NewConnectService(tx, repo, nil, cs, nil).WithPeerFetcher(func(url string, _ time.Duration) (model.Connect, error) {
			return model.Connect{ServerURL: url, Protocol: model.ProtocolV1, EndpointID: "ep_1"}, nil
		})
		require.NoError(t, svc.AddConnect(adminCtx, model.Connected{ConnectURL: "https://new.example"}))
	})

	t.Run("moving endpoint_id onto url owned by another peer fails", func(t *testing.T) {
		tx := txmock.NewMockTransactor(t)
		tx.EXPECT().Run(mock.Anything, mock.Anything).RunAndReturn(func(ctx context.Context, fn func(context.Context) error) error {
			return fn(ctx)
		}).Once()

		cs := commonmock.NewMockService(t)
		cs.EXPECT().CommonGetUserByUserId(mock.Anything, "u-admin").Return(userModel.User{ID: "u-admin", IsAdmin: true}, nil).Once()

		repo := connectmock.NewMockRepository(t)
		repo.EXPECT().GetConnectByEndpointID(mock.Anything, "ep_1").Return(&model.Connected{
			ID:         "c1",
			ConnectURL: "https://old.example",
			EndpointID: "ep_1",
		}, nil).Once()
		repo.EXPECT().GetConnectByURL(mock.Anything, "https://taken.example").Return(&model.Connected{
			ID:         "c2",
			ConnectURL: "https://taken.example",
			EndpointID: "ep_2",
		}, nil).Once()

		svc := NewConnectService(tx, repo, nil, cs, nil).WithPeerFetcher(func(url string, _ time.Duration) (model.Connect, error) {
			return model.Connect{ServerURL: url, Protocol: model.ProtocolV1, EndpointID: "ep_1"}, nil
		})
		err := svc.AddConnect(adminCtx, model.Connected{ConnectURL: "https://taken.example"})
		require.EqualError(t, err, commonModel.CONNECT_HAS_EXISTS)
	})

	t.Run("different endpoint_id at same url returns ErrIdentityChanged", func(t *testing.T) {
		tx := txmock.NewMockTransactor(t)
		tx.EXPECT().Run(mock.Anything, mock.Anything).RunAndReturn(func(ctx context.Context, fn func(context.Context) error) error {
			return fn(ctx)
		}).Once()

		cs := commonmock.NewMockService(t)
		cs.EXPECT().CommonGetUserByUserId(mock.Anything, "u-admin").Return(userModel.User{ID: "u-admin", IsAdmin: true}, nil).Once()

		repo := connectmock.NewMockRepository(t)
		repo.EXPECT().GetConnectByEndpointID(mock.Anything, "ep_new").Return(nil, gorm.ErrRecordNotFound).Once()
		repo.EXPECT().GetConnectByURL(mock.Anything, "https://peer.example").Return(&model.Connected{
			ID:         "c1",
			ConnectURL: "https://peer.example",
			EndpointID: "ep_old",
		}, nil).Once()
		repo.EXPECT().UpdateConnect(mock.Anything, mock.MatchedBy(func(c *model.Connected) bool {
			return c.ID == "c1" && c.Status == model.StatusIdentityChanged
		})).Return(nil).Once()

		svc := NewConnectService(tx, repo, nil, cs, nil).WithPeerFetcher(func(url string, _ time.Duration) (model.Connect, error) {
			return model.Connect{ServerURL: url, Protocol: model.ProtocolV1, EndpointID: "ep_new"}, nil
		})
		err := svc.AddConnect(adminCtx, model.Connected{ConnectURL: "https://peer.example"})
		require.ErrorIs(t, err, ErrIdentityChanged)
	})
}

type roundTripFunc func(*http.Request) (*http.Response, error)

func (f roundTripFunc) RoundTrip(r *http.Request) (*http.Response, error) {
	return f(r)
}

func httpResponse(status int, contentType, body string) *http.Response {
	hdr := make(http.Header)
	if contentType != "" {
		hdr.Set("Content-Type", contentType)
	}
	return &http.Response{
		StatusCode: status,
		Header:     hdr,
		Body:       io.NopCloser(strings.NewReader(body)),
	}
}

func TestFetchPeerConnectInfoWithClient_Negotiation(t *testing.T) {
	const base = "https://peer.example"

	t.Run("v1 profile succeeds without legacy fallback", func(t *testing.T) {
		payload, err := json.Marshal(model.PeerProfileV1{
			Protocol:   model.ProtocolV1,
			EndpointID: "ep_abc",
			URL:        base,
			Name:       "Commercial",
			LogoURL:    "/logo.svg",
			Version:    "v2.0.0",
		})
		require.NoError(t, err)

		client := &http.Client{Transport: roundTripFunc(func(r *http.Request) (*http.Response, error) {
			assert.Equal(t, connectProfileV1Path, r.URL.Path)
			return httpResponse(http.StatusOK, "application/json", string(payload)), nil
		})}

		legacyCalled := false
		got, err := fetchPeerConnectInfoWithClient(client, base, 2*time.Second, func(string, time.Duration) (model.Connect, error) {
			legacyCalled = true
			return model.Connect{}, nil
		})
		require.NoError(t, err)
		assert.False(t, legacyCalled)
		assert.Equal(t, model.ProtocolV1, got.Protocol)
		assert.Equal(t, "ep_abc", got.EndpointID)
		assert.Equal(t, "Commercial", got.ServerName)
		assert.Equal(t, base+"/logo.svg", got.Logo)
	})

	t.Run("404 on v1 falls back to legacy", func(t *testing.T) {
		client := &http.Client{Transport: roundTripFunc(func(*http.Request) (*http.Response, error) {
			return httpResponse(http.StatusNotFound, "application/json", "{}"), nil
		})}

		got, err := fetchPeerConnectInfoWithClient(client, base, 2*time.Second, func(b string, _ time.Duration) (model.Connect, error) {
			return model.Connect{ServerURL: b, ServerName: "Legacy", Protocol: model.ProtocolLegacy}, nil
		})
		require.NoError(t, err)
		assert.Equal(t, model.ProtocolLegacy, got.Protocol)
		assert.Equal(t, "Legacy", got.ServerName)
	})

	t.Run("SPA HTML 200 on v1 falls back to legacy", func(t *testing.T) {
		client := &http.Client{Transport: roundTripFunc(func(*http.Request) (*http.Response, error) {
			return httpResponse(http.StatusOK, "text/html", "<!doctype html><html></html>"), nil
		})}

		got, err := fetchPeerConnectInfoWithClient(client, base, 2*time.Second, func(b string, _ time.Duration) (model.Connect, error) {
			return model.Connect{ServerURL: b, ServerName: "LegacyOSS", Protocol: model.ProtocolLegacy}, nil
		})
		require.NoError(t, err)
		assert.Equal(t, model.ProtocolLegacy, got.Protocol)
	})

	t.Run("mismatched url in v1 profile MUST NOT fall back to legacy", func(t *testing.T) {
		payload, err := json.Marshal(model.PeerProfileV1{
			Protocol:   model.ProtocolV1,
			EndpointID: "ep_evil",
			URL:        "https://other.example",
			Name:       "Spoofed",
		})
		require.NoError(t, err)

		client := &http.Client{Transport: roundTripFunc(func(*http.Request) (*http.Response, error) {
			return httpResponse(http.StatusOK, "application/json", string(payload)), nil
		})}

		legacyCalled := false
		_, err = fetchPeerConnectInfoWithClient(client, base, 2*time.Second, func(string, time.Duration) (model.Connect, error) {
			legacyCalled = true
			return model.Connect{}, nil
		})
		require.Error(t, err)
		assert.Contains(t, err.Error(), "does not match peer base")
		assert.False(t, legacyCalled, "security failure on v1 profile must never downgrade to legacy")
	})

	t.Run("empty endpointId in v1 profile MUST NOT fall back to legacy", func(t *testing.T) {
		payload, err := json.Marshal(model.PeerProfileV1{
			Protocol: model.ProtocolV1,
			URL:      base,
		})
		require.NoError(t, err)

		client := &http.Client{Transport: roundTripFunc(func(*http.Request) (*http.Response, error) {
			return httpResponse(http.StatusOK, "application/json", string(payload)), nil
		})}

		legacyCalled := false
		_, err = fetchPeerConnectInfoWithClient(client, base, 2*time.Second, func(string, time.Duration) (model.Connect, error) {
			legacyCalled = true
			return model.Connect{}, nil
		})
		require.Error(t, err)
		assert.Contains(t, err.Error(), "endpointId")
		assert.False(t, legacyCalled)
	})

	t.Run("ssrf loopback blocked by default guarded fetcher", func(t *testing.T) {
		_, err := fetchPeerConnectInfo("http://127.0.0.1:12345", 2*time.Second)
		require.Error(t, err)
	})
}

func TestShortConnectError_UTF8Safe(t *testing.T) {
	msg := strings.Repeat("错", 250)
	got := shortConnectError(msg)
	assert.True(t, utf8.ValidString(got))
	assert.Equal(t, 200, utf8.RuneCountInString(got))
}

func TestSanitizeLogoURL(t *testing.T) {
	assert.Equal(t, "https://peer.example/logo.png", sanitizeLogoURL("/logo.png", "https://peer.example"))
	assert.Equal(t, "https://cdn.example/a.svg", sanitizeLogoURL("https://cdn.example/a.svg", "https://peer.example"))
	assert.Equal(t, "", sanitizeLogoURL("javascript:alert(1)", "https://peer.example"))
	assert.Equal(t, "", sanitizeLogoURL("https://user:pass@evil.example/a.png", "https://peer.example"))
	assert.Equal(t, "", sanitizeLogoURL("//evil.example/a.png", "https://peer.example"))
	assert.Equal(t, "", sanitizeLogoURL("/bad\\path.png", "https://peer.example"))
}

func TestResolvePublicFileRedirectURL(t *testing.T) {
	t.Run("redirects public managed file to local path", func(t *testing.T) {
		repo := connectmock.NewMockRepository(t)
		repo.EXPECT().GetPublicEchoFileByID(mock.Anything, "f-1").Return(&fileModel.File{
			ID:  "f-1",
			URL: "/api/files/images/a.png",
		}, nil).Once()

		svc := NewConnectService(nil, repo, nil, nil, nil)
		target, err := svc.ResolvePublicFileRedirectURL(context.Background(), "f-1")
		require.NoError(t, err)
		assert.Equal(t, "/api/files/images/a.png", target)
	})

	t.Run("rejects unsafe redirect targets", func(t *testing.T) {
		for _, bad := range []string{
			"//evil.example/x.png",
			"/api/auth/logout",
			"/api/files/../../etc/passwd",
			"/api/files/a.png\r\nSet-Cookie: x=1",
			"http://127.0.0.1:6277/secret",
			"http://169.254.169.254/latest/meta-data",
			"https://user:pass@cdn.example/a.png",
			"javascript:alert(1)",
		} {
			assert.Empty(t, validatePublicFileRedirectTarget(bad), "target should be rejected: %q", bad)
		}
		assert.Equal(t, "/api/files/images/a.png", validatePublicFileRedirectTarget("/api/files/images/a.png"))
		assert.Equal(t, "https://cdn.example/images/a.png", validatePublicFileRedirectTarget("https://cdn.example/images/a.png"))
	})

	t.Run("rejects external storage type and invalid file IDs without DB query", func(t *testing.T) {
		repo := connectmock.NewMockRepository(t)
		repo.EXPECT().GetPublicEchoFileByID(mock.Anything, "f-ext").Return(&fileModel.File{
			ID:          "f-ext",
			StorageType: "external",
			URL:         "https://cdn.example/x.png",
		}, nil).Once()

		svc := NewConnectService(nil, repo, nil, nil, nil)
		_, err := svc.ResolvePublicFileRedirectURL(context.Background(), "f-ext")
		require.ErrorIs(t, err, ErrPublicFileNotFound)

		// Invalid IDs fail fast before hitting the repository.
		_, err = svc.ResolvePublicFileRedirectURL(context.Background(), "../bad")
		require.ErrorIs(t, err, ErrPublicFileNotFound)
		_, err = svc.ResolvePublicFileRedirectURL(context.Background(), strings.Repeat("a", 65))
		require.ErrorIs(t, err, ErrPublicFileNotFound)
	})

	t.Run("missing or private file returns ErrPublicFileNotFound", func(t *testing.T) {
		repo := connectmock.NewMockRepository(t)
		repo.EXPECT().GetPublicEchoFileByID(mock.Anything, "f-priv").Return(nil, gorm.ErrRecordNotFound).Once()

		svc := NewConnectService(nil, repo, nil, nil, nil)
		_, err := svc.ResolvePublicFileRedirectURL(context.Background(), "f-priv")
		require.ErrorIs(t, err, ErrPublicFileNotFound)
	})
}

func TestMapEchoFilesToV1Attachments(t *testing.T) {
	atts := mapEchoFilesToV1Attachments([]fileModel.EchoFile{
		{
			SortOrder: 0,
			File: fileModel.File{
				ID:          "f-local",
				StorageType: "local",
				URL:         "/api/files/images/a.png",
				Name:        "a.png",
				ContentType: "image/png",
				Size:        2048,
				Width:       800,
				Height:      600,
				Category:    "image",
				CreatedAt:   1735300000,
			},
		},
		{
			SortOrder: 1,
			File: fileModel.File{
				ID:          "f-ext",
				StorageType: "external",
				URL:         "https://cdn.example/b.mp4",
				Name:        "b.mp4",
				ContentType: "video/mp4",
				Category:    "video",
			},
		},
	})
	require.Len(t, atts, 2)
	assert.Empty(t, atts[0].File.ExternalURL)
	assert.Equal(t, "2048", atts[0].File.SizeBytes)
	require.NotNil(t, atts[0].File.Meta.Image)
	assert.Equal(t, 800, atts[0].File.Meta.Image.Width)
	assert.Equal(t, "https://cdn.example/b.mp4", atts[1].File.ExternalURL)
	require.NotNil(t, atts[1].File.Meta.Video)
}
