package authz

import (
	"github.com/lin-snow/ech0/internal/entity"
)

// allowUserAdmin decides status and role changes. The requested role value is
// validated by the service before this runs: a policy answers authority, not
// payload shape.
func allowUserAdmin(actor Actor, r Resource) Reason {
	if r.TargetRole == entity.UserRoleOwner || actor.UserID() == r.TargetID {
		return ReasonRoleInsufficient
	}
	switch actor.Role() {
	case entity.UserRoleOwner:
		// The owner outranks every non-owner account.
	case entity.UserRoleAdmin:
		// An admin manages members only, and cannot grant admin.
		if r.TargetRole != entity.UserRoleMember {
			return ReasonRoleInsufficient
		}
	case entity.UserRoleMember, "":
		return ReasonRoleInsufficient
	default:
		return ReasonRoleInsufficient
	}
	// Only the owner may hand out a privileged role.
	if r.AssignRole != "" && actor.Role() != entity.UserRoleOwner {
		return ReasonRoleInsufficient
	}
	return ""
}

// allowUserPurge is narrower than transfer: only the owner may destroy an
// account, never themselves, and never another owner. Leaving the space with
// zero owners would break the single-owner invariant, so a transfer must come
// first.
func allowUserPurge(actor Actor, r Resource) Reason {
	if actor.Role() != entity.UserRoleOwner || actor.UserID() == r.TargetID || r.TargetRole == entity.UserRoleOwner {
		return ReasonRoleInsufficient
	}
	return ""
}

func allowUserTransfer(actor Actor, r Resource) Reason {
	if actor.Role() != entity.UserRoleOwner || actor.UserID() == r.TargetID || r.TargetStatus != entity.UserStatusActive {
		return ReasonRoleInsufficient
	}
	// Ownership moves owner -> admin and admin -> owner. A member must be
	// promoted first, so a single call cannot skip the privileged role.
	if r.TargetRole != entity.UserRoleAdmin {
		return ReasonRoleInsufficient
	}
	return ""
}
