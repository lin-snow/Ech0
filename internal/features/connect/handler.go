package connect

import (
	"github.com/lin-snow/ech0/internal/ratelimit"
	apipb "github.com/lin-snow/ech0/proto/gen/ech0/api/v1"
)

// Handler adapts Service and Feed to the protobuf ConnectService contract.
type Handler struct {
	apipb.UnimplementedConnectServiceServer
	svc     *Service
	feed    *Feed
	limiter ratelimit.Limiter
}

func NewHandler(svc *Service, feed *Feed, limiter ratelimit.Limiter) *Handler {
	if svc == nil || feed == nil {
		panic("connect: incomplete handler dependencies")
	}
	return &Handler{svc: svc, feed: feed, limiter: limiter}
}
