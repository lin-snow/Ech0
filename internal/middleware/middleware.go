// Package middleware holds the HTTP chain shared by every route tree:
// request-id outermost, access-log over recover, recover guarding every
// handler.
package middleware

import (
	"net/http"
	"slices"
)

// Middleware wraps an HTTP handler to add cross-cutting behavior.
type Middleware func(next http.Handler) http.Handler

// Chain composes middlewares around h. The first middleware is the outermost:
// it runs first on the way in and last on the way out.
func Chain(h http.Handler, m ...Middleware) http.Handler {
	for _, mw := range slices.Backward(m) {
		h = mw(h)
	}
	return h
}
