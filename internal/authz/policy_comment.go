package authz

import "github.com/lin-snow/ech0/internal/entity"

// allowCommentModerate is a type guard: private-Echo visibility is checked by
// the service before any moderation write reaches the repository.
func allowCommentModerate(_ Actor, r Resource) error {
	if r.Type != ResourceComment {
		return ErrNotFound
	}
	return nil
}

// allowCommentDelete lets a signed-in author remove their own comment, and a
// moderator remove any comment.
func allowCommentDelete(actor Actor, r Resource) error {
	if r.Type != ResourceComment {
		return ErrNotFound
	}
	if r.OwnerID != (entity.UserID{}) && actor.UserID() == r.OwnerID {
		return nil
	}
	if actor.scopes.Has(ScopeCommentModerate) {
		return nil
	}
	return ErrNotFound
}
