package auth

import (
	"net/http"
	"strings"

	"google.golang.org/grpc/codes"

	"github.com/lin-snow/ech0/internal/apierror"
	"github.com/lin-snow/ech0/internal/setting"
)

// ErrServerURL reports that the instance cannot name itself. OAuth metadata
// and token audiences need an absolute origin; a relative issuer silently
// breaks every client, so the endpoints refuse instead of guessing.
var ErrServerURL = apierror.New(
	codes.Unavailable, apierror.ReasonUnavailable, "server URL is not configured",
).WithHTTPStatus(http.StatusServiceUnavailable)

// Issuer returns the canonical origin clients must use. server_url wins, so a
// TLS-terminating proxy needs no trusted-header policy; without it the request
// origin is used, which works for direct access.
// Snapshotter is all the issuer needs: the current desired site settings.
type Snapshotter interface {
	Snapshot() *setting.Snapshot
}

func Issuer(settings Snapshotter, r *http.Request) (string, error) {
	if settings != nil {
		if system, ok := setting.Value[setting.System](settings.Snapshot(), setting.KeySystem); ok && system.ServerURL != "" {
			return strings.TrimRight(system.ServerURL, "/"), nil
		}
	}
	if r == nil || r.Host == "" {
		return "", ErrServerURL
	}
	scheme := "http"
	if r.TLS != nil {
		scheme = "https"
	}
	return scheme + "://" + r.Host, nil
}

// ResourceURL is the canonical MCP resource identifier (RFC 8707).
func ResourceURL(issuer string) string {
	return strings.TrimRight(issuer, "/") + "/mcp"
}
