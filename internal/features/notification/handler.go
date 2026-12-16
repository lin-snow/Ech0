package notification

import (
	apipb "github.com/lin-snow/ech0/proto/gen/ech0/api/v1"
)

// Handler adapts the notification service to the protobuf contract.
type Handler struct {
	apipb.UnimplementedNotificationServiceServer
	svc *Service
}

func NewHandler(svc *Service) *Handler {
	return &Handler{svc: svc}
}
