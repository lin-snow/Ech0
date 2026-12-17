package authz

import "context"

// Authorize is the service policy enforcement point. It admits the action,
// then applies the optional record policy. Create and collection actions pass
// a zero Resource.
//
// The two halves stay separate on purpose: admission is a property of the
// credential, a policy is a property of the record. A policy never sees a
// context, a store, or a clock it does not own.
func Authorize(actor Actor, action Action, r Resource) error {
	if reason := admit(actor, action); reason != "" {
		return denial(action, r, reason)
	}
	if action.policy == nil {
		return nil
	}
	if reason := action.policy(actor, r); reason != "" {
		return denial(action, r, reason)
	}
	return nil
}

// Require is the handler boundary helper: it reads the actor from the request
// context and applies one action.
func Require(ctx context.Context, action Action) (Actor, error) {
	actor, ok := From(ctx)
	if !ok {
		return Actor{}, &DenialError{Action: action.name, Reason: ReasonUnauthenticated}
	}
	if err := Admit(actor, action); err != nil {
		return Actor{}, err
	}
	return actor, nil
}
