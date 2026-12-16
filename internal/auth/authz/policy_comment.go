package authz

import (
	"github.com/lin-snow/ech0/internal/entity"
)

// allowCommentModerate is a type guard: private-Echo visibility is checked by
// the service before any moderation write reaches the repository.
func allowCommentModerate(_ Actor, r Resource) Reason {
	if r.Type != ResourceComment {
		return ReasonHidden
	}
	return ""
}

// allowCommentDelete lets a signed-in author remove their own comment, and a
// moderator remove any comment.
func allowCommentDelete(actor Actor, r Resource) Reason {
	if r.Type != ResourceComment {
		return ReasonHidden
	}
	if r.OwnerID != (entity.UserID{}) && actor.UserID() == r.OwnerID {
		return ""
	}
	if actor.scopes.Has(ScopeCommentModerate) {
		return ""
	}
	return ReasonHidden
}
