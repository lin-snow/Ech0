// SPDX-License-Identifier: AGPL-3.0-or-later
// Copyright (C) 2025-2026 lin-snow

package handler_test

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/gin-gonic/gin"
	connectHandler "github.com/lin-snow/ech0/internal/handler/connect"
	connectModel "github.com/lin-snow/ech0/internal/model/connect"
	connectService "github.com/lin-snow/ech0/internal/service/connect"
	"github.com/lin-snow/ech0/internal/test/mocks/connectmock"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"
)

func setupV1ConnectRouter(h *connectHandler.ConnectHandler) *gin.Engine {
	gin.SetMode(gin.TestMode)
	r := gin.New()
	v1 := r.Group("/api/v1")
	v1.GET("/connect/profile", h.GetConnectProfileV1)
	v1.GET("/echoes", h.ListPublicEchoesV1)
	r.GET("/files/:id/content", h.RedirectPublicFileContent)
	return r
}

func TestGetConnectProfileV1_BareJSONAndStatusCodes(t *testing.T) {
	t.Run("200 returns bare camelCase profile with cache header", func(t *testing.T) {
		svc := connectmock.NewMockService(t)
		svc.EXPECT().GetConnectProfile(mock.Anything).Return(connectModel.PeerProfileV1{
			Protocol:   connectModel.ProtocolV1,
			EndpointID: "ep_123",
			URL:        "https://oss.example",
			Name:       "OSS",
			Title:      "OSS Site",
			LogoURL:    "https://oss.example/Ech0.svg",
			Version:    "v1.5.0",
			Locale:     "zh-CN",
		}, nil).Once()

		r := setupV1ConnectRouter(connectHandler.NewConnectHandler(svc))
		w := httptest.NewRecorder()
		req := httptest.NewRequest(http.MethodGet, "/api/v1/connect/profile", nil)
		r.ServeHTTP(w, req)

		require.Equal(t, http.StatusOK, w.Code)
		assert.Equal(t, "public, max-age=300", w.Header().Get("Cache-Control"))

		var raw map[string]any
		require.NoError(t, json.Unmarshal(w.Body.Bytes(), &raw))
		assert.Equal(t, "ech0-connect/1", raw["protocol"])
		assert.Equal(t, "ep_123", raw["endpointId"])
		assert.Equal(t, "https://oss.example/Ech0.svg", raw["logoUrl"])
		assert.NotContains(t, raw, "code", "must not be wrapped in Result[T] envelope")
	})

	t.Run("404 when not ready", func(t *testing.T) {
		svc := connectmock.NewMockService(t)
		svc.EXPECT().GetConnectProfile(mock.Anything).Return(connectModel.PeerProfileV1{}, connectService.ErrConnectProfileNotReady).Once()

		r := setupV1ConnectRouter(connectHandler.NewConnectHandler(svc))
		w := httptest.NewRecorder()
		r.ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/api/v1/connect/profile", nil))
		assert.Equal(t, http.StatusNotFound, w.Code)
	})

	t.Run("412 when server_url missing", func(t *testing.T) {
		svc := connectmock.NewMockService(t)
		svc.EXPECT().GetConnectProfile(mock.Anything).Return(connectModel.PeerProfileV1{}, connectService.ErrConnectServerURLMissing).Once()

		r := setupV1ConnectRouter(connectHandler.NewConnectHandler(svc))
		w := httptest.NewRecorder()
		r.ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/api/v1/connect/profile", nil))
		assert.Equal(t, http.StatusPreconditionFailed, w.Code)
	})
}

func TestListPublicEchoesV1_BareJSONAndValidation(t *testing.T) {
	t.Run("200 returns bare protojson-compatible payload", func(t *testing.T) {
		svc := connectmock.NewMockService(t)
		svc.EXPECT().ListPublicEchoesV1(mock.Anything, 10, "tok").Return(connectModel.V1ListEchoesResponse{
			Echoes: []connectModel.V1Echo{{
				ID:             "01900000-0000-7000-8000-000000000001",
				AuthorUsername: "alice",
				Content:        "hello",
				Visibility:     "public",
				Tags:           []connectModel.V1TagRef{{ID: "t1", Label: "go"}},
				CreateTime:     "2026-12-27T10:00:00Z",
				UpdateTime:     "2026-12-27T10:00:00Z",
			}},
			NextPageToken: "next",
		}, nil).Once()

		r := setupV1ConnectRouter(connectHandler.NewConnectHandler(svc))
		w := httptest.NewRecorder()
		r.ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/api/v1/echoes?visibility=public&page_size=10&page_token=tok", nil))

		require.Equal(t, http.StatusOK, w.Code)
		var raw map[string]any
		require.NoError(t, json.Unmarshal(w.Body.Bytes(), &raw))
		assert.Equal(t, "next", raw["nextPageToken"])
		assert.NotContains(t, raw, "code")
	})

	t.Run("400 rejects non-public visibility", func(t *testing.T) {
		svc := connectmock.NewMockService(t)
		r := setupV1ConnectRouter(connectHandler.NewConnectHandler(svc))
		w := httptest.NewRecorder()
		r.ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/api/v1/echoes?visibility=private", nil))
		assert.Equal(t, http.StatusBadRequest, w.Code)
	})

	t.Run("400 rejects negative or non-integer page_size", func(t *testing.T) {
		svc := connectmock.NewMockService(t)
		r := setupV1ConnectRouter(connectHandler.NewConnectHandler(svc))

		w1 := httptest.NewRecorder()
		r.ServeHTTP(w1, httptest.NewRequest(http.MethodGet, "/api/v1/echoes?page_size=-5", nil))
		assert.Equal(t, http.StatusBadRequest, w1.Code)

		w2 := httptest.NewRecorder()
		r.ServeHTTP(w2, httptest.NewRequest(http.MethodGet, "/api/v1/echoes?page_size=abc", nil))
		assert.Equal(t, http.StatusBadRequest, w2.Code)
	})

	t.Run("400 on invalid cursor from service", func(t *testing.T) {
		svc := connectmock.NewMockService(t)
		svc.EXPECT().ListPublicEchoesV1(mock.Anything, 0, "bad").Return(connectModel.V1ListEchoesResponse{}, connectService.ErrInvalidFeedParam).Once()

		r := setupV1ConnectRouter(connectHandler.NewConnectHandler(svc))
		w := httptest.NewRecorder()
		r.ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/api/v1/echoes?page_token=bad", nil))
		assert.Equal(t, http.StatusBadRequest, w.Code)
	})
}

func TestRedirectPublicFileContent(t *testing.T) {
	t.Run("302 redirects public file to resolved URL", func(t *testing.T) {
		svc := connectmock.NewMockService(t)
		svc.EXPECT().ResolvePublicFileRedirectURL(mock.Anything, "f-1").Return("/api/files/images/a.png", nil).Once()

		r := setupV1ConnectRouter(connectHandler.NewConnectHandler(svc))
		w := httptest.NewRecorder()
		r.ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/files/f-1/content", nil))

		assert.Equal(t, http.StatusFound, w.Code)
		assert.Equal(t, "/api/files/images/a.png", w.Header().Get("Location"))
		assert.Equal(t, "nosniff", w.Header().Get("X-Content-Type-Options"))
		assert.Equal(t, "private, max-age=60", w.Header().Get("Cache-Control"))
	})

	t.Run("404 when file is private or missing", func(t *testing.T) {
		svc := connectmock.NewMockService(t)
		svc.EXPECT().ResolvePublicFileRedirectURL(mock.Anything, "f-priv").Return("", connectService.ErrPublicFileNotFound).Once()

		r := setupV1ConnectRouter(connectHandler.NewConnectHandler(svc))
		w := httptest.NewRecorder()
		r.ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/files/f-priv/content", nil))

		assert.Equal(t, http.StatusNotFound, w.Code)
	})
}
