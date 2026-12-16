package echo

import (
	"context"

	apipb "github.com/lin-snow/ech0/proto/gen/ech0/api/v1"
)

// ReactionHandler adapts ReactionService. The catalog is a compile-time table
// owned by the echo domain; reacting writes an Echo and stays on EchoService.
type ReactionHandler struct {
	apipb.UnimplementedReactionServiceServer
	svc *EchoService
}

func NewReactionHandler(svc *EchoService) *ReactionHandler {
	return &ReactionHandler{svc: svc}
}

func (h *ReactionHandler) GetReactionCatalog(context.Context, *apipb.GetReactionCatalogRequest) (*apipb.ReactionCatalog, error) {
	catalog := h.svc.ReactionCatalog()
	items := make([]*apipb.ReactionEmoji, 0, len(catalog))
	for _, item := range catalog {
		items = append(items, &apipb.ReactionEmoji{Reaction: string(item.Type), Emoji: item.Emoji})
	}
	return &apipb.ReactionCatalog{Reactions: items}, nil
}
