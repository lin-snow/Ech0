package comment

import (
	"github.com/lin-snow/ech0/internal/ratelimit"
	apipb "github.com/lin-snow/ech0/proto/gen/ech0/api/v1"
)

// Handler adapts CommentService to the protobuf CommentService contract.
type Handler struct {
	apipb.UnimplementedCommentServiceServer
	svc     *CommentService
	limiter ratelimit.Limiter
}

func NewHandler(svc *CommentService, limiter ratelimit.Limiter) *Handler {
	return &Handler{svc: svc, limiter: limiter}
}
