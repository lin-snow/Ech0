package user

import apipb "github.com/lin-snow/ech0/proto/gen/ech0/api/v1"

// Handler adapts UserService to the protobuf UserService contract.
type Handler struct {
	apipb.UnimplementedUserServiceServer
	svc *UserService
}

func NewHandler(svc *UserService) *Handler {
	return &Handler{svc: svc}
}
