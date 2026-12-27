// SPDX-License-Identifier: AGPL-3.0-or-later
// Copyright (C) 2025-2026 lin-snow

package repository

import (
	"context"
	"testing"

	connectModel "github.com/lin-snow/ech0/internal/model/connect"
	echoModel "github.com/lin-snow/ech0/internal/model/echo"
	fileModel "github.com/lin-snow/ech0/internal/model/file"
	"github.com/lin-snow/ech0/internal/test/helpers"
	"github.com/lin-snow/ech0/internal/transaction"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"gorm.io/gorm"
)

func newConnectRepo(t *testing.T) (*ConnectRepository, *gorm.DB) {
	t.Helper()
	db := helpers.NewTestDB(t)
	return NewConnectRepository(func() *gorm.DB { return db }), db
}

func TestConnectRepository_GetAllConnects(t *testing.T) {
	t.Run("empty returns non-nil empty slice", func(t *testing.T) {
		repo, _ := newConnectRepo(t)

		got, err := repo.GetAllConnects(context.Background())
		require.NoError(t, err)
		require.NotNil(t, got)
		assert.Empty(t, got)
	})

	t.Run("returns all inserted rows", func(t *testing.T) {
		repo, db := newConnectRepo(t)

		seed := []connectModel.Connected{
			{ID: "c-1", ConnectURL: "https://a.example.com"},
			{ID: "c-2", ConnectURL: "https://b.example.com"},
			{ID: "c-3", ConnectURL: "https://c.example.com"},
		}
		require.NoError(t, db.Create(&seed).Error)

		got, err := repo.GetAllConnects(context.Background())
		require.NoError(t, err)
		require.Len(t, got, 3)

		urls := make(map[string]string, len(got))
		for _, c := range got {
			urls[c.ID] = c.ConnectURL
		}
		assert.Equal(t, "https://a.example.com", urls["c-1"])
		assert.Equal(t, "https://b.example.com", urls["c-2"])
		assert.Equal(t, "https://c.example.com", urls["c-3"])
	})
}

func TestConnectRepository_CreateConnect(t *testing.T) {
	t.Run("persists row and keeps provided id", func(t *testing.T) {
		repo, db := newConnectRepo(t)

		c := &connectModel.Connected{ID: "fixed-id", ConnectURL: "https://example.com"}
		require.NoError(t, repo.CreateConnect(context.Background(), c))

		var got connectModel.Connected
		require.NoError(t, db.First(&got, "id = ?", "fixed-id").Error)
		assert.Equal(t, "https://example.com", got.ConnectURL)
	})

	t.Run("BeforeCreate fills uuid when id empty", func(t *testing.T) {
		repo, db := newConnectRepo(t)

		c := &connectModel.Connected{ConnectURL: "https://generated.example.com"}
		require.NoError(t, repo.CreateConnect(context.Background(), c))
		require.NotEmpty(t, c.ID, "BeforeCreate should populate a uuid")

		var got connectModel.Connected
		require.NoError(t, db.First(&got, "id = ?", c.ID).Error)
		assert.Equal(t, "https://generated.example.com", got.ConnectURL)
	})
}

func TestConnectRepository_DeleteConnect(t *testing.T) {
	t.Run("removes existing row", func(t *testing.T) {
		repo, db := newConnectRepo(t)
		require.NoError(t, db.Create(&connectModel.Connected{ID: "del-1", ConnectURL: "https://x"}).Error)

		require.NoError(t, repo.DeleteConnect(context.Background(), "del-1"))

		var count int64
		require.NoError(t, db.Model(&connectModel.Connected{}).Where("id = ?", "del-1").Count(&count).Error)
		assert.Zero(t, count)
	})

	t.Run("deleting a missing id is a no-op without error", func(t *testing.T) {
		repo, db := newConnectRepo(t)
		require.NoError(t, db.Create(&connectModel.Connected{ID: "keep", ConnectURL: "https://k"}).Error)

		require.NoError(t, repo.DeleteConnect(context.Background(), "does-not-exist"))

		var count int64
		require.NoError(t, db.Model(&connectModel.Connected{}).Count(&count).Error)
		assert.Equal(t, int64(1), count, "unrelated rows must remain")
	})
}

func TestConnectRepository_GetDB_UsesContextTx(t *testing.T) {
	repo, db := newConnectRepo(t)

	tx := db.Begin()
	require.NoError(t, tx.Error)
	ctxTx := context.WithValue(context.Background(), transaction.TxKey, tx)

	require.NoError(t, repo.CreateConnect(ctxTx, &connectModel.Connected{ID: "tx-row", ConnectURL: "https://tx"}))
	require.NoError(t, tx.Rollback().Error)

	got, err := repo.GetAllConnects(context.Background())
	require.NoError(t, err)
	assert.Empty(t, got, "rolled-back tx write must not be visible on the base connection")
}

func TestConnectRepository_V1LookupsAndUpdate(t *testing.T) {
	repo, db := newConnectRepo(t)
	ctx := context.Background()

	now := int64(1735300000)
	c := &connectModel.Connected{
		ID:          "v1-1",
		ConnectURL:  "https://old.example",
		Protocol:    connectModel.ProtocolV1,
		EndpointID:  "ep_01900000-0000-7000-8000-000000000001",
		Status:      connectModel.StatusOK,
		LastError:   "stale",
		LastProbeAt: &now,
	}
	require.NoError(t, repo.CreateConnect(ctx, c))

	// Lookup by empty endpoint_id always returns ErrRecordNotFound.
	_, err := repo.GetConnectByEndpointID(ctx, "")
	require.ErrorIs(t, err, gorm.ErrRecordNotFound)

	byEP, err := repo.GetConnectByEndpointID(ctx, c.EndpointID)
	require.NoError(t, err)
	assert.Equal(t, "v1-1", byEP.ID)

	byURL, err := repo.GetConnectByURL(ctx, "https://old.example")
	require.NoError(t, err)
	assert.Equal(t, c.EndpointID, byURL.EndpointID)

	// Update clears LastError (zero value) and moves ConnectURL.
	byEP.ConnectURL = "https://new.example"
	byEP.LastError = ""
	require.NoError(t, repo.UpdateConnect(ctx, byEP))

	var reloaded connectModel.Connected
	require.NoError(t, db.First(&reloaded, "id = ?", "v1-1").Error)
	assert.Equal(t, "https://new.example", reloaded.ConnectURL)
	assert.Empty(t, reloaded.LastError)
	assert.Equal(t, c.EndpointID, reloaded.EndpointID)
}

func TestConnectRepository_GetPublicEchoFileByID(t *testing.T) {
	repo, db := newConnectRepo(t)
	ctx := context.Background()

	pubFile := fileModel.File{ID: "f-pub", Key: "images/pub.png", StorageType: "local", URL: "/api/files/images/pub.png", Name: "pub.png", Category: "image", UserID: "u1"}
	privFile := fileModel.File{ID: "f-priv", Key: "images/priv.png", StorageType: "local", URL: "/api/files/images/priv.png", Name: "priv.png", Category: "image", UserID: "u1"}
	extFile := fileModel.File{ID: "f-ext", Key: "ext/1", StorageType: "external", URL: "https://evil.example/a.png", Name: "a.png", Category: "image", UserID: "u1"}
	require.NoError(t, db.Create(&pubFile).Error)
	require.NoError(t, db.Create(&privFile).Error)
	require.NoError(t, db.Create(&extFile).Error)

	pubEcho := echoModel.Echo{ID: "e-pub", Content: "public", Private: false, UserID: "u1"}
	privEcho := echoModel.Echo{ID: "e-priv", Content: "private", Private: true, UserID: "u1"}
	require.NoError(t, db.Create(&pubEcho).Error)
	require.NoError(t, db.Create(&privEcho).Error)

	require.NoError(t, db.Create(&fileModel.EchoFile{EchoID: pubEcho.ID, FileID: pubFile.ID}).Error)
	require.NoError(t, db.Create(&fileModel.EchoFile{EchoID: pubEcho.ID, FileID: extFile.ID}).Error)
	require.NoError(t, db.Create(&fileModel.EchoFile{EchoID: privEcho.ID, FileID: privFile.ID}).Error)

	gotPub, err := repo.GetPublicEchoFileByID(ctx, "f-pub")
	require.NoError(t, err)
	assert.Equal(t, "f-pub", gotPub.ID)

	_, err = repo.GetPublicEchoFileByID(ctx, "f-priv")
	require.ErrorIs(t, err, gorm.ErrRecordNotFound)

	_, err = repo.GetPublicEchoFileByID(ctx, "f-ext")
	require.ErrorIs(t, err, gorm.ErrRecordNotFound)

	_, err = repo.GetPublicEchoFileByID(ctx, "")
	require.ErrorIs(t, err, gorm.ErrRecordNotFound)
}
