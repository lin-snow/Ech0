package echo

import (
	"context"

	"github.com/lin-snow/ech0/internal/auth/authz"
	"github.com/lin-snow/ech0/internal/clientip"
	"github.com/lin-snow/ech0/internal/ratelimit"
	apipb "github.com/lin-snow/ech0/proto/gen/ech0/api/v1"
)

// Handler adapts EchoService to the protobuf EchoService contract.
type Handler struct {
	apipb.UnimplementedEchoServiceServer
	svc     *EchoService
	limiter ratelimit.Limiter
}

func NewHandler(svc *EchoService, limiter ratelimit.Limiter) *Handler {
	return &Handler{svc: svc, limiter: limiter}
}

// chargeSocialWrite admits a public social write: a member spends the user
// budget, an anonymous Visitor spends the client-address budget because
// ratelimit.Charge is a no-op without a credential.
func (h *Handler) chargeSocialWrite(ctx context.Context) error {
	if actor := authz.ActorFrom(ctx); actor.Authenticated() {
		return ratelimit.Charge(ctx, h.limiter, ratelimit.ScopeWriteUser)
	}
	key, _ := clientip.RateKeyFromContext(ctx)
	return ratelimit.ChargeKey(h.limiter, ratelimit.ScopeSocialWriteIP, key)
}
