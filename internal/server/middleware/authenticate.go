package middleware

import (
	"errors"
	"net/http"

	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	"github.com/lin-snow/ech0/internal/apierror"
	"github.com/lin-snow/ech0/internal/auth/authn"
	"github.com/lin-snow/ech0/internal/auth/authz"
)

// Authenticate resolves the request credential once and publishes the actor.
// An invalid credential clears the cookie and continues anonymous so public
// reads still work; a storage failure is unavailable, not unauthenticated.
func Authenticate(resolver *authn.Resolver) Middleware {
	return func(next http.Handler) http.Handler {
		if resolver == nil {
			return next
		}
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			identity, source, err := resolver.Resolve(r.Context(), r)
			if err != nil {
				if errors.Is(err, authn.ErrInvalidCredential) || errors.Is(err, authn.ErrNoCredential) {
					ctx := r.Context()
					if source != authn.SourceNone {
						ctx = authn.WithInvalidCredential(ctx)
					}
					if source == authn.SourceCookie {
						resolver.Cookie().Clear(w, r)
					}
					next.ServeHTTP(w, r.WithContext(ctx))
					return
				}
				apierror.Write(w, r, status.Error(codes.Unavailable, "authentication unavailable"))
				return
			}
			ctx := authz.WithActor(r.Context(), authz.NewActor(identity))
			next.ServeHTTP(w, r.WithContext(ctx))
		})
	}
}
