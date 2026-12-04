# Error Contract

Status: draft
Scope: the wire error format, the code and reason taxonomy, which layer owns which error, and the single rendering path shared by both HTTP surfaces.
Out of scope: driver-level error classification beyond the repository boundary (`db`, `storage` internals).

## 1. Wire format

Every non-2xx body is a `google.rpc.Status`:

```json
{
  "code": 5,
  "message": "echo not found",
  "details": [{
    "@type": "type.googleapis.com/google.rpc.ErrorInfo",
    "reason": "ECHO_NOT_FOUND",
    "domain": "ech0.api",
    "metadata": {"resource_type": "echo", "resource_id": "6f1c..."}
  }]
}
```

- `code` is the numeric gRPC code. Field names are camelCase. Success responses are never wrapped.
- `message` is one sentence for an end user: no stack, no driver text, no paths, no SQL.
- `details` is omitted when empty. Details use the standard Google types (`google.rpc.ErrorInfo`, `BadRequest`, `PreconditionFailure`, `RetryInfo`) — see `errordetails.proto`. Custom `@type`s are added only when those cannot express the case.
- Non-2xx also carries `Cache-Control: no-store`; `401` carries `WWW-Authenticate: Bearer realm="ech0"`; `429` carries `Retry-After` when `RetryInfo` is present.

Rejected alternatives:

| Option | Why not |
|---|---|
| `{"error":{"code":"not_found","message":...}}` | String code duplicates the taxonomy; clients must map strings to a second set of constants. |
| RFC 9457 `application/problem+json` | New media type, breaks gateway output and every generated client for zero gain. |
| `200` + `{"success":false,"code":...}` | Breaks HTTP semantics: proxies, caches, retries, and observability all key on status. |

Why `Status`: the gateway renders it natively; `*apierror.Error` implements `GRPCStatus()`, so one value is correct over gRPC and HTTP with no translation table; `google.rpc.ErrorInfo` is the standard machine-readable slot.

## 2. Layer ownership

| Layer | Returns | Example | May import `apierror` |
|---|---|---|---|
| `internal/storage`, `internal/db` | driver error, untouched | `sql.ErrNoRows`, `fs.ErrNotExist` | no |
| `internal/repository` | sentinel + wrapped driver error | `fmt.Errorf("get echo %s: %w", id, entity.ErrNotFound)` | no |
| `internal/service` public methods | `*apierror.Error` | `apierror.NotFound("echo", id)` | yes |
| `internal/service` private helpers | sentinel, `errors.Is`-able | `entity.ErrNotFound` | yes, but only for API-level outcomes |
| `internal/handler` | `return nil, err` unchanged; request-shape errors built in place | `apierror.InvalidField("id", "required")` | yes, for request shape only |
| auth / rate-limit / authz middleware | `*apierror.Error` | `apierror.Unauthenticated("missing token")` | yes |

Sentinels live in `internal/entity` — both repository and service import it, so no cycle:

```go
// internal/entity/errors.go
var (
	ErrNotFound  = errors.New("resource not found")
	ErrDuplicate = errors.New("duplicate resource")
	ErrInUse     = errors.New("resource in use")
)
```

Repository translates at its own boundary, where the driver's error code is still visible:

```go
func (r *echoRepository) Get(ctx context.Context, id uuid.UUID) (*entity.Echo, error) {
	row, err := r.q.GetEcho(ctx, id)
	switch {
	case errors.Is(err, sql.ErrNoRows):
		return nil, fmt.Errorf("get echo %s: %w", id, entity.ErrNotFound)
	case err != nil:
		return nil, fmt.Errorf("get echo %s: %w", id, err)
	}
	return toEntity(row), nil
}
```

Service converts once, at the public boundary:

```go
e, err := s.repo.Get(ctx, id)
switch {
case errors.Is(err, entity.ErrNotFound):
	return nil, apierror.NotFound("echo", id)
case err != nil:
	return nil, apierror.Internal(err) // public message is scrubbed, cause is logged
}
```

Rules:

- Repository MUST NOT choose a status or code. It cannot see permissions, so it cannot tell `NOT_FOUND` from `PERMISSION_DENIED`.
- `errors.New` per call site is forbidden in repository: the value is not comparable, so callers can only string-match.
- Service MUST NOT return raw driver errors upward. Anything unrecognized becomes `Internal`.
- Handler MUST NOT translate service errors. It may build request-shape errors (`InvalidField`, `InvalidArgument`); the rendering path is transport-level, not per-method.

## 3. Taxonomy

| Code | HTTP | Reason | Detail |
|---|---|---|---|
| `INVALID_ARGUMENT` | 400 | `FIELD_INVALID` | `BadRequest.FieldViolation{field, description}` |
| `UNAUTHENTICATED` | 401 | `UNAUTHENTICATED` | — |
| `PERMISSION_DENIED` | 403 | `PERMISSION_DENIED` | `ErrorInfo{reason}` |
| `NOT_FOUND` | 404 | `<RESOURCE>_NOT_FOUND` | `ErrorInfo{resource_type, resource_id}` |
| `ALREADY_EXISTS` | 409 | `<RESOURCE>_ALREADY_EXISTS` | `ErrorInfo{resource_type, resource_id}` |
| `ABORTED` | 409 | `FILE_IN_USE`, `CONFLICT` | `PreconditionFailure` |
| `RESOURCE_EXHAUSTED` | 429 | `RATE_LIMITED`, `QUOTA_EXCEEDED` | `RetryInfo` |
| `FAILED_PRECONDITION` | 400 | `PRECONDITION_FAILED` | `PreconditionFailure` |
| `UNIMPLEMENTED` | 501 | `UNIMPLEMENTED` | — |
| `INTERNAL` | 500 | `INTERNAL` | none, message scrubbed |
| `UNAVAILABLE` | 503 | `UNAVAILABLE` | `RetryInfo` |

HTTP codes come from `runtime.HTTPStatusFromCode`. `FAILED_PRECONDITION` maps to 400 by gateway design (not 412); a file route that needs a specific status uses `WithHTTPStatus` instead of inventing a second body format.

## 4. Package `internal/apierror`

Flat package, not `pkg/`, not nested under `server/`. Files: `apierror.go`, `reasons.go`, `handler.go`, plus tests.

```go
package apierror

type Reason string // machine-readable, SCREAMING_SNAKE, stable forever

const (
	ReasonFieldInvalid        Reason = "FIELD_INVALID"
	ReasonUnauthenticated     Reason = "UNAUTHENTICATED"
	ReasonPermissionDenied    Reason = "PERMISSION_DENIED"
	ReasonEchoNotFound        Reason = "ECHO_NOT_FOUND"
	ReasonFileNotFound        Reason = "FILE_NOT_FOUND"
	ReasonFileInUse           Reason = "FILE_IN_USE"
	ReasonRateLimited         Reason = "RATE_LIMITED"
	ReasonPreconditionFailed  Reason = "PRECONDITION_FAILED"
	ReasonInternal            Reason = "INTERNAL"
	ReasonUnavailable         Reason = "UNAVAILABLE"
)

type Error struct {
	st         *status.Status // built once; carries message + details
	reason     Reason
	httpStatus int // 0 → runtime.HTTPStatusFromCode
	cause      error
}

func (e *Error) Error() string
func (e *Error) GRPCStatus() *status.Status
func (e *Error) Unwrap() error
func (e *Error) Reason() Reason
func (e *Error) HTTPStatus() int
func (e *Error) WithHTTPStatus(status int) *Error
func (e *Error) WithRetryAfter(d time.Duration) *Error
```

Constructors (each attaches `ErrorInfo{reason, domain: "ech0.api"}`):

```go
func New(code codes.Code, reason Reason, msg string) *Error
func InvalidField(field, description string) *Error
func Unauthenticated(msg string) *Error
func PermissionDenied(reason Reason, msg string) *Error
func NotFound(resource, id string) *Error       // reason = <RESOURCE>_NOT_FOUND
func AlreadyExists(resource, id string) *Error
func Aborted(reason Reason, msg string) *Error
func ResourceExhausted(reason Reason, d time.Duration) *Error
func FailedPrecondition(reason Reason, msg string) *Error
func Unimplemented(msg string) *Error
func Internal(cause error) *Error               // msg = "internal error", cause kept for logs
```

`Reason` is a Go string constant, never a proto enum on the wire: `protojson` rejects unknown enum names, so a server that adds one would make old clients drop the field.

## 5. Rendering — one body, two entry points

`handler.go` owns every write:

```go
// Gateway entry point.
func ErrorHandler(ctx context.Context, mux *runtime.ServeMux, m runtime.Marshaler,
	w http.ResponseWriter, r *http.Request, err error)

// Gateway verb mismatch (405).
func RoutingErrorHandler(ctx context.Context, mux *runtime.ServeMux, m runtime.Marshaler,
	w http.ResponseWriter, r *http.Request, httpStatus int)

// Hand-written routes: file mux, health, anything outside the gateway.
func Write(w http.ResponseWriter, r *http.Request, err error)
```

All three normalize to one unexported `write(w, r, st *status.Status, httpStatus int)`:

1. `*apierror.Error` → its `GRPCStatus()`; `*runtime.HTTPStatusError` → inner status + override; anything else → `Internal` plus one log record.
2. `context.Canceled` (client gone) → return without writing.
3. Status source: `e.HTTPStatus()` if set, else `runtime.HTTPStatusFromCode(code)`.
4. Marshal with `protojson.MarshalOptions{}` (no defaults: empty `details` stays absent).
5. Write `Content-Type: application/json`, `Cache-Control: no-store`, `Retry-After` from `RetryInfo`, `WWW-Authenticate` on 401 if unset, delete `Trailer`, then body unless `HEAD`.

Gateway registration:

```go
runtime.NewServeMux(
	runtime.WithMarshalerOption(runtime.MIMEWildcard, &runtime.HTTPBodyMarshaler{
		Marshaler: &runtime.JSONPb{EmitDefaultValues: true, DiscardUnknown: true},
	}),
	runtime.WithErrorHandler(apierror.ErrorHandler),
	runtime.WithRoutingErrorHandler(apierror.RoutingErrorHandler),
	runtime.WithMiddlewares(auth.Middleware),
)
```

`EmitDefaultValues` applies to success bodies; error bodies are marshalled by us, so they keep the clean shape in §1.

Routing errors: 400 → `INVALID_ARGUMENT`, 404 → `NOT_FOUND`, 405 → `UNIMPLEMENTED` with message `method not allowed`; everything else → `INTERNAL`.

## 6. OpenAPI

`proto/buf.gen.yaml` drops `default_response=false`. gnostic `protoc-gen-openapi` then emits `default:` on every operation, referencing `#/components/schemas/Status`, which is generated from `google/rpc/status.proto` (details typed as `GoogleProtobufAny` with `@type`). No hand-written error schema.

`proto/api/errors.proto` stays empty: it is the future home of custom detail messages only, never of an `Error` envelope.

## 7. Client contract

- Branch on `code` (numeric). The HTTP status is a transport detail.
- Use `details[ErrorInfo].reason` for sub-cases; an unknown reason falls back to the generic handling for its `code`.
- Ignore unknown `@type` entries and unknown `metadata` keys.
- Never parse `message`.
- Retry only `UNAVAILABLE`, `RESOURCE_EXHAUSTED`, `ABORTED`, honoring `Retry-After`.

## 8. Prohibited

- `status.Error(codes.Internal, err.Error())` — leaks internals and loses `errors.Is`.
- `apierror` imported by `internal/repository`, `internal/storage`, `internal/entity`.
- Per-handler JSON error bodies or per-route status writing.
- `errors.New` per call site in repository.
- Logging the same error at service and at handler; log once, where the cause is still known.
- A proto enum for `reason` on the wire.

## 9. Enforcement

```sh
# Only the API layer knows about API errors.
! go list -f '{{join .Imports "\n"}}' ./internal/repository/... ./internal/storage/... ./internal/entity/... |
  grep -q 'internal/apierror'

# No HTTP protocol types below the handler.
! go list -f '{{join .Imports "\n"}}' ./internal/service/... ./internal/repository/... |
  grep -qE '^(net/http|google.golang.org/grpc/status)$'
```

Tests: golden body per code (status, headers, exact JSON including `@type`), 405 body, `Internal` cause absent from output, unknown-error normalization.

## 10. Relation to other specs

- `api-mux.md`: handler returns messages or errors; this document defines the error half.
- `file-server-mux.md` §9: the status table there stays authoritative for the file surface; its body is the `Status` shape above, rendered by `apierror.Write`. Statuses with no gRPC equivalent (411, 413, 416) use `WithHTTPStatus` so the body format stays single.
