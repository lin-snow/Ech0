package authz

func allowFileWrite(actor Actor, r Resource) error {
	if !actor.Authenticated() {
		return ErrNotFound
	}
	if actor.UserID() == r.OwnerID || actor.scopes.Has(ScopeFileManage) {
		return nil
	}
	return ErrNotFound
}
