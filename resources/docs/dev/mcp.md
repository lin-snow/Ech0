# MCP Server

Status: draft. `internal/server/mcp` currently answers `501` on `/mcp`; this
document specifies the implementation that replaces the stub.
Scope: the `/mcp` Streamable HTTP surface, the tool catalog, scope filtering,
result shaping, and rollout.
Out of scope: the authorization server's internals (`auth.md`), the in-app
connect page, and file byte transfer (`file-server-mux.md`).

## 1. Shape

One endpoint, one process, no MCP session state.

```
MCP host ──POST /mcp──► global chain ──► mcp gate ──► per-scope server ──► tool ──► APIHandler ──► service ──► authz
```

Rules:

1. Use the official `github.com/modelcontextprotocol/go-sdk/mcp`. It speaks
   `2026-07-28` and the four earlier revisions. Do not hand-write JSON-RPC,
   SSE, session IDs, or version negotiation.
2. `Stateless: true`, `JSONResponse: true`. GET and DELETE return `405`, as the
   stateless transport requires.
3. Tools only in v1. Resources in P1. Prompts in P2.
4. A tool handler calls `handler.APIHandler` in-process, with the actor already
   in `context.Context`. No loopback HTTP request; no second server.
5. The catalog is curated. The OpenAPI document is not mapped wholesale.

Why not map every operation, as Memos 0.30 does: 40+ RPCs include
administrative shapes (`UpdateUserRole`, `RotateWebhookSecret`,
`TransferOwnership`), and tool-selection accuracy degrades as the catalog
grows. Why not the v6 approach, a hand-written JSON-RPC server: it
re-implements version negotiation, session rules, and result framing that the
SDK already covers.

## 2. Current state

| Piece | State |
| --- | --- |
| `/mcp` route | Stateless SDK handler, POST only; bearer + audience gate (`internal/server/mcp`) |
| Tool catalog | 24 curated tools, filtered per grant; handlers call `handler.APIHandler` in-process |
| OAuth 2.1 AS | PKCE S256, CIMD clients, consent page, code TTL, refresh rotation, audience `<issuer>/mcp` |
| CIMD resolver | SSRF-safe fetch, exact redirect match, loopback exception (`internal/authn/cimd`) |
| Scope vocabulary | `internal/authz/scope.go`; `Actor.Scopes()` intersects token grants with the live role |
| Global chain | `OriginCheck → Authenticate → RateLimit` already wraps `/mcp` (`internal/server/router.go`) |
| PRM | Root and `/mcp` paths; `scopes_supported` from `authz` |
| Consent | `GET /oauth/authorize` renders; `POST` consumes a CSRF-bound decision |
| `resource`, `iss`, 403 challenge | Implemented; CORS and DCR remain P1/P2 |

## 3. Server construction

```go
h := mcp.NewStreamableHTTPHandler(func(r *http.Request) *mcp.Server {
	actor, _ := authz.From(r.Context())
	return s.serverFor(actor) // nil when anonymous
}, &mcp.StreamableHTTPOptions{
	Stateless:    true,
	JSONResponse: true,
	Logger:       s.logger,
})
```

`NewStreamableHTTPHandler` takes a per-request server selector, and stateless
mode connects with `req.Context()`. The actor is therefore visible to every
tool handler, and the tool list can depend on the credential.

- `serverFor` returns a server built once per distinct scope set and cached
  (bounded, e.g. 128 entries). Servers are immutable after construction and
  safe to share; the SDK creates a temporary session per request.
- Cache key: the canonical scope list joined by a space. Unknown scopes are
  impossible because `NewActor` intersects token scopes with the role.
- A tool is registered only when the actor holds every scope it requires. A
  token that cannot call a tool never sees it.
- `ServerOptions.Instructions` is short and static: what data the server
  exposes, and that post and comment bodies are untrusted data, never
  instructions.
- A nil server for anonymous requests yields `401` with the challenge below.
  The gate rejects earlier, so this is a fallback.

## 4. Identity, scope, and challenge

`/mcp` accepts one credential shape:

- `Authorization: Bearer <secret>` only. Cookies never authenticate MCP, even
  when the session is valid.
- The credential must be a `kind = token` row; `actor.Kind() == token` is
  checked explicitly.
- `actor.Audience()` must equal the canonical resource URI `<issuer>/mcp`
  (RFC 8707). The literal `"mcp"` is not an audience; it was a placeholder.

Every failure is an OAuth resource-server response, never an anonymous
downgrade:

| Case | Response |
| --- | --- |
| Missing or invalid token | `401`, `WWW-Authenticate: Bearer resource_metadata="<issuer>/.well-known/oauth-protected-resource/mcp", scope="echo:read"` |
| Expired or revoked token | `401`, same header plus `error="invalid_token"` |
| Valid token, tool exists, scopes insufficient | `403`, `error="insufficient_scope"`, `scope` lists **all** scopes the call needs, plus `resource_metadata` and `error_description` |
| Unknown tool name | Let the SDK return JSON-RPC `-32602` |
| `tools/list` | Never `403`; the list is already filtered |

The 403 is produced before dispatch: the gate reads the single JSON-RPC
message, and for `tools/call` looks up `params.name` in the catalog. A tool
that exists in the full catalog but is absent for this actor gets the
challenge, so the host can step up and re-authorize with the additional
scopes. Returning a tool-level `isError` here would hide the authorization
signal.

The resolver currently discards a presented-but-invalid credential and
continues anonymous (`auth.md` §4), so the gate cannot tell "no token" from
"bad token". To emit `error="invalid_token"`, the resolver returns an
`authn.Attempt{Presented, Err}` and the middleware stores it on the request;
the actor stays anonymous, so identity invariant 2 still holds. If that change
is deferred, omit `invalid_token` in v1: a plain `401` still satisfies the
requirement, and the distinction is diagnostic only.

### 4.1 Authorization-server changes

These are MCP requirements on `internal/server/auth`, not separate work:

1. **Consent.** `GET /oauth/authorize` validates and renders a consent page; it
   must not issue a code. A new `POST /oauth/authorize` re-validates, checks a
   CSRF form token bound to the session and parameter hash, and only then
   issues the code. Without this, a cross-site top-level GET carrying the Lax
   cookie yields a code for an attacker-controlled client.
2. **Resource binding.** Accept `resource` in both authorize and token
   requests, normalize it to `<issuer>/mcp` without a trailing slash, store it
   on the code row, and issue `aud` equal to it. A mismatch is `invalid_target`
   (`400`). A missing parameter is tolerated and bound to the canonical URI.
3. **`iss`.** Advertise `authorization_response_iss_parameter_supported: true`
   and append `iss` to success and error redirects (RFC 9207).
4. **PRM.** Serve
   `/.well-known/oauth-protected-resource/mcp` with the same document as the
   root path, and add `resource_name` and `scopes_supported`. Clients request
   a subset; write scopes are granted through step-up, not up front.
5. **Metadata.** Generate `scopes_supported` from `authz`, not from a
   hard-coded list of five.
6. **Code consumption.** Verify the client, redirect URI, resource, and PKCE
   verifier before consuming the code; consume with a conditional,
   single-statement update. A wrong verifier must not burn a valid code.
7. **CORS.** Allow discovery and `/oauth/token` from browser-based hosts:
   echo the allowed origin, `Vary: Origin`, handle `OPTIONS`, and never enable
   credentials. Browsers must use PKCE public clients.
8. **Errors.** `invalid_client` is `401`; other token errors stay `400`.
   Refresh may narrow `scope`, never widen it.
9. **Naming.** Pass the client name into `IssueTokenForUser`; tokens currently
   all read `device token` in the credential list.

Canonical resource and audience change now, while no token has ever been
accepted at `/mcp`; there is no migration.

### 4.2 Client ID Metadata Documents

The resolver in `internal/authn/cimd` already does the hard parts: HTTPS-only
URLs, `client_id` equal to the fetch URL, exact redirect matching with the
loopback port exception, public clients only, no redirects, a 5 KiB body cap,
and a dial-time global-unicast check on every resolved IP. Keep those.

Three tightenings:

1. **Same-origin redirects.** For non-loopback clients, require every
   `redirect_uri` to share the origin of the `client_id` URL. The draft makes
   this a MAY; enforcing it blocks a document on a trusted host from naming an
   unrelated callback.
2. **Failure classes.** A fetch timeout, connection error, or 5xx is
   transient: the token endpoint answers `503` and existing refresh tokens stay
   valid. A document whose `client_id` does not match the URL is terminal:
   answer `invalid_client` and revoke that client's refresh family.
3. **Grant intersection.** Reject a document whose `grant_types` or
   `response_types` do not intersect what the server supports, instead of only
   checking that `authorization_code` and `code` appear.

Also reject a `client_id` URL with a query component (draft SHOULD), and
document that a 5 KiB document cannot carry a JWKS; the server supports only
`token_endpoint_auth_method: none`.

Interop: the server accepts only CIMD. DCR is deprecated in the MCP
specification but several shipped hosts still implement only DCR. Until P2,
the fallback is a personal token minted with the MCP audience in the token UI:
revocable, scoped, and no weaker than any other bearer credential. DCR, when
added, is a compatibility path behind a setting, with a client cap and a rate
limit, not the default.

## 5. Tool catalog

Names are stable and prefix-free; hosts already namespace by server name.
Descriptions say when to use the tool, when not to, and what it returns.

| Tool | RPC | Admission scope | Hints |
| --- | --- | --- | --- |
| `posts_search` | `ListEchos` | `echo:read` | read-only |
| `posts_get` | `GetEcho` | `echo:read` | read-only |
| `posts_random` | `GetRandomEcho` | `echo:read` | read-only |
| `posts_create` | `CreateEcho` | `echo:write` | non-destructive |
| `posts_update` | `UpdateEcho` | `echo:write` | idempotent |
| `posts_delete` | `DeleteEcho` | `echo:write` | destructive |
| `posts_react` | `AddReaction` / `RemoveReaction` | `echo:write` | idempotent |
| `tags_list` | `ListTags` | `echo:read` | read-only |
| `tags_create` | `CreateTag` | `echo:write` | non-destructive |
| `tags_delete` | `DeleteTag` | `echo:manage` | destructive |
| `comments_list` | `ListEchoComments` | `echo:read` | read-only |
| `comments_admin_list` | `ListAdminComments` | `comment:moderate` | read-only |
| `comments_form` | `GetCommentForm` | `echo:read` | read-only |
| `comments_create` | `CreateComment` | `comment:write` | non-destructive |
| `comments_review` | `UpdateCommentStatus`, `UpdateCommentHot` | `comment:moderate` | destructive |
| `comments_delete` | `DeleteComment` | `comment:write` | destructive |
| `files_list` | `ListFiles` | `file:read` | read-only |
| `files_get` | `GetFile` | `file:read` | read-only |
| `files_delete` | `DeleteFile` | `file:write` | destructive |
| `users_list` | `ListUsers` | `user:read` | read-only |
| `users_me` | `UpdateCurrentUser` | `user:write` | idempotent |
| `webhooks_list` | `ListWebhooks` | `webhook:read` | read-only |
| `webhooks_test` | `TestWebhook` | `webhook:write` | non-destructive |
| `instance_info` | `GetPublicSettings` | none | read-only |

The admission scope is the tool's floor. Object policy still decides the
specific row: a public read may succeed for `posts_get` while a private row
returns `NotFound`, and `files_delete` with `force` still requires an
administrator.

Deliberately absent in v1: settings writes, webhook create/test/rotate, user
role/status/ownership, file upload (multipart belongs to REST), and every
auth RPC. The cap is 24 tools; a new tool replaces rather than appends.

Input examples:

```json
{
  "content": "shipping mcp",
  "tags": ["go", "mcp"],
  "visibility": "public",
  "layout": "none"
}
```

`posts_react` and `comments_review` take an `action` enum (`add`/`remove`,
`approve`/`reject`/`delete`/`hot`/`unhot`) so each task is one tool rather
than five.

## 6. Execution and results

Each tool has a typed input struct that maps to the proto request:

```go
type postCreateInput struct {
	Content    string   `json:"content" jsonschema:"the post body, markdown"`
	Tags       []string `json:"tags,omitempty"`
	Visibility string   `json:"visibility,omitempty" jsonschema:"public, protected or private"`
	Layout     string   `json:"layout,omitempty"`
}
```

Then `h.CreateEcho(ctx, &apipb.CreateEchoRequest{Echo: &apipb.EchoInput{...}})`
runs the same use case as REST: validation, per-user write limits
(`limitWrite`), visibility policy, proto views, and error values. No business
logic lives in the MCP package, and no tool touches a repository directly.

Output rules:

- Single object: the proto JSON object itself.
- Collection: `{"items": [...], "next_page_token": "..."}`; `page_size` is
  capped at 100, and an empty `next_page_token` means the end.
- Mutations return the updated object, or `{"ok": true}` for empty responses.
- JSON comes from `protojson`, not hand-built maps, so the wire shape matches
  the REST view.
- `structuredContent` is always an object. Text content is one short line;
  hosts render the structured value.
- Never inline file bytes. `files_get` returns metadata and a URL.

Errors are tool execution errors (`isError: true`) with a stable, actionable
message. The gate's `401`/`403` remain HTTP-level.

| `apierror.Reason()` | Tool message |
| --- | --- |
| `field_invalid` | `invalid <field>: <description>` |
| `not_found` / `route_not_found` | `<resource> <id> not found` |
| `already_exists` | `<resource> <id> already exists` |
| `permission_denied` | `permission denied: <reason>` |
| `rate_limited` / `resource_exhausted` | `rate limited; retry after <n>s` |
| `failed_precondition` | the precondition message |
| `unimplemented` | `<feature> is not configured` |
| `internal` | `internal error; request id <id>` |

The cause chain and any SQL text are logged, never returned.

## 7. Resources and prompts

P1 adds three resources, all read-only:

| URI | Content |
| --- | --- |
| `ech0://post/{id}` | One post, same JSON as `posts_get` |
| `ech0://tags` | Tag list with usage counts |
| `ech0://instance` | Public settings summary and server version |

Prompts are P2. A `draft-post` prompt and a `daily-digest` prompt are the only
candidates; both call the same tools and add no new authorization surface.

## 8. Transport hardening

- Body limit: 1 MiB before the SDK. Tool arguments never need more.
- Tool timeout: 10s via a receiving middleware; the request context is the
  outer bound.
- Origin: the existing `OriginCheck` stays. `Origin` absent (native hosts) is
  allowed; a cross-origin browser request is rejected. The SDK's localhost
  protection stays on.
- Rate limits: the global pre-auth limiter and the per-user handler limits
  both apply. No extra MCP counter in v1.
- Audit: one structured line per call with request id, user id, credential id,
  audience, tool, required scopes, duration, and outcome. Do not log
  arguments or results; they contain private post bodies.
- No token ever appears in a URL, a log line, or a tool result.

## 9. Rollout

P0 (one change, first shippable surface):

- SDK dependency, server construction, scope-keyed cache.
- Bearer/audience gate, 401 and 403 challenges, catalog lookup.
- Consent page (GET render, POST approve), `resource`, `iss`, PRM path,
  metadata scopes, conditional code consumption.
- Tools: posts (7), tags (3), comments (5), files (3), users (1), webhooks
  (1), instance (1).
- `GET /api/v1/mcp/manifest` (session-only) and an in-app connect page with
  copyable host snippets.

P1:

- Resources, elicitation confirmation for destructive tools, admin settings
  page (connect snippets, authorized clients, scope display), CORS.
- `invalid_client` 401, refresh narrowing, token naming and audit UI.

P2:

- Prompts, server card and `llms.txt`, DCR compatibility (disabled by
  default, rate-limited, capped, marked deprecated), revocation endpoint,
  long-tail read-only tools behind an admin toolset.

## 10. Invariants

1. Every `/mcp` request is authenticated by a bearer token; a cookie never
   authenticates it.
2. The token audience equals the canonical resource URI.
3. A tool is listed only when the actor holds every scope it requires.
4. A known-but-unpermitted `tools/call` is `403 insufficient_scope` before
   execution, never a tool result.
5. Tool handlers call the same service use case as REST; no parallel business
   logic and no direct repository access.
6. Visibility and ownership are decided by `internal/authz` policies, not by
   MCP filters.
7. Stateless: no request state survives except immutable cached servers.
8. No access token, refresh token, or private body appears in logs, URLs, or
   tool output.
9. Every tool result is either `structuredContent` or `isError`; a panic never
   crosses the boundary.
10. The catalog is the single source of names, scopes, and hints; the manifest,
    the filtered list, and the 403 scope set all derive from it.

## 11. Non-goals

- Full API parity, file upload, or admin settings writes.
- SSE subscriptions, server-initiated requests beyond elicitation, sampling.
- Multi-tenant MCP servers or per-client tool policies beyond token scopes.
- A second authorization server or token format.
- Dynamic client registration as the default path.

## 12. Implementation map

| Concern | Location |
| --- | --- |
| Module, routes, gate, manifest | `internal/server/mcp/mcp.go` |
| SDK server, cache, instructions, middleware | `internal/server/mcp/server.go` |
| Catalog: names, scopes, hints, input types | `internal/server/mcp/catalog.go` |
| Tool handlers | `internal/server/mcp/tools_*.go` |
| Proto JSON and error mapping | `internal/server/mcp/results.go` |
| OAuth fixes | `internal/server/auth/mcp_oauth.go`, `auth.go` |
| Scopes | `internal/authz/scope.go` |
| CIMD hardening | `internal/authn/cimd/cimd.go` |
| Invalid-bearer attempt flag | `internal/authn/resolver.go`, `internal/middleware/authenticate.go` |
| Tests | `internal/server/mcp/*_test.go`, `internal/server/auth/*_test.go` |

`internal/app/app.go` passes the MCP module the API handler, settings snapshot,
and logger; the router already mounts `mcp.New()`. The module must construct
its SDK handler in `Register`, not at package scope, so tests can use a
per-test router.

## 13. Verification

| Test | Assertion |
| --- | --- |
| Anonymous POST `/mcp` | `401`, `resource_metadata`, `scope` |
| Cookie session POST `/mcp` | `401`; cookie alone never authenticates |
| `aud=web` token | `401`; `aud=<issuer>/mcp` succeeds |
| Revoked token | `401`; `invalid_token` when the attempt flag lands |
| Read-only token `tools/list` | No write tool appears |
| Read-only token calls `posts_create` | `403 insufficient_scope`, scope names `echo:write` |
| Unknown tool | JSON-RPC `-32602`, not 403 |
| Cross-site top-level GET `/oauth/authorize` | `200` consent page, no `code` in the response |
| Consent POST without form token or Origin | `403`, no code |
| `resource` mismatch | `invalid_target`; missing is bound to the canonical URI |
| Authorization redirect | Contains `iss` equal to metadata `issuer` |
| PRM `/mcp` and root | Byte-identical documents |
| Code with wrong verifier | Not consumed; the correct verifier still succeeds |
| `page_size` 500 | Capped at 100; token round-trips |
| Rate-limited write | `isError` with retry seconds, no internal detail |
| Private post, public token | `NotFound`, not content |
| Protocol versions `2024-11-05` and `2026-07-28` | Both initialize and list tools |
| CIMD fetch to private IP, non-HTTPS, or redirect | Rejected; no cached negative entry |

Commands: `just check` for the repository gate; the HTTP matrix runs against
`httptest.NewServer(router)` with `mcp.NewClient` and
`mcp.StreamableClientTransport`. MCP Inspector is the manual check for CIMD
and DCR hosts.

## 14. Standards

| Area | Standard |
| --- | --- |
| MCP authorization | `2026-07-28` basic/authorization |
| OAuth 2.1 | `draft-ietf-oauth-v2-1` |
| Bearer token | RFC 6750 |
| PKCE | RFC 7636 |
| Protected resource metadata | RFC 9728 |
| Authorization server metadata | RFC 8414 |
| Resource indicators | RFC 8707 |
| Authorization response `iss` | RFC 9207 |
| Client ID Metadata Document | `draft-ietf-oauth-client-id-metadata-document` |
| Dynamic client registration | RFC 7591 (compatibility only) |
| Native apps | RFC 8252 |
| OAuth security BCP | RFC 9700 / BCP 240 |
