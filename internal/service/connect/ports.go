// SPDX-License-Identifier: AGPL-3.0-or-later
// Copyright (C) 2025-2026 lin-snow

package service

import (
	"context"
	"errors"

	commonModel "github.com/lin-snow/ech0/internal/model/common"
	model "github.com/lin-snow/ech0/internal/model/connect"
	echoModel "github.com/lin-snow/ech0/internal/model/echo"
	fileModel "github.com/lin-snow/ech0/internal/model/file"
	commonService "github.com/lin-snow/ech0/internal/service/common"
)

var (
	ErrConnectProfileNotReady  = errors.New("connect profile not ready")
	ErrConnectServerURLMissing = errors.New("server_url is not configured")
	ErrInvalidFeedParam        = errors.New("invalid feed parameter")
	ErrIdentityChanged         = errors.New("connect peer identity changed")
	ErrPublicFileNotFound      = errors.New("public file not found")
)

type Service interface {
	AddConnect(ctx context.Context, connected model.Connected) error
	DeleteConnect(ctx context.Context, id string) error
	GetConnect() (model.Connect, error)
	GetConnectProfile(ctx context.Context) (model.PeerProfileV1, error)
	ListPublicEchoesV1(ctx context.Context, pageSize int, pageToken string) (model.V1ListEchoesResponse, error)
	ResolvePublicFileRedirectURL(ctx context.Context, fileID string) (string, error)
	GetConnectsInfo() ([]model.Connect, error)
	GetConnects() ([]model.Connected, error)
	GetConnectsHealth() ([]model.ConnectedHealth, error)
}

type Repository interface {
	GetAllConnects(ctx context.Context) ([]model.Connected, error)
	GetConnectByEndpointID(ctx context.Context, endpointID string) (*model.Connected, error)
	GetConnectByURL(ctx context.Context, connectURL string) (*model.Connected, error)
	GetPublicEchoFileByID(ctx context.Context, fileID string) (*fileModel.File, error)
	CreateConnect(ctx context.Context, connected *model.Connected) error
	UpdateConnect(ctx context.Context, connected *model.Connected) error
	DeleteConnect(ctx context.Context, id string) error
}

type EchoRepository interface {
	GetTodayEchos(scope echoModel.PrivateScope, timezone string) []echoModel.Echo
	GetEchosByPage(page, pageSize int, search string, scope echoModel.PrivateScope) ([]echoModel.Echo, int64)
	QueryEchos(queryDto commonModel.EchoQueryDto, scope echoModel.PrivateScope) ([]echoModel.Echo, int64, error)
}

type CommonService = commonService.Service
