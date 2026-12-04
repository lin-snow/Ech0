# Authentication and Authorization

How a request becomes an identity, and how an identity becomes a permission.
Status: implemented. Core password/session/token auth, passkeys, device flow,
OIDC login, and the MCP OAuth server live in `internal/authz`, `internal/authn`,
`internal/service`, `internal/repository`, and `internal/server/auth`. OIDC
`id_token` verification and OAuth 2.1 refresh-token rotation are implemented.
RFC 9068 JWT access tokens remain an optional profile for external resource
servers and are not enabled for the browser.

## 1. Shape

One credential per request. One resolver turns it into an `authn.Identity`;
the middleware derives an `authz.Actor` from it. Two questions, asked in this
order:

1. **Admission** — may this principal perform this use case at all?
2. **Decision** — may it perform it on this object?

```
cookie / bearer
      │
      ▼
Authenticate ──► Identity{user, kind, method, role, status, audience}
      │
      ▼
NewActor ──► Actor{Identity, effective scopes}
      │
      ▼
use case ──► Authorize(action, object) ──► 401 / 403 / 404
      │
      ▼
execute
```

Rules:

1. Authentication lives at the HTTP edge. Authorization lives in the service
   use case, not in a route table.
2. Missing credential is anonymous. A presented but invalid credential is
   discarded (and its cookie cleared) and continues anonymous; a storage or
   infrastructure failure is 503, never a silent 401. Protected use cases then
   return 401; public use cases ignore the absence of an identity.
3. No credential, code, or device flow lives only in process memory.
4. No self-issued JWT is used for sessions or API tokens, and the browser uses
   one session credential rather than an access/refresh pair. The only JWT
   verified is an inbound OIDC `id_token`. RFC 9068 access tokens are optional,
   short-lived, and never used by the browser.

## 1.1 First owner and account limits

The first successful registration creates the owner. `ECH0_AUTH_MAX_USERS`
(0 = unlimited) bounds total accounts and is read once at process start.

Public `POST /api/v1/auth/register` and `/login` are rate-limited per client IP
and, for login, per username. See `rate-limit.md` for the policy, client
identity, and refund rules. Password hashing also has a bounded concurrency
gate, so a burst of unauthenticated requests cannot allocate unbounded argon2
memory.

## 2. Scope and Action are separate sets

They answer different questions and have different lifetimes. Do not merge
them.

| | `Scope` | `Action` |
| --- | --- | --- |
| Answers | what a credential is trusted with | what this call is trying to do |
| Audience | public: OAuth `scope`, token UI, consent | internal: service code |
| Stored | on the credential row | never stored, never on the wire |
| Granularity | coarse, stable | one per use case, may be parameterized |
| Cardinality | one scope covers many actions | one action may need several scopes |

Why not one vocabulary:

- A new use case must not change the public grant surface or invalidate
  existing tokens.
- An action can need more than one scope: `echo:private` is a modifier, and
  settings scopes are per group.
- If merged, either the grant surface becomes implementation-shaped, or
  admission re-derives actions from coarse scopes. The mapping comes back,
  implicit and unverified.

The old design had two unrelated string lists and `MinimumRole` to bridge them.
The problem was not the two concepts; it was the undeclared relation. Here the
relation is carried by the action value:

```go
type Scope string

// Access is the credential level an action requires.
type Access uint8

const (
    AccessAuthenticated Access = iota // default: any credential
    AccessPublic                      // anonymous is allowed
    AccessSession                     // interactive session only
)

// Action is one authorization unit. Scopes gate admission; policy gates the
// record. Access is a property of the action, not a separate type.
type Action struct {
    name   string
    scopes []Scope
    access Access
    policy func(Actor, Resource) error
}

func (a Action) Scopes() []Scope { return a.scopes }

var (
    EchoCreate   = Action{name: "echo.create", scopes: []Scope{ScopeEchoWrite}}
    EchoRead     = Action{name: "echo.read", access: AccessPublic, policy: allowEchoRead}
    EchoDelete   = Action{name: "echo.delete", scopes: []Scope{ScopeEchoWrite}, policy: allowEchoDelete}
    UserUpdate   = Action{name: "user.update", scopes: []Scope{ScopeUserWrite}}
    CredentialList = Action{name: "credential.list", access: AccessSession}
    CredentialCreate = Action{name: "credential.create", access: AccessSession}
    CredentialRevokeOthers = Action{name: "credential.revoke_others", access: AccessSession}
    SessionRead = Action{name: "session.read"}
    SessionRevoke = Action{name: "session.revoke", access: AccessSession}
    OAuthConsent = Action{name: "oauth.consent", access: AccessSession}
    DeviceApprove = Action{name: "device.approve", access: AccessSession}
)

func SettingUpdate(group string) Action {
    return Action{name: "setting.update", scopes: []Scope{Scope("setting."+group+":write")}}
}
```

An action carries its name, required scopes, access level, and optional record
rule. There is no global action-to-scope map, so an action cannot exist without
its grant requirement. `AccessSession` cannot be granted to a token;
`AccessPublic` is explicit on public reads.

### Scope vocabulary

```
echo:read   echo:write   echo:private   echo:manage
file:read   file:write   file:manage
user:read   user:write   user:manage  user:transfer
setting.<group>:read     setting.<group>:write
```

- `<group>` is a key in the settings registry (`resources/docs/dev/settings.md`);
  there is no `setting:*` wildcard.
- `echo:private` is a modifier checked by the action policy, not a baseline admission
  scope. It admits `protected` echoes and the caller's own `private` echoes; it
  never admits another user's `private` echo.
- `echo:manage` admits moderation of public and protected echoes, meaning delete
  or hide. It does not allow rewriting another author's content. It is a
  policy modifier; admission still requires `echo:write`.
- `file:manage` is likewise a policy modifier for metadata and deletion;
  admission still requires `file:write`.
- Scope strings are the OAuth `scope` values and the checkboxes in the token UI.
  Action names never appear on the wire.

Role to scope is one pure function, `ScopesForRole`:

| Role | Initial policy |
| --- | --- |
| owner | every scope |
| admin | every scope except `user:transfer` |
| member | `echo:read`, `echo:write`, `echo:private`, `file:read`, `file:write`, `user:write` |

The table is policy, not architecture; it changes in one function.

### Admit and Authorize

```go
func Admit(actor Actor, a Action) error
func Authorize(actor Actor, a Action, r Resource) error
func Require(ctx context.Context, a Action) (Actor, error)
```

- `Admit` requires authentication for `AccessAuthenticated` (the zero value),
  permits anonymous callers for `AccessPublic`, and rejects a token for
  `AccessSession`. It then requires every scope in `a.scopes`. An empty scope
  list means "no additional grant". Public reads use `AccessPublic` and carry
  no scopes.
- `Authorize` runs the admission check and then the action's policy, if any.
  Create/no-record actions pass a zero `Resource`; record actions pass the
  loaded row. Do not repeat admission in the service.
- Record actions call `Admit` before loading the row, then `Authorize` with
  the loaded resource. This keeps a missing row from becoming a 404 oracle for
  a caller that could not manage the resource in the first place.
- `Require` is the handler-edge form that reads the actor from context and
  returns `ErrUnauthenticated`/`ErrDenied` as sentinel errors.
- Capability denial is 403 `PERMISSION_DENIED`. Denial on an object the actor
  may not know exists is 404, to avoid enumeration.
- The service is the policy enforcement point. Handlers read the actor from
  context and pass it explicitly; the generated gRPC handler is a thin adapter
  and has no path around the service.

```go
func (s *EchoService) Delete(ctx context.Context, actor authz.Actor, id entity.EchoID) error {
    e, err := s.repo.Get(ctx, id)
    if err != nil {
        return err
    }
    if err := authz.Authorize(actor, authz.EchoDelete, authz.EchoResource(e)); err != nil {
        return err
    }
    return s.repo.Delete(ctx, id)
}
```

`Authorize` rules, initially:

| Action | Rule |
| --- | --- |
| echo read | `public`: anyone; `protected`: `echo:private`; `private`: author and `echo:private` |
| echo update | author only |
| echo delete | author, or `echo:manage` for a public or protected echo |
| file read | `public`: anyone; `protected`: authenticated; `private`: uploader only |
| file update / delete | uploader, or `file:manage` for metadata and deletion |
| user role update | actor rank > target rank; owner is immutable |
| transfer ownership | actor is owner; target is an active admin or member |
| setting update | scope only; no object rule |

The code now uses `public`, `protected`, and `private`. `file:manage` does not
bypass `private` visibility for bytes; it covers metadata and deletion.
`files.uploader_id` exists and is nullable only for legacy rows.

> `visibility.md` is implemented: File bytes resolve one `file_owners` row.
> An Echo attachment authorizes `EchoRead`; an unbound upload authorizes its
> uploader; avatar/logo bytes are public.

## 3. Identity and credentials

```go
type Identity struct {
    UserID       entity.UserID
    Kind         Kind // session | token
    Method       string
    Role         entity.UserRole
    Status       entity.UserStatus
    Audience     string
    CredentialID entity.CredentialID
    TokenScopes  []string
}

type Actor struct {
    Identity Identity
    Scopes   ScopeSet
}
```

`Identity{}` is anonymous. `Actor{}` is anonymous. `authn` never imports
`authz`; `authz.NewActor` is the only place live role scopes and token scopes
are combined. The HTTP middleware stores an `Actor`; services never read it
back from context.

One table:

```sql
CREATE TABLE credentials (
    id           TEXT PRIMARY KEY,
    user_id      TEXT NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    kind         TEXT NOT NULL CHECK (kind IN ('session', 'token')),
    secret_hash  BLOB NOT NULL UNIQUE,
    name         TEXT NOT NULL DEFAULT '',
    scopes       TEXT NOT NULL DEFAULT '[]',
    audience     TEXT NOT NULL DEFAULT '',
    created_at   INTEGER NOT NULL,
    updated_at   INTEGER NOT NULL,
    expires_at   INTEGER NOT NULL,
    revoked_at   INTEGER,
    last_used_at INTEGER
);

CREATE INDEX credentials_user ON credentials(user_id, kind);
CREATE INDEX credentials_expiry ON credentials(expires_at);
```

- Secrets are 32 random bytes, base64url. Prefixes `ech0_sess_` and `ech0_pat_`
  exist for operators and secret scanners only; the resolver picks the row from
  the transport and `kind`, never from the prefix.
- `secret_hash = SHA-256(secret)`. A 256-bit random secret needs no password
  KDF.
- Sessions: `scopes` empty, derived from the live role; 30-day absolute expiry.
  No sliding renewal and no per-request write.
- Tokens: scopes, audience, and a required expiry (maximum 365 days). The
  plaintext is shown once and never stored.
- Revocation is `revoked_at`; revoking every credential for a user is one
  UPDATE. `last_used_at` is a sampled write: the resolver updates it at most
  once per five minutes, so ordinary traffic does not write on every request.
- Expired credentials are deleted by the `credentials.expire` scheduler task
  once a day; revoked rows remain until their original expiry for audit.
- `DELETE /api/v1/auth/credentials` revokes every other session for the
  caller; API tokens stay valid. `DELETE /api/v1/auth/credentials/{id}` revokes
  one credential. A password change still revokes every credential and issues
  one new session.

### Session cookie

```
ech0_session=<secret>
HttpOnly; SameSite=Lax; Path=/; Secure when the request is HTTPS
Max-Age=2592000
```

- No `Domain`. `__Host-` is better when TLS is guaranteed; ech0 self-hosts on
  plain HTTP LANs, so the name is fixed and `Secure` is adaptive (`r.TLS` or a
  trusted `X-Forwarded-Proto`).
- Login sets it. Logout deletes the row and clears it.
- CSRF uses both `SameSite=Lax` and an `Origin` check on unsafe methods. If
  `Origin` is present it must match the configured public origin, falling back
  to `Host`; its absence is allowed for non-browser clients.
- An invalid session cookie is cleared on the response while the request
  continues as anonymous.

### Why not access + refresh

The pair solves a problem this design does not have: a short-lived bearer
token that JavaScript must hold, plus a long-lived refresh token that
JavaScript must not.

- The browser holds no bearer token. The session cookie is `HttpOnly` and sent
  by the browser; there is no JS-readable access token to keep short-lived.
- A refresh token exists because a JWT cannot be revoked. The session is
  already a row read on every request; the refresh row would describe the same
  session a second time.
- Rotation introduces a race: two tabs refresh together, one wins, the loser is
  treated as replay and the user is logged out. One row has no such race.
- A stolen cookie and a stolen refresh token have the same value to an
  attacker; the short access token in between does not reduce the damage.
- Sliding expiry, if wanted, is one `UPDATE` of `expires_at`, not a new token.
  A fixed 30 days is chosen instead, so expiry is predictable.

API tokens follow the same logic: a PAT is a revocable row with an explicit
expiry, not a JWT that needs refreshing. The one place a short-lived bearer
credential remains is the MCP OAuth access token handed to a third-party
client; it expires and requires re-consent. That client gets an opaque,
rotating refresh token; the browser session still has none.

OAuth 2.1 refresh tokens are a different thing: they belong to the
authorization server and third-party clients, not to the browser session. They
are opaque rows, single-use, and rotate; the browser session is still one
cookie with no refresh token. The cost is explicit: after 30 days the browser session
ends and the user signs in again.

### Bearer

```
Authorization: Bearer ech0_pat_<secret>
```

Only `kind = token` rows authenticate this way. A session secret sent as a
bearer is rejected by the kind check.

## 4. Resolution

One middleware, before every handler:

```go
func Authenticate(repo *repository.Credentials, next http.Handler) http.Handler
```

- No cookie and no `Authorization` means anonymous, with no database read.
- Bearer wins over cookie when both are present.
- One indexed query joins `users` for role and status.
- Invalid, expired, revoked, or disabled is discarded and continues as
  anonymous; a stale cookie is cleared and must not break public reads. A
  database/transport failure returns 503 instead of masquerading as 401.
- `Authorize` turns anonymous or a missing scope into 401/403; public use
  cases proceed without an actor.
- Session scopes are `ScopesForRole(user.Role)`, evaluated per request.
- Token scopes are stored scopes intersected with `ScopesForRole(user.Role)`. A
  role demotion takes effect on the next request, before any revocation sweep.
- No cache in v1. The lookup is one indexed point query (tens of microseconds
  on local SQLite), not a scan. The single-connection pool is the concurrency
  limit, not the lookup; measure before adding a cache. If one is needed, cache
  hash to principal for 30 seconds and invalidate on revoke.

Public reads call `Authorize` with a public read action and never fail on
anonymous. Private-only reads call `Authorize` with the loaded resource.
Authentication is always attempted; only authorization decides whether
identity is required. Collections use `Admit` plus a repository visibility
filter, not a per-row `Authorize`.

## 5. Authentication methods

Every method ends at one issuer:

```go
func (s *AuthService) IssueSession(ctx context.Context, userID entity.UserID) (AuthResult, error)
```

- Password: Argon2id, rehash on parameter change, rate limit per IP and
  username.
- Passkey: WebAuthn assertion to a user ID, then `IssueSession`.
- OAuth2: verify state, exchange the code, read UserInfo, resolve
  `auth_identities`, then `IssueSession` and 302.
- OIDC: the same code flow, plus `nonce` in the authorization request and
  `id_token` verification against the issuer/JWKS. Verify signature, `iss`,
  `aud`/`azp`, `exp`, `iat`, and `nonce`; use `sub` as the identity and
  `email`/`preferred_username` as profile hints. The callback sets the cookie
  directly; there is no code-exchange endpoint.
- Device flow: durable code rows with TTL, approved in a session.
- MCP OAuth: authorization code with PKCE, then a `kind = token` row with
  `audience = mcp`. Access tokens last one hour; opaque refresh tokens last 30
  days and rotate on every use. Reuse of a rotated token revokes its family.
  Clients are identified only by a Client ID Metadata Document: `client_id` is
  an HTTPS URL whose document supplies the client name, redirect URIs, grants,
  and token endpoint auth method. There is no dynamic-registration endpoint.
- A token never creates another token: credential creation is session-only.

OAuth redirects, callbacks, and device approval are raw HTTP under
`internal/server/auth` because they return 302 or HTML. Login, logout, and
credential JSON are an `AuthService` proto mounted with the other gateway
services.

`auth_identities(provider, subject, user_id)` is unique on
`(provider, subject)`. Linking an identity requires an existing session; an
unlinked callback may create a user only while registration is open.

The first registered user becomes owner. Later registrations are members while
`allow_register` is true.

### Account changes

| Event | Effect |
| --- | --- |
| Logout | revoke the current credential, clear the cookie |
| Revoke other sessions | revoke every other `kind=session` row; API tokens stay valid |
| Password change | revoke all credentials, issue a new session |
| Role change | next request intersects token scopes; revoke all tokens |
| Disable | resolver rejects; revoke all credentials |
| Delete | cascade deletes credentials and identities |

## 6. Transport wiring

- `internal/middleware` gains `Authenticate` and `OriginCheck`.
- `internal/server/router.go` adds them inside `Recover`:
  `RequestID → AccessLog → Recover → OriginCheck → Authenticate`.
- `internal/server/auth` owns OAuth redirect/callback and device approval
  routes. It is no longer an empty module.
- `internal/handler` stays a generated adapter. `internal/authz` defines
  `Admit` and `Authorize`; handlers pass the actor and `internal/service`
  calls them at each use case.
- Files: browser `<img>` uses the session cookie. `?token=` is not supported;
  private files call `Authorize` in the file use case.

## 7. Invariants

1. Every credential is a durable row; a restart cannot resurrect a revoked one.
2. A presented invalid credential never yields an authenticated principal.
3. Credential kind comes from the transport, never from token content.
4. Session scopes are live; token scopes are intersected with the live role.
5. Every `Action` carries its scope list; no scoped action is a bare string.
6. Every scope is declared and referenced by at least one action or rule.
7. Access-token plaintext is never stored or logged; it is shown once.
8. Only an OIDC `id_token` is verified as a JWT; ech0 issues no self-signed JWT.
   If RFC 9068 access tokens are enabled, they are short-lived and validated by
   JWKS, never by the browser session path.
9. Every RPC outside the declared public set rejects anonymous callers; a test
   enforces the set.
10. An unsafe request with an `Origin` rejects a cross-origin value; cookies
    are `SameSite=Lax`.
11. No auth code, device flow, or revocation lives only in memory.
12. Session-only actions use `AccessSession`; a token cannot reach them.
13. OIDC verifies signature, issuer, audience, expiry, and nonce before an
    `auth_identities` row is read or created.
14. Refresh tokens are opaque, single-use, and bound to one client; presenting
    a rotated token revokes the whole family.

The public set is one table: `AuthService.Register` (while registration is open),
`AuthService.Login`, passkey login begin/finish, OAuth start/callback, device
start/poll, MCP discovery/authorize/token/register, `GetPublicSettings`, public
echo reads, public file listings and downloads, `/healthz`, and the login/OAuth
entry points.

## 8. Non-goals

- Multi-tenant identities, service-to-service auth, distributed sessions.
- Self-issued JWTs for browser sessions, browser access/refresh pairs, and
  sliding sessions.
- RFC 9068 JWT access tokens unless an external resource server requires them.
- Per-object ACLs beyond ownership, visibility, and role rank.
- SSO/SAML, SCIM, email-based password reset.

## 9. Implementation map

| Concern | Location |
| --- | --- |
| Scopes, actions, `Admit`, `Authorize` | `internal/authz` |
| Secrets, cookies, passwords, resolver, issuer | `internal/authn` |
| Credentials, passwords, identities, passkeys, flows | `internal/repository` |
| Password/session/token, passkey, device, OIDC, MCP OAuth | `internal/service` |
| JSON auth, passkey, device, OAuth, MCP OAuth routes | `internal/server/auth` |
| Resolve and Origin check | `internal/middleware` |
| Schema | `0003_identity.sql`, `0005_auth_flows.sql` |

The JSON service is `AuthService` plus `PasskeyService` and `DeviceService`
under `/api/v1/auth`; OAuth login is `/api/v1/auth/oauth/{provider}:start|callback`;
MCP discovery is `/.well-known/oauth-authorization-server`; the authorize and
token endpoints are under `/oauth`. The metadata document sets
`client_id_metadata_document_supported: true`.

## 10. Standards

The design follows the OAuth 2.0 Security BCP and the OIDC core profiles. OAuth
2.1 is still an Internet-Draft; the deployed behaviour is the subset merged
from the RFCs below.

| Area | Standard |
| --- | --- |
| OAuth 2.1 target | `draft-ietf-oauth-v2-1` |
| Authorization code | RFC 6749 |
| Bearer token | RFC 6750 |
| PKCE, S256 only | RFC 7636 |
| OAuth 2.0 Security BCP | RFC 9700 / BCP 240 |
| Authorization-server metadata | RFC 8414 |
| Protected-resource metadata | RFC 9728 |
| Resource indicators / audience | RFC 8707 |
| Client ID Metadata Document | `draft-ietf-oauth-client-id-metadata-document` |
| Token revocation | RFC 7009 |
| Token introspection | RFC 7662 |
| Device authorization | RFC 8628 |
| Authorization response `iss` | RFC 9207 |
| Native apps | RFC 8252 |
| OIDC Core | OpenID Connect Core 1.0 |
| OIDC Discovery | OpenID Connect Discovery 1.0 |
| JWT | RFC 7519 |
| JWS | RFC 7515 |
| JWK / JWKS | RFC 7517 |
| JWT security | RFC 8725 |
| JWT access-token profile (optional) | RFC 9068 |
| Cookie | RFC 6265bis (draft) |
| Password hashing | RFC 9106 (Argon2id) |
| WebAuthn | W3C WebAuthn Level 2/3 |

Rules:

- Authorization Code only; Implicit and Password grants are not offered.
- PKCE is mandatory and `S256` only.
- Redirect URIs match exactly; no wildcard.
- Public clients have no usable secret; refresh tokens rotate and reuse revokes
  the family.
- Access tokens are audience-bound; a token for `/mcp` is not accepted for
  another resource.
- `id_token` is an identity assertion, never an API credential.
- Tokens never travel in a query string.
- JWT algorithms are asymmetric and fixed by the verifier; `none` and shared
  HS256 secrets are rejected. The JWT library is never a generic
  `internal/util/jwt` wrapper.
