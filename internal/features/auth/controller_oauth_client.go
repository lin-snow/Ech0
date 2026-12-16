package auth

import (
	"context"
	"net/http"
	"strings"

	"github.com/lin-snow/ech0/internal/auth/authn/cimd"
)

// resolvedClient is the view of a Client ID Metadata Document.
type resolvedClient struct {
	ID       string
	Name     string
	Metadata cimd.Metadata
}

func (c resolvedClient) allowsRedirect(uri string) bool {
	return c.Metadata.AllowsRedirect(uri)
}

// resolveOAuthClient resolves the Client ID Metadata Document. The server no
// longer has a dynamic-registration table; client_id is always a CIMD URL.
func (s *Server) resolveOAuthClient(ctx context.Context, clientID string) (resolvedClient, error) {
	if !cimd.IsClientIDURL(clientID) || s.cimd == nil {
		return resolvedClient{}, cimd.ErrInvalidClient
	}
	metadata, err := s.cimd.Resolve(ctx, clientID)
	if err != nil {
		return resolvedClient{}, err
	}
	return resolvedClient{ID: metadata.ClientID, Name: metadata.ClientName, Metadata: metadata}, nil
}

// rejectsClientAuthentication reports whether a CIMD client presented a
// credential. CIMD clients are public clients and must not use shared secrets.
func rejectsClientAuthentication(r *http.Request) bool {
	return r.PostForm.Get("client_secret") != "" ||
		r.PostForm.Get("client_assertion") != "" ||
		strings.HasPrefix(strings.ToLower(r.Header.Get("Authorization")), "basic ")
}
