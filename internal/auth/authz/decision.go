package authz

// Reason is the machine-readable cause of a refusal. The names mirror the
// transport catalogue (internal/apierror/reasons.go) one for one, except
// ReasonHidden, which never reaches the wire: it is answered as the record
// type's _NOT_FOUND. Both layers therefore speak one vocabulary, and a new
// refusal cause cannot appear without a matching status decision.
type Reason string

const (
	// ReasonUnauthenticated: the action needs a credential and none was resolved.
	ReasonUnauthenticated Reason = "UNAUTHENTICATED"
	// ReasonScopeMissing: the credential is valid but lacks a required scope.
	ReasonScopeMissing Reason = "SCOPE_MISSING"
	// ReasonSessionRequired: the action is reserved for browser sessions.
	ReasonSessionRequired Reason = "SESSION_REQUIRED"
	// ReasonSessionStale: the session authenticated longer ago than MaxAuthAge.
	ReasonSessionStale Reason = "SESSION_STALE"
	// ReasonNotOwner: the caller is not the record's owner.
	ReasonNotOwner Reason = "NOT_OWNER"
	// ReasonHidden: the record exists but must not be acknowledged to this
	// caller. Transport answers 404, not 403, to keep ids unenumerable.
	ReasonHidden Reason = "NOT_VISIBLE"
	// ReasonRoleInsufficient: the caller's role does not permit the transition.
	ReasonRoleInsufficient Reason = "ROLE_INSUFFICIENT"
)

// DenialError is the single refusal value. It carries no resource id: the audit
// trail records what kind of record was refused, never which one.
type DenialError struct {
	Action   string
	Resource ResourceType
	Reason   Reason
}

func (d *DenialError) Error() string {
	switch {
	case d.Action == "" && d.Resource == "":
		return "authz: " + string(d.Reason)
	case d.Resource == "":
		return "authz: " + d.Action + ": " + string(d.Reason)
	default:
		return "authz: " + d.Action + " on " + string(d.Resource) + ": " + string(d.Reason)
	}
}

// IndeterminateError is the third state of an authorization decision: neither
// allow nor deny, because the check itself failed (store outage, timeout).
// It is the error half of k8s's Authorizer.Authorize (Decision, error) and of
// OPA's "undefined", carried as a typed error because this stack returns one
// error. Transport maps it to 503: retryable, and never a claim about the
// caller's authority.
type IndeterminateError struct{ Err error }

func (i *IndeterminateError) Error() string {
	if i.Err == nil {
		return "authz: undecidable"
	}
	return "authz: undecidable: " + i.Err.Error()
}

func (i *IndeterminateError) Unwrap() error { return i.Err }

func denial(action Action, r Resource, reason Reason) error {
	return &DenialError{Action: action.name, Resource: r.Type, Reason: reason}
}
