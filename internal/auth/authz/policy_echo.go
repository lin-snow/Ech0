package authz

import (
	"github.com/lin-snow/ech0/internal/entity"
)

func allowEchoRead(actor Actor, r Resource) Reason {
	if r.Status == entity.EchoStatusDraft {
		if actor.UserID() != r.OwnerID {
			return ReasonHidden
		}
		return ""
	}
	switch r.Visibility {
	case entity.VisibilityPublic:
		return ""
	case entity.VisibilityProtected:
		if !actor.Authenticated() {
			return ReasonUnauthenticated
		}
		return ""
	case entity.VisibilityPrivate:
		if actor.UserID() != r.OwnerID {
			return ReasonHidden
		}
		return ""
	default:
		return ReasonHidden
	}
}

func allowEchoUpdate(actor Actor, r Resource) Reason {
	if actor.UserID() != r.OwnerID {
		return ReasonHidden
	}
	return ""
}

func allowEchoDelete(actor Actor, r Resource) Reason {
	if actor.UserID() == r.OwnerID {
		return ""
	}
	if actor.scopes.Has(ScopeEchoManage) && r.Visibility != entity.VisibilityPrivate {
		return ""
	}
	return ReasonHidden
}
