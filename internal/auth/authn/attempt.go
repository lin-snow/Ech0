package authn

import "context"

// invalidCredentialKey marks a request whose presented credential did not
// resolve. Public surfaces continue anonymously and ignore it; a bearer-only
// surface turns it into an RFC 6750 invalid_token challenge instead of
// pretending no credential was sent.
type invalidCredentialKey struct{}

// WithInvalidCredential records that a credential was presented and rejected.
func WithInvalidCredential(ctx context.Context) context.Context {
	return context.WithValue(ctx, invalidCredentialKey{}, true)
}

// InvalidCredential reports whether the request presented a rejected
// credential. The actor is anonymous in that case.
func InvalidCredential(ctx context.Context) bool {
	presented, _ := ctx.Value(invalidCredentialKey{}).(bool)
	return presented
}
