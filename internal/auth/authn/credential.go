package authn

import "errors"

// ErrInvalidCredential means the credential does not resolve to an active
// account. A request with this error continues as anonymous.
var ErrInvalidCredential = errors.New("authn: invalid credential")
