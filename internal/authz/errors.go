package authz

import "errors"

// Sentinel errors returned by the pure policy layer. Transport maps them to
// 401, 403, 404, or 400; authz never imports apierror or HTTP packages.
var (
	ErrUnauthenticated = errors.New("authz: authentication required")
	ErrDenied          = errors.New("authz: permission denied")
	ErrNotFound        = errors.New("authz: not found")
	ErrInvalid         = errors.New("authz: invalid value")
)
