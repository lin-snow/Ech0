package authz

import "github.com/lin-snow/ech0/internal/entity"

func allowEchoRead(actor Actor, r Resource) error {
	switch r.Visibility {
	case entity.VisibilityPublic:
		return nil
	case entity.VisibilityProtected:
		if !actor.Authenticated() {
			return ErrUnauthenticated
		}
		if !actor.scopes.Has(ScopeEchoPrivate) {
			return ErrDenied
		}
		return nil
	case entity.VisibilityPrivate:
		if actor.UserID() != r.OwnerID {
			return ErrNotFound
		}
		if !actor.scopes.Has(ScopeEchoPrivate) {
			return ErrDenied
		}
		return nil
	default:
		return ErrNotFound
	}
}

func allowEchoUpdate(actor Actor, r Resource) error {
	if actor.UserID() != r.OwnerID {
		return ErrNotFound
	}
	return nil
}

func allowEchoDelete(actor Actor, r Resource) error {
	if actor.UserID() == r.OwnerID {
		return nil
	}
	if actor.scopes.Has(ScopeEchoManage) && r.Visibility != entity.VisibilityPrivate {
		return nil
	}
	return ErrNotFound
}
