# API Mux and Handler Contract

Status: draft
Scope: how RPC handlers return values, how one mux turns them into HTTP, and who owns each path prefix.
Out of scope: file byte transfer (`file-server-mux.md`), error shapes and codes (`errors.md`).

## 1. Shape

One process, two HTTP surfaces, one router tree:

| Prefix | Owner | Implementation |
|---|---|---|
| `/api/` | gRPC-gateway | `proto/gen/api/*.pb.gw.go` via `RegisterXServiceHandlerServer` |
| `/files/` | file mux | hand-written `http.Handler` (`file-server-mux.md`) |

```go
mux := runtime.NewServeMux(
	runtime.WithMarshalerOption(runtime.MIMEWildcard, &runtime.JSONPb{
		MarshalOptions:   protojson.MarshalOptions{EmitDefaultValues: true},
		UnmarshalOptions: protojson.UnmarshalOptions{DiscardUnknown: true},
	}),
	runtime.WithErrorHandler(apierror.ErrorHandler),
	runtime.WithRoutingErrorHandler(apierror.RoutingErrorHandler),
	runtime.WithMiddlewares(auth.Middleware),
)

if err := apipb.RegisterEchoServiceHandlerServer(ctx, mux, h); err != nil { ... }
if err := apipb.RegisterUserServiceHandlerServer(ctx, mux, h); err != nil { ... }
if err := apipb.RegisterFileServiceHandlerServer(ctx, mux, h); err != nil { ... }

root := http.NewServeMux()
root.Handle("/api/", mux)
root.Handle("/files/", fileMux)
```

`RegisterXServiceHandlerServer` is used because the handler is in-process. `RegisterXServiceHandlerFromEndpoint` would make the process dial itself and adds a hop; it MUST NOT be used.

## 2. One owner per prefix

`root` dispatches on the leading segment, so a path can have exactly one owner.

- RPC annotations MUST start with `/api/v1/`. Anything else is unreachable in the tree above.
- `/files/` belongs to the file mux. No RPC annotation may live there.
- All RPC annotations are rooted under `/api/v1/`. Collections are lowercase and used consistently: the timeline collection stays singular (`/api/v1/echo`), so every member path is `/api/v1/echo/{id}`. Non-CRUD actions are custom methods suffixed with `:` and camelCase: `/api/v1/echo:query`, `/api/v1/echo:random`, `/api/v1/files/{id}:commit`, `/api/v1/users/{id}:transferOwnership`. Sub-resources come before the action: `/api/v1/echo/{id}/reactions/{emoji}`, `/api/v1/users/{id}/status`, `/api/v1/users/{id}/role`. The calling principal is `/api/v1/users/me`.
- There is no hot or on-this-day endpoint: most-reacted is `/api/v1/echo:query` with `sort_by: reactions`, and a calendar-day view would be `date_from`/`date_to` over the same query. One list RPC, one set of paging rules.

`root.Handle("/api/", mux)` also means the gateway MUST NOT be the fallback handler. A fallback would swallow `/files/` 404s and turn every unknown path into a gateway routing error.

## 3. Handler signature

```go
func (h *APIHandler) GetEcho(ctx context.Context, req *apipb.GetEchoRequest) (*apipb.GetEchoResponse, error)
```

Rules:

- `(nil, nil)` MUST NOT be returned. Every non-error return carries a message.
- The handler is a translator: request → service call → entity → proto. No business rules, no policy, no storage access.
- The handler MUST NOT set HTTP status codes, headers, or bodies. It only returns a message or an error.
- The handler MUST NOT wrap or rewrite errors. Whatever the service returns is rendered as-is by `apierror.ErrorHandler`.
- The handler MUST NOT read the principal itself when the service needs it; the principal travels in `context` and the service decides policy.
- Request-shape checks stay in the handler (`req.GetId() == ""` → `apierror.InvalidField("id", "required")`). Semantic checks belong to the service.

The same method serves gRPC and HTTP, so it MUST NOT depend on transport details (no `*http.Request` access, no query-string parsing beyond what the gateway already did).

## 4. Return mapping

| Handler returns | HTTP | Body |
|---|---|---|
| `(msg, nil)` | 200 | `msg` as JSON, camelCase |
| `(*apipb.Empty, nil)` | 200 | `{}` |
| `(nil, *apierror.Error)` | from `code` (see `errors.md`) | `google.rpc.Status` |
| `(nil, other error)` | 500 | `INTERNAL`, message scrubbed |
| nothing (`panic`) | 500 | recovered by middleware, logged with stack |

Consequences of the marshaller:

- `EmitDefaultValues: true` → zero values are present (`"nextCursor": ""`, `"tags": []`). Clients get a stable shape and never `undefined`.
- `DiscardUnknown: true` → unknown request fields are ignored, which keeps additive server changes non-breaking.
- No envelope, no `data` wrapper, no per-route status field. `google.protobuf.Empty` is the only "no content" representation; HTTP 204 is not used.

## 5. Middleware order

```
recover → request-id → access-log → auth → mux
```

- `recover` converts panics into `INTERNAL` and leaves one log line with the stack.
- `auth` sets the principal on `context` and returns `apierror.Unauthenticated(...)`; it MUST NOT redirect or write a non-Status body.
- `runtime.WithMiddlewares` applies only inside the gateway. The file mux chains the same middleware slice explicitly, so no surface is unprotected.
- CORS, gzip, and body limits sit outside `root` if needed; they MUST NOT write error bodies.

## 6. Verification

- One `httptest` per surface against the real `root`, asserting status, `Content-Type: application/json`, and exact body bytes.
- A test that every registered RPC path starts with `/api/v1/` — compare `proto/openapi/openapi.yaml` paths with the prefix list.
- A test that `POST /api/v1/echo` (wrong verb) returns 405 with a `Status` body, not the gateway's default text.
