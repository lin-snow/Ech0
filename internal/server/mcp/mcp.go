// Package mcp serves the stateless Model Context Protocol endpoint. One
// process-wide streamable handler dispatches to a per-scope server, so a token
// only ever sees the tools its grant can actually call.
package mcp

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"runtime/debug"
	"strings"
	"time"

	sdkmcp "github.com/modelcontextprotocol/go-sdk/mcp"
	"google.golang.org/grpc/codes"

	"github.com/lin-snow/ech0/internal/apierror"
	"github.com/lin-snow/ech0/internal/authn"
	"github.com/lin-snow/ech0/internal/authz"
	"github.com/lin-snow/ech0/internal/cache"
	"github.com/lin-snow/ech0/internal/handler"
	authserver "github.com/lin-snow/ech0/internal/server/auth"
	"github.com/lin-snow/ech0/internal/service"
)

const (
	maxBodyBytes = 1 << 20
	toolTimeout  = 10 * time.Second
)

const instructions = "Tools for this Ech0 instance. Posts are the timeline; tags, comments, " +
	"files, webhooks and accounts are separate resources. Read before writing, send complete " +
	"state on update, and pass version fields back unchanged for optimistic concurrency."

// Server owns the /mcp route and the per-grant tool servers.
type Server struct {
	api      *handler.APIHandler
	settings *service.SettingService
	handler  http.Handler
	servers  *cache.Cache[*sdkmcp.Server]
	version  string
}

// New builds the MCP module. The HTTP handler is stateless: each request gets
// a temporary session whose server is selected from the caller's scopes.
func New(api *handler.APIHandler, settings *service.SettingService) *Server {
	s := &Server{
		api:      api,
		settings: settings,
		version:  buildVersion(),
		servers:  cache.New[*sdkmcp.Server](cache.Options{MaxEntries: 128, TTL: time.Hour}),
	}
	s.handler = sdkmcp.NewStreamableHTTPHandler(s.serverFor, &sdkmcp.StreamableHTTPOptions{
		Stateless:           true,
		JSONResponse:        true,
		MaxRequestBodyBytes: maxBodyBytes,
		Logger:              slog.Default(),
	})
	return s
}

func (s *Server) Register(mux *http.ServeMux) error {
	mux.HandleFunc("POST /mcp", s.handle)
	// The streamable transport is POST-only; without this the SPA fallback
	// would answer GET /mcp with HTML.
	mux.HandleFunc("/mcp", func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Allow", http.MethodPost)
		http.Error(w, "Method Not Allowed", http.StatusMethodNotAllowed)
	})
	return nil
}

func (s *Server) serverFor(r *http.Request) *sdkmcp.Server {
	actor, _ := authz.From(r.Context())
	key := strings.Join(actor.ScopeStrings(), " ")
	if server, ok := s.servers.Get(key); ok {
		return server
	}
	server := s.build(actor)
	s.servers.Set(key, server)
	return server
}

func (s *Server) build(actor authz.Actor) *sdkmcp.Server {
	server := sdkmcp.NewServer(&sdkmcp.Implementation{
		Name:    "ech0",
		Version: s.version,
	}, &sdkmcp.ServerOptions{Instructions: instructions})
	for _, tool := range catalog {
		if !actor.HasAll(tool.scopes) {
			continue
		}
		tool.add(server, s, &sdkmcp.Tool{Name: tool.name, Description: tool.description})
	}
	return server
}

// handle is the bearer gate. It rejects cookie sessions and tokens minted for
// another resource before any JSON-RPC method runs.
func (s *Server) handle(w http.ResponseWriter, r *http.Request) {
	issuer, err := authserver.Issuer(s.settings, r)
	if err != nil {
		apierror.Write(w, r, err)
		return
	}
	body, err := readBody(r)
	if err != nil {
		apierror.Write(w, r, err)
		return
	}
	actor, _ := authz.From(r.Context())
	_, required := requestedTool(body)
	if !actor.Authenticated() || actor.Kind() != authn.KindToken {
		s.challenge(w, r, issuer, required, authn.InvalidCredential(r.Context()))
		return
	}
	if !strings.EqualFold(actor.Audience(), authserver.ResourceURL(issuer)) {
		s.challenge(w, r, issuer, required, true)
		return
	}
	if len(required) > 0 && !actor.HasAll(required) {
		w.Header().Set("WWW-Authenticate", fmt.Sprintf(
			`Bearer error="insufficient_scope", scope=%q, resource_metadata=%q`,
			scopeList(required), protectedResourceURL(issuer),
		))
		apierror.Write(w, r, apierror.PermissionDenied(
			apierror.ReasonPermissionDenied, "token lacks the scopes this tool requires",
		))
		return
	}
	r.Body = io.NopCloser(bytes.NewReader(body))
	s.handler.ServeHTTP(w, r)
}

func (s *Server) challenge(w http.ResponseWriter, r *http.Request, issuer string, required []authz.Scope, invalid bool) {
	header := fmt.Sprintf(`Bearer resource_metadata=%q`, protectedResourceURL(issuer))
	if invalid {
		header += `, error="invalid_token"`
	}
	if len(required) > 0 {
		header += fmt.Sprintf(`, scope=%q`, scopeList(required))
	}
	w.Header().Set("WWW-Authenticate", header)
	apierror.Write(w, r, apierror.Unauthenticated("authentication required"))
}

type rpcEnvelope struct {
	Method string `json:"method"`
	Params struct {
		Name string `json:"name"`
	} `json:"params"`
}

func requestedTool(body []byte) (string, []authz.Scope) {
	var envelope rpcEnvelope
	if err := json.Unmarshal(body, &envelope); err != nil || envelope.Method != "tools/call" {
		return "", nil
	}
	return envelope.Params.Name, toolScopes[envelope.Params.Name]
}

func readBody(r *http.Request) ([]byte, error) {
	body, err := io.ReadAll(io.LimitReader(r.Body, maxBodyBytes+1))
	if err != nil {
		return nil, apierror.InvalidField("body", "cannot read request body")
	}
	if len(body) > maxBodyBytes {
		return nil, apierror.New(
			codes.ResourceExhausted, apierror.ReasonPayloadTooLarge, "request body too large",
		).WithHTTPStatus(http.StatusRequestEntityTooLarge)
	}
	return body, nil
}

func scopeList(scopes []authz.Scope) string {
	values := make([]string, 0, len(scopes))
	for _, scope := range scopes {
		values = append(values, string(scope))
	}
	return strings.Join(values, " ")
}

func protectedResourceURL(issuer string) string {
	return strings.TrimRight(issuer, "/") + "/.well-known/oauth-protected-resource/mcp"
}

func buildVersion() string {
	if info, ok := debug.ReadBuildInfo(); ok && info.Main.Version != "" && info.Main.Version != "(devel)" {
		return info.Main.Version
	}
	return "dev"
}
