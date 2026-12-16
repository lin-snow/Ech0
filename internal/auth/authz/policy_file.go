package authz

// allowFileWrite lets the uploader or a file manager change a file's record.
// Anonymous callers never reach it: every file action is AccessAuthenticated.
func allowFileWrite(actor Actor, r Resource) Reason {
	if actor.UserID() == r.OwnerID || actor.scopes.Has(ScopeFileManage) {
		return ""
	}
	return ReasonHidden
}
