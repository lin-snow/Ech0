package service

import (
	"github.com/lin-snow/ech0/internal/authz"
	"github.com/lin-snow/ech0/internal/entity"
)

// scopeKey binds a pagination cursor to the caller's effective authority.
// Admins and owners share the broad catalog; members get their own token, so
// a member cannot replay an admin cursor (and vice versa).
func scopeKey(p authz.Actor) string {
	if !p.Authenticated() {
		return "anon"
	}
	if p.Role() == entity.UserRoleAdmin || p.Role() == entity.UserRoleOwner {
		return "admin:" + p.UserID().String()
	}
	return "user:" + p.UserID().String()
}
