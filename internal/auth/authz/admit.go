package authz

import "github.com/lin-snow/ech0/internal/entity"

// admit is the non-record half of a decision: credential class, then scopes.
// It never inspects a resource. "" means the caller may proceed to the policy.
func admit(actor Actor, action Action) Reason {
	switch action.access {
	case AccessAuthenticated:
		if !actor.Authenticated() {
			return ReasonUnauthenticated
		}
	case AccessPublic:
		// Anyone, including anonymous callers.
	case AccessSession:
		if !actor.Authenticated() {
			return ReasonUnauthenticated
		}
		if actor.Kind() != entity.CredentialKindSession {
			return ReasonSessionRequired
		}
	case AccessFreshSession:
		if !actor.Authenticated() {
			return ReasonUnauthenticated
		}
		if actor.Kind() != entity.CredentialKindSession {
			return ReasonSessionRequired
		}
		if !actor.Fresh() {
			return ReasonSessionStale
		}
	default:
		// Unreachable with the closed Access set; fail closed without
		// telling the caller which value was misconfigured.
		return ReasonHidden
	}

	// Scopes bind credentials, not public reachability. A public action stays
	// reachable anonymously; an authenticated caller must still hold its
	// scopes, so a token can be narrower than the role that minted it.
	if len(action.scopes) > 0 && actor.Authenticated() && !actor.scopes.HasAll(action.scopes) {
		return ReasonScopeMissing
	}
	return ""
}

// Admit checks only the non-record requirements. Handlers use it when the
// action has no policy; services use Authorize, which runs admit first.
func Admit(actor Actor, action Action) error {
	if reason := admit(actor, action); reason != "" {
		return denial(action, Resource{}, reason)
	}
	return nil
}
