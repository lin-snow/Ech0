package authz

import "github.com/lin-snow/ech0/internal/entity"

func allowUserAdmin(actor Actor, r Resource) error {
	if r.TargetRole == entity.UserRoleOwner || actor.UserID() == r.TargetID {
		return ErrDenied
	}
	switch actor.Role() {
	case entity.UserRoleOwner:
		// The owner outranks every non-owner account.
	case entity.UserRoleAdmin:
		// An admin manages members only, and cannot grant admin.
		if r.TargetRole != entity.UserRoleMember {
			return ErrDenied
		}
	case entity.UserRoleMember, "":
		return ErrDenied
	default:
		return ErrDenied
	}
	if r.AssignRole != "" {
		if r.AssignRole != entity.UserRoleMember && r.AssignRole != entity.UserRoleAdmin {
			return ErrInvalid
		}
		if actor.Role() != entity.UserRoleOwner {
			return ErrDenied
		}
	}
	return nil
}

func allowUserTransfer(actor Actor, r Resource) error {
	if actor.Role() != entity.UserRoleOwner || actor.UserID() == r.TargetID || r.TargetStatus != entity.UserStatusActive {
		return ErrDenied
	}
	// Ownership moves owner -> admin and admin -> owner. A member must be
	// promoted first, so a single call cannot skip the privileged role.
	if r.TargetRole != entity.UserRoleAdmin {
		return ErrDenied
	}
	return nil
}
