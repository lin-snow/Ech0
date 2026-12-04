# File Server Mux

> Historical: this document predates the removal of visibility, presign,
> external mounts, and the pending/commit lifecycle. The current upload and
> File contract is `file-upload.md` and `file-upload-api.md`; the byte plane is
> `storage.md`.

Status: draft
Scope: HTTP surface for file upload, download, and metadata.
Out of scope: storage provider internals, resumable multipart upload.
Implements: `api-mux.md` (mux tree), `errors.md` (error contract).

Normative language: MUST, SHOULD, MAY per RFC 2119.

## 1. Principles

- Split by representation, not by resource name: JSON under `/api/`, bytes under `/files/`. One path, one owner, no fallback.
- HTTP owns protocol: multipart, headers, status codes, `Range` syntax.
- Service owns policy: permissions, quota, lifecycle, key allocation.
- Storage owns bytes: mounts, capabilities, object info.
- Upper layers MAY use value types from lower layers. Lower layers MUST NOT import upper layers.
- Error bodies are `google.rpc.Status` on both surfaces. `internal/apierror` is the only writer; no surface defines its own error shape.
- Storage MUST return a stream or a URL. It MUST NOT return headers or status codes.

## 2. Layers

| Layer | Package | Input | Output | MUST NOT know |
|---|---|---|---|---|
| JSON | `internal/handler`, generated gateway | proto request | proto message | bytes, `Content-Length`, ranges |
| Bytes | `internal/server/files` | `*http.Request`, `*multipart.FileHeader` | raw body, `302`, `206`, `304` | business rules |
| Service | `internal/service` | `PrepareInput`, `UploadInput{Body io.Reader}` | `entity.File`, `storage.Source`, `storage.Upload` | HTTP, multipart, JSON |
| Storage | `internal/storage` | `Locator`, `io.Reader`, `RangeSpec` | `Source{Body\|URL}`, `ObjectInfo` | file names, headers, status |
| Provider | `internal/storage/provider/*` | key, `io.Reader`, size | `ObjectInfo` | everything above |

Only `internal/server/files`, `internal/server/router`, `internal/handler`, `internal/server`, and the generated gateway MAY import `net/http`; only `internal/server/files` MAY import `mime/multipart`.

## 3. Routes

JSON — owned by the gateway, mounted under `/api/`:

| Method | Path | Request | Response |
|---|---|---|---|
| `POST` | `/api/v1/files` | JSON metadata | `200` file + upload ticket |
| `POST` | `/api/v1/files/{id}:commit` | empty | `200` file (presigned flow only) |
| `GET` | `/api/v1/files` | `?cursor=&limit=` | `200` file list + `nextCursor` |
| `GET` | `/api/v1/files/{id}` | none | `200` file |
| `PATCH` | `/api/v1/files/{id}` | JSON `{name, ifMatch}` | `200` file |
| `DELETE` | `/api/v1/files/{id}?ifMatch=` | none | `200` `{}` |
| `GET` | `/api/v1/storages` | none | `200` mount list |

Bytes — owned by the file mux, mounted under `/files/`:

| Method | Path | Request | Response |
|---|---|---|---|
| `PUT` | `/files/{id}/content` | raw body | `200` file (auto-commit) |
| `POST` | `/files/upload` | multipart, parts named `file` | `201` file list |
| `GET`/`HEAD` | `/files/{id}/content` | none | `302`, `200`, `206`, `304`, `416` |

> Echo attachment bytes use the same `/files/{id}/content` route. The
> `file_owners` row points at the Echo, and the handler authorizes `EchoRead`
> before streaming. See `visibility.md`.

The split is about resource representations. Error bodies on `/files/*` are still JSON; that is not a JSON endpoint.

Wiring:

```go
mux := runtime.NewServeMux(
	runtime.WithMarshalerOption(runtime.MIMEWildcard, &runtime.HTTPBodyMarshaler{
		Marshaler: &runtime.JSONPb{EmitDefaultValues: true, DiscardUnknown: true},
	}),
	runtime.WithErrorHandler(apierror.ErrorHandler),
	runtime.WithRoutingErrorHandler(apierror.RoutingErrorHandler),
)

notFound := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
	apierror.Write(w, r, apierror.NotFound("path", r.URL.Path))
})

root := http.NewServeMux()
root.Handle("/api", notFound)   // exact, beats ServeMux's trailing-slash redirect
root.Handle("/api/", mux)
root.Handle("/files", notFound)
root.Handle("/files/", files.Mux(svc))
root.Handle("/", notFound)      // unknown prefix; the gateway is never a fallback

handler := recoverMW(requestIDMW(accessLogMW(authMW(root)))) // outermost first
```

Rules:

- Middleware is plain `func(http.Handler) http.Handler` wrapped around `root`. `runtime.WithMiddlewares` MUST NOT be used: it covers only the gateway, leaving `/files/*` unauthenticated.
- The file mux registers full paths (`/files/{id}/content`). `http.StripPrefix` MUST NOT be used; it desynchronizes routing from logging and error bodies.
- `/api` and `/files` without a trailing slash are exact handlers returning `NOT_FOUND`. Without them, Go's `ServeMux` answers `307` to `/files/` and the client re-sends the body only when it has `GetBody` set — streamed uploads lose it.
- `/files/*` never redirects. A path that does not match returns `NOT_FOUND` from the file mux.
- The file mux registers routes by path and switches on `r.Method` inside the handler. Go's method patterns are unusable here: a mismatch produces `http.Error` plain text, bypassing `apierror.Write`.
- On a verb mismatch the file mux writes `UNIMPLEMENTED` with `WithHTTPStatus(405)`, a computed `Allow` header, and `OPTIONS` → `204` + `Allow` when CORS is configured.
- `POST /api/v1/files` MUST include `size`.
- `PUT /files/{id}/content` MUST have `Content-Length`. Missing returns `411`; a value not equal to `size` returns `400`.
- `PUT /files/{id}/content` finalizes the file. `commit` is required only after a presigned upload. Both call the same `Service.Commit`.
- `POST /files/upload` is limited to 64 MiB total body, including boundaries. Larger uploads MUST use the proxy or presigned flow. The per-user upload budget is in `rate-limit.md`.
- `POST /api/v1/files` and `POST /files/upload` SHOULD accept `Idempotency-Key`.
- A single upload MUST NOT exceed `mount.max_object_size`; exceeding it returns `413`. S3-compatible mounts cap a single PUT at 5 GiB. Larger objects require resumable multipart upload, which is out of scope.
- `POST /api/v1/files` returns `200`, not `201`; `DELETE` returns `200` with `{}`, not `204`. The gateway renders only the message body, and `204` would carry no `Status`. The multipart route keeps `201` because the file mux writes the header itself.

## 4. Wire Types

The proto definitions in `proto/api/files.proto` are the only source of truth. No hand-written JSON structs: the file mux marshals `apipb.File` with `protojson` when it must emit a body (multipart).

```proto
message File {
  string id = 1;
  string storage_id = 2;
  string name = 3;
  int64 size = 4;
  string content_type = 5;
  FileStatus status = 6;              // pending | active
  Visibility visibility = 7;          // private | public
  string resource_etag = 8;
  string content_etag = 9;
  google.protobuf.Timestamp created_at = 10;
  google.protobuf.Timestamp updated_at = 11;
  google.protobuf.Timestamp finalized_at = 12;
  google.protobuf.Timestamp expires_at = 13; // pending only
}

message UploadTicket {
  string method = 1;    // always PUT
  string url = 2;       // absolute
  int64 expires_in = 3; // seconds
}
```

Wire rules:

- JSON is protojson: `storageId`, `contentType`, `createdAt`, `resourceEtag`, `expiresIn`. snake_case names exist only inside `.proto` files.
- Timestamps are RFC 3339 UTC with `Z`, nanosecond precision when non-zero.
- `POST /api/v1/files` returns `{file, upload}`; `POST /files/upload` returns `{files}`.
- `upload.url` is always absolute. A presigned mount signs its own URL; a proxy-only mount gets `{public_base_url}/files/{id}/content`.
- The URL template exists in exactly one place: `files.ProxyURL(id)` in the file mux package. The gateway handler calls it when `upload.url` is empty. The Service MUST NOT generate route paths.
- Both ticket kinds carry `expires_in`. It MUST NOT exceed the pending TTL.
- `server.public_base_url` MUST be configurable: root-relative URLs break behind a reverse proxy mounted on a sub-path.

`GET /api/v1/storages` returns non-secret capabilities only:

```json
{"storages":[{"id":"local","type":"local","presign":false,"maxObjectSize":1073741824,"checksumAlgorithms":["sha256"]}]}
```

## 5. Service Contract

```go
type Actor struct {
	UserID    uuid.UUID
	Anonymous bool
}

type FilePart struct {
	Name        string
	Size        int64
	ContentType string
	Body        io.Reader
}

type PrepareInput struct {
	Actor       Actor
	StorageID   string
	Name        string
	Size        int64
	ContentType string
	Visibility  entity.Visibility
	Checksum    string
}

type UploadInput struct {
	PrepareInput
	Files []FilePart
}
```

```go
Prepare(ctx, PrepareInput) (entity.File, storage.Upload, error)
UploadBatch(ctx, UploadInput) ([]entity.File, error)
PutAndCommit(ctx, Actor, uuid.UUID, io.Reader, int64, string, string) (entity.File, error)
Commit(ctx, Actor, uuid.UUID, string) (entity.File, error)
Content(ctx, Actor, uuid.UUID, storage.RangeSpec) (storage.Source, error)
Get(ctx, Actor, uuid.UUID) (entity.File, error)
List(ctx, Actor, string, int32) ([]entity.File, string, error) // cursor, limit, next cursor
Rename(ctx, Actor, uuid.UUID, string, string) (entity.File, error)
Delete(ctx, Actor, uuid.UUID, string) error
Storages(ctx, Actor) ([]StorageInfo, error)
```

Argument order: `PutAndCommit(..., body, size, checksum, idempotencyKey)`. `Rename` and `Delete` take `ifMatch`.

`PutAndCommit` MUST delegate to the same finalize path as `Commit`; two implementations of the state transition WILL drift.

## 6. Storage Types

```go
type Locator struct {
	StorageID string
	Key       Key
}

// RangeSpec is the parsed HTTP range, before object size is known.
// At most one of Suffix and Start is set. End is exclusive and only valid with Start.
type RangeSpec struct {
	Start  *int64
	End    *int64
	Suffix *int64
}

// Range is the applied range, half-open: [Offset, Offset+Length).
type Range struct {
	Offset int64
	Length int64
}

type ObjectInfo struct {
	Size        int64
	ContentType string
	ModTime     time.Time
}

type Source struct {
	Body    io.ReadCloser // exactly one of Body, URL
	URL     string
	Info    ObjectInfo
	Range   *Range // applied range; nil = full object
	Expires time.Duration
}

type Upload struct {
	URL     string // empty = proxy only
	Expires time.Duration
}
```

Invariants:

- `Source.Body` and `Source.URL` are mutually exclusive.
- `Source.Range` is non-nil only for a `206` response.
- `Source.Info.Size` is the full object size, not the range length.
- `Upload{}` means the backend cannot presign; the HTTP layer fills in the proxy URL.
- `ObjectInfo` MUST NOT carry a backend ETag. Native ETags stay inside the provider.
- Content ETags are derived from the file checksum. No checksum means no content ETag.
- `Source.URL` MUST be absolute and time-bounded when it is not public.

## 7. Flows

### 7.1 Multipart (small)

1. HTTP applies `http.MaxBytesReader(64 MiB)`.
2. HTTP calls `r.ParseMultipartForm(4 MiB)`.
3. HTTP iterates `r.MultipartForm.File["file"]`; `FileHeader.Size` is known.
4. HTTP calls `Service.UploadBatch` with `FilePart{Body: part, Size: ...}`.
5. Service allocates keys, inserts pending rows, writes bytes, finalizes all or compensates.
6. HTTP responds `201` with `{files}`.

Multipart parsing MUST stay in the HTTP layer.

### 7.2 Proxy (large)

1. `POST /api/v1/files` creates a pending row, reserves quota, returns the proxy ticket.
2. Client sends `PUT /files/{id}/content` with a raw body and `Content-Length`.
3. HTTP calls `Service.PutAndCommit` with the request body.
4. Service streams, hashes if `checksum` is present, verifies size, finalizes.
5. A short body MUST abort the write, delete the partial object, and leave the row `pending`. A body longer than `size` MUST return `413`.
6. A retry overwrites the object. It MUST NOT append.

No buffering. No multipart.

### 7.3 Presigned

1. `POST /api/v1/files` returns `upload.url`. The mount signs `Content-Type` and `Content-Length` when supported.
2. Client uploads directly to the backend.
3. Client calls `POST /api/v1/files/{id}:commit`.
4. Service verifies existence and size; verifies checksum when the backend reports one.
5. A failed signature MUST roll back the pending row and release the reservation.

After commit the object MUST be immutable. A presigned URL MUST NOT mutate an active object. Implementations MUST copy or rename to an immutable key, pin a version, or use a conditional write.

### 7.4 Download

1. HTTP parses `Range` into `RangeSpec` and evaluates conditional headers.
2. Service returns `Source`.
3. If `Source.URL` is set, HTTP responds `302`.
4. Otherwise HTTP streams `Source.Body` and sets `Content-Length`, `ETag`, and `Content-Range`.

## 8. Lifecycle and State Machine

States: `pending`, `active`, `deleted`.

| From | Event | Guard | To | Result |
|---|---|---|---|---|
| — | prepare | quota available | pending | reserve `size`, set `expires_at` |
| pending | PUT complete | size and checksum match | active | convert reservation, set `finalized_at` |
| pending | commit | object exists, size matches | active | convert reservation |
| pending | commit | object missing or short | pending | `409 UPLOAD_INCOMPLETE` |
| pending | DELETE | CAS | deleted | release reservation, enqueue purge |
| pending | expire | now >= `expires_at` | deleted | release reservation, enqueue purge |
| active | PUT | same idempotency key, size, checksum | active | `200` replay |
| active | PUT | otherwise | active | `409` |
| active | commit | — | active | `200` same file |
| active | DELETE | CAS | deleted | enqueue purge |
| deleted | purge | GC lease | gone | delete bytes, then hard-delete row |

Rules:

- Every transition MUST use compare-and-set: `UPDATE ... WHERE id = ? AND status = ?`.
- A zero-row update MUST re-read and map: `active` to replay or `409`, `deleted` to `404`.
- `PUT` and `commit` MUST accept only `pending` or an idempotent `active` replay.
- `commit` on an active file is idempotent and returns the same file.
- `GET /api/v1/files/{id}` returns `pending` files with `status` and `expiresAt`.
- `GET /files/{id}/content` on a pending file returns `409 UPLOAD_INCOMPLETE`.
- Deleting a pending file cancels the upload. Deleting an active file deletes the file.
- Deleted rows are tombstones. They MUST keep `storage_key` until purge, then be hard-deleted.
- Pending rows MUST have a TTL. A sweeper releases quota and enqueues purge after expiry.
- Quota is reserved at prepare, converted at commit, and released on cancel, expiry, or failed signing.

## 9. Caching and Conditional Requests

Two independent validators, on two different surfaces:

| Surface | Validator | Carried by | Changes on |
|---|---|---|---|
| JSON (`/api/v1/files/{id}`) | `resourceEtag` | message field | rename, visibility change |
| Bytes (`/files/{id}/content`) | content ETag | `ETag` header | byte change only |

Rules:

- The JSON surface has no HTTP `ETag`, `If-Match`, or `304`. The gateway renders the message body and nothing else. Optimistic concurrency uses the `ifMatch` field (`PATCH` body, `DELETE` query parameter); a mismatch returns `FAILED_PRECONDITION` with reason `RESOURCE_ETAG_MISMATCH`. Clients echo `resourceEtag`.
- Content responses MUST send `ETag: <contentEtag>` when a checksum exists.
- `If-None-Match` matching the current validator MUST return `304`, and any `Range` header MUST be ignored.
- `If-Range` mismatch MUST ignore `Range` and return the full object with `200`.
- Content responses MUST send `Accept-Ranges: bytes`.
- A full-object response is `200` with `Source.Range == nil`.
- A partial response is `206`; `Content-Length` is the fragment length and `Content-Range` uses the full size as denominator.
- Multiple ranges MUST be rejected by returning the full object with `200`.
- An unsatisfiable range MUST return `416` with `Content-Range: bytes */<size>`.
- `HEAD` returns the same headers with no body.
- The HTTP layer MUST NOT use `http.ServeContent`; Storage applies the range.
- `Cache-Control` for content: `public, max-age=3600` for public files; `private, no-store` for private files. JSON responses are never cached (`no-store`).

## 10. Security

- All content responses MUST send `X-Content-Type-Options: nosniff`.
- `Content-Disposition` MUST use `mime.FormatMediaType` with an escaped `filename*`; CR, LF, and NUL MUST be rejected.
- Inline rendering is limited to a safe allowlist: `image/jpeg`, `image/png`, `image/gif`, `image/webp`, `image/avif`, `audio/*`, `video/mp4`, `video/webm`.
- `text/html`, `image/svg+xml`, `application/xml`, and `application/pdf` MUST be `attachment`.
- `302` responses MUST send `Cache-Control: private, no-store` and `Referrer-Policy: no-referrer`.
- A non-public `Source.URL` MUST have `Expires > 0`. External reference URLs MUST be public; private external references are rejected at creation.
- Object keys MUST be opaque IDs. User file names MUST NOT appear in keys.
- Authentication is completed in the HTTP middleware chain outside `root`, so JSON and byte routes share it. The Service sees only `Actor`.
- Unauthenticated requests return `401 UNAUTHENTICATED`. Non-owners of private files return `404 FILE_NOT_FOUND`, not `403`. `403 PERMISSION_DENIED` is reserved for explicit administrative denial.
- Authorization is checked only when issuing a `302`. The URL is a bearer token until `Expires`.
- Presigned URLs MUST bind `Content-Type` and `Content-Length` when the backend supports it. Otherwise commit MUST verify both and delete on mismatch.
- When `checksum` is supplied:
  - Proxy uploads MUST hash while writing and return `400 CHECKSUM_MISMATCH` on mismatch.
  - Presigned uploads MUST bind the checksum into the signed request. A mount that cannot bind checksums MUST reject `checksum` with `400 CHECKSUM_UNSUPPORTED`.
  - Commit MAY verify a checksum only when the backend reports one.
- `Content-Type` of presigned uploads MUST be compared at commit; a mismatch deletes the object and returns `400`.
- `ErrorInfo.metadata` carries resource ids only. Storage keys, mount credentials, and stack traces MUST NOT appear in any error.

## 11. Multipart Boundary

- `FileHeader.Size` is required by the Service contract: quota, presign signing, and backend `Content-Length` depend on it.
- `ParseMultipartForm` spools parts above the memory threshold to temporary files. This doubles I/O for large payloads.
- Body limit is 64 MiB including boundaries. Memory threshold is 4 MiB. Both are HTTP-layer configuration.
- The batch is atomic from the client's perspective: on failure no file becomes `active`. Compensation deletes written objects and rows; a failed cleanup is retried by the sweeper.
- A batch `Idempotency-Key` replays the same file list. The same key with different metadata returns `409 IDEMPOTENCY_CONFLICT`.
- Form fields and file parts MAY appear in any order.

## 12. Errors

Every non-2xx body is a `google.rpc.Status` (`errors.md`). `code` is numeric; the machine-readable case lives in `details[ErrorInfo].reason`.

| HTTP | Code | Reason | Detail | Condition |
|---|---|---|---|---|
| `400` | `INVALID_ARGUMENT` | `FIELD_INVALID` | `BadRequest` | invalid input, `size` mismatch |
| `400` | `FAILED_PRECONDITION` | `CHECKSUM_MISMATCH` | — | checksum mismatch |
| `400` | `FAILED_PRECONDITION` | `CHECKSUM_UNSUPPORTED` | — | mount cannot bind a checksum |
| `400` | `FAILED_PRECONDITION` | `RESOURCE_ETAG_MISMATCH` | — | `ifMatch` does not match |
| `401` | `UNAUTHENTICATED` | `UNAUTHENTICATED` | — | missing or invalid credentials |
| `403` | `PERMISSION_DENIED` | `PERMISSION_DENIED` | `ErrorInfo` | explicit administrative denial |
| `404` | `NOT_FOUND` | `FILE_NOT_FOUND` | `ErrorInfo` | missing, deleted, or non-owner private file |
| `405` | `UNIMPLEMENTED` | `METHOD_NOT_ALLOWED` | — | verb mismatch; `Allow` header present |
| `409` | `ABORTED` | `UPLOAD_INCOMPLETE` | `PreconditionFailure` | object missing or short at commit |
| `409` | `ABORTED` | `IDEMPOTENCY_CONFLICT` | — | key reused with different input |
| `409` | `ABORTED` | `FILE_STATE_CONFLICT` | — | `PUT` or `commit` against the wrong state |
| `411` | `FAILED_PRECONDITION` | `LENGTH_REQUIRED` | — | missing `Content-Length` |
| `413` | `RESOURCE_EXHAUSTED` | `BODY_TOO_LARGE` | — | body over limit, or longer than `size` |
| `416` | `OUT_OF_RANGE` | `RANGE_NOT_SATISFIABLE` | — | unsatisfiable `Range` |
| `429` | `RESOURCE_EXHAUSTED` | `RATE_LIMITED` | `RetryInfo` | rate limited |
| `500` | `INTERNAL` | `INTERNAL` | — | other, including backend permission errors |
| `503` | `UNAVAILABLE` | `BACKEND_UNAVAILABLE` | `RetryInfo` | backend unreachable |

Body:

```json
{"code":5,"message":"file not found","details":[{"@type":"type.googleapis.com/google.rpc.ErrorInfo","reason":"FILE_NOT_FOUND","domain":"ech0.api","metadata":{"resource_type":"file","resource_id":"0193..."}}]}
```

Rules:

- HTTP status comes from `runtime.HTTPStatusFromCode(code)`. Three exceptions carry a status HTTP itself defines: `411`, `413`, `416`, set with `WithHTTPStatus`. No other surface invents statuses; `422`, `412`, and `502` are gone.
- `416` also sets `Content-Range: bytes */<size>`.
- Mapping lives in `internal/apierror`. Service and Storage MUST NOT reference HTTP status codes.
- The file mux writes errors only through `apierror.Write`; it MUST NOT call `http.Error`.

## 13. Boundary Enforcement

```sh
# Service must not import HTTP protocol packages.
! go list -f '{{join .Imports "\n"}}' ./internal/service/... |
  grep -qE '^(net/http|mime/multipart)$'

# Storage must not import net/http.
! go list -f '{{join .Imports "\n"}}' ./internal/storage/... |
  grep -qE '^net/http$'

# Only the API layers know about API errors.
! go list -f '{{join .Imports "\n"}}' ./internal/repository/... ./internal/storage/... ./internal/entity/... |
  grep -q 'internal/apierror'
```

Use direct imports (`.Imports`), not `-deps`. Provider SDKs may import `net/http` internally; the Storage API must not expose HTTP types.

## 14. Decisions

- Split by representation: JSON under `/api/`, bytes under `/files/`. It removes path precedence, the gateway fallback, and the "who owns this path" question; the cost is that one resource has two roots and clients must not hardcode fields.
- `/files` without a trailing slash is an exact `NOT_FOUND` handler, because Go 1.27 answers `307` for the slash redirect and streamed bodies cannot be replayed.
- The file mux dispatches methods itself: `ServeMux` method patterns emit plain-text `405`.
- Metadata moved to the gateway, so JSON is protojson by construction: camelCase, RFC 3339, one definition in `.proto`. The multipart route marshals the same message instead of a local struct.
- Metadata validators moved into the body (`resourceEtag` / `ifMatch`) because the gateway cannot emit HTTP `ETag`/`304`. Content keeps real HTTP conditional semantics; that is where bytes live.
- Responses carry `status`, RFC 3339 timestamps, and `expiresAt` for pending files. Visibility defaults to `private`.
- Checksums are bound at the write path, not verified by `Stat` alone.
- Metadata uses a resource ETag; content uses a checksum-derived ETag. Backend ETags are never exposed.
- `RangeSpec` is parsed by HTTP; `Range` is resolved by Storage with the full size.
- Declared `size` is authoritative. Proxy uploads require `Content-Length`; the rule is HTTP-version independent.
- Multipart is for small batches only: 64 MiB body, 4 MiB memory threshold. Larger files use proxy or presigned upload.
- A single request is capped by `mount.max_object_size`; S3-compatible mounts use 5 GiB. Resumable multipart upload is a separate specification.
- Proxy `PUT` auto-finalizes; `commit` exists for presigned uploads, and both enter the same service method.
- The upload state machine is CAS-based. Pending rows have a TTL and reserve quota.
- Presigned URLs are short-lived and cannot mutate an active object after commit.
- URLs are absolute and built from `server.public_base_url`; the path template lives in the file mux package, the Service never returns route paths.
- Private resources return `404` to non-owners. Inline rendering excludes active content.
