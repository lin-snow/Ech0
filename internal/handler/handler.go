package handler

import (
	"github.com/lin-snow/ech0/internal/ratelimit"
	"github.com/lin-snow/ech0/internal/service"
	apipb "github.com/lin-snow/ech0/proto/gen/api"
)

type APIHandler struct {
	apipb.UnimplementedEchoServiceServer
	apipb.UnimplementedCommentServiceServer
	apipb.UnimplementedUserServiceServer
	apipb.UnimplementedFileServiceServer
	apipb.UnimplementedSettingsServiceServer
	apipb.UnimplementedWebhookServiceServer

	svc     *service.APIService
	limiter ratelimit.Limiter
}

func NewAPIHandler(svc *service.APIService, limiter ratelimit.Limiter) *APIHandler {
	return &APIHandler{svc: svc, limiter: limiter}
}
