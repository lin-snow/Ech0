// SPDX-License-Identifier: AGPL-3.0-or-later
// Copyright (C) 2025-2026 lin-snow

package handler

import (
	"context"
	"errors"
	"net/http"
	"strconv"

	"github.com/gin-gonic/gin"
	commonModel "github.com/lin-snow/ech0/internal/model/common"
	connectModel "github.com/lin-snow/ech0/internal/model/connect"
	service "github.com/lin-snow/ech0/internal/service/connect"
)

type ConnectHandler struct {
	connectService service.Service
}

func NewConnectHandler(connectService service.Service) *ConnectHandler {
	return &ConnectHandler{
		connectService: connectService,
	}
}

type (
	GetConnectInput      struct{}
	GetConnectsInput     struct{}
	GetConnectsInfoInput struct{}
	GetConnectsHealthIn  struct{}
	AddConnectInput      struct {
		Body connectModel.AddConnectDto
	}
	DeleteConnectInput struct {
		ID string `path:"id" format:"uuid" doc:"Connection ID (UUID)"`
	}
)

type (
	ConnectOutput       = commonModel.Result[connectModel.Connect]
	ConnectedListOutput = commonModel.Result[[]connectModel.Connected]
	ConnectListOutput   = commonModel.Result[[]connectModel.Connect]
	ConnectHealthOutput = commonModel.Result[[]connectModel.ConnectedHealth]
	EmptyOutput         = commonModel.Result[any]
)

func (connectHandler *ConnectHandler) GetConnect(ctx context.Context, _ *GetConnectInput) (ConnectOutput, error) {
	connect, err := connectHandler.connectService.GetConnect()
	if err != nil {
		return ConnectOutput{}, err
	}
	return commonModel.OK(connect, commonModel.CONNECT_SUCCESS), nil
}

func (connectHandler *ConnectHandler) GetConnects(ctx context.Context, _ *GetConnectsInput) (ConnectedListOutput, error) {
	connects, err := connectHandler.connectService.GetConnects()
	if err != nil {
		return ConnectedListOutput{}, err
	}
	return commonModel.OK(connects, commonModel.GET_CONNECTED_LIST_SUCCESS), nil
}

func (connectHandler *ConnectHandler) GetConnectsInfo(ctx context.Context, _ *GetConnectsInfoInput) (ConnectListOutput, error) {
	connects, err := connectHandler.connectService.GetConnectsInfo()
	if err != nil {
		return ConnectListOutput{}, err
	}
	return commonModel.OK(connects, commonModel.GET_CONNECT_INFO_SUCCESS), nil
}

func (connectHandler *ConnectHandler) GetConnectsHealth(ctx context.Context, _ *GetConnectsHealthIn) (ConnectHealthOutput, error) {
	rows, err := connectHandler.connectService.GetConnectsHealth()
	if err != nil {
		return ConnectHealthOutput{}, err
	}
	return commonModel.OK(rows, commonModel.GET_CONNECT_HEALTH_SUCCESS), nil
}

func (connectHandler *ConnectHandler) AddConnect(ctx context.Context, in *AddConnectInput) (EmptyOutput, error) {
	connected := connectModel.Connected{ConnectURL: in.Body.ConnectURL}
	if err := connectHandler.connectService.AddConnect(ctx, connected); err != nil {
		return EmptyOutput{}, err
	}
	return commonModel.OK[any](nil, commonModel.ADD_CONNECT_SUCCESS), nil
}

func (connectHandler *ConnectHandler) DeleteConnect(ctx context.Context, in *DeleteConnectInput) (EmptyOutput, error) {
	if err := connectHandler.connectService.DeleteConnect(ctx, in.ID); err != nil {
		return EmptyOutput{}, err
	}
	return commonModel.OK[any](nil, commonModel.DELETE_CONNECT_SUCCESS), nil
}

// GetConnectProfileV1 serves the bare ech0-connect/1 profile document at
// GET /api/v1/connect/profile (no Result[T] envelope).
func (connectHandler *ConnectHandler) GetConnectProfileV1(c *gin.Context) {
	profile, err := connectHandler.connectService.GetConnectProfile(c.Request.Context())
	if err != nil {
		switch {
		case errors.Is(err, service.ErrConnectProfileNotReady):
			c.JSON(http.StatusNotFound, gin.H{"message": err.Error()})
		case errors.Is(err, service.ErrConnectServerURLMissing):
			c.JSON(http.StatusPreconditionFailed, gin.H{"message": err.Error()})
		default:
			c.JSON(http.StatusInternalServerError, gin.H{"message": "failed to load connect profile"})
		}
		return
	}
	c.Header("Cache-Control", "public, max-age=300")
	c.JSON(http.StatusOK, profile)
}

// ListPublicEchoesV1 serves the anonymous public Echo feed at GET /api/v1/echoes
// in protojson-compatible ech0.api.v1.ListEchoesResponse shape.
func (connectHandler *ConnectHandler) ListPublicEchoesV1(c *gin.Context) {
	if visibility := c.Query("visibility"); visibility != "" && visibility != "public" {
		c.JSON(http.StatusBadRequest, gin.H{"message": "only visibility=public is supported"})
		return
	}

	pageSize := 0
	if rawSize := c.Query("page_size"); rawSize != "" {
		parsed, err := strconv.Atoi(rawSize)
		if err != nil || parsed < 0 {
			c.JSON(http.StatusBadRequest, gin.H{"message": "invalid page_size"})
			return
		}
		pageSize = parsed
	}

	resp, err := connectHandler.connectService.ListPublicEchoesV1(c.Request.Context(), pageSize, c.Query("page_token"))
	if err != nil {
		if errors.Is(err, service.ErrInvalidFeedParam) {
			c.JSON(http.StatusBadRequest, gin.H{"message": err.Error()})
			return
		}
		c.JSON(http.StatusInternalServerError, gin.H{"message": "failed to list public echoes"})
		return
	}
	c.JSON(http.StatusOK, resp)
}

// RedirectPublicFileContent resolves GET /files/:id/content to a 302 redirect
// to the file's public URL (local /api/files/..., S3/CDN, or external URL) so
// commercial Ech0 can render attachments from open-source peers without
// proxying file bytes through Go handlers.
func (connectHandler *ConnectHandler) RedirectPublicFileContent(c *gin.Context) {
	target, err := connectHandler.connectService.ResolvePublicFileRedirectURL(c.Request.Context(), c.Param("id"))
	if err != nil {
		if errors.Is(err, service.ErrPublicFileNotFound) {
			c.JSON(http.StatusNotFound, gin.H{"message": err.Error()})
			return
		}
		c.JSON(http.StatusInternalServerError, gin.H{"message": "failed to resolve file"})
		return
	}
	c.Header("X-Content-Type-Options", "nosniff")
	c.Header("Cache-Control", "private, max-age=60")
	c.Redirect(http.StatusFound, target)
}
