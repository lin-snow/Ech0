# File Upload API

Status: implemented and tested on the server. The `/files/uploads` session
endpoints are not yet used by the web client.

Deployment: sessions are in-memory and `data/uploads` is process-local. Run a
single instance, or give each instance a private upload directory.

The upload surface is mounted at the root, under `/files`. It is not under
`/api/v1`: the byte mux owns request bodies and avoids the gateway buffering
them. JSON bodies still use the shared error envelope.

See `file-upload.md` for the design and `storage.md` for the byte plane.

## 1. Conventions

- Request/response bodies are JSON unless stated otherwise.
- Field names on this surface are `snake_case` (`storage_id`, `upload_id`,
  `content_type`, `max_object_size`).
- Timestamps are RFC 3339 UTC with `Z`.
- IDs are opaque strings; do not parse a File or upload id.
- The surface does not use protobuf JSON naming. `POST /files/upload` and the
  session endpoints are hand-written HTTP.
- Authentication is the normal session cookie or bearer token. A missing
  credential is anonymous; protected operations return `401`.
- `Content-Type: application/json` on JSON responses and errors.

## 2. Errors

Errors use the shared `google.rpc.Status` envelope. `details` carries the
machine-readable reason and field violations:

```json
{
  "code": 3,
  "message": "invalid request",
  "details": [
    {
      "@type": "type.googleapis.com/google.rpc.BadRequest",
      "fieldViolations": [
        {"field": "storage_id", "description": "is required"}
      ]
    },
    {
      "@type": "type.googleapis.com/google.rpc.ErrorInfo",
      "reason": "FIELD_INVALID",
      "domain": "ech0.api",
      "metadata": {"field": "storage_id"}
    }
  ]
}
```

`code` is the gRPC code, not the HTTP status. Use `details[].reason` for
branching. Never branch on `message`.

Upload reasons:

| Reason | HTTP | Meaning |
|---|---|---|
| `FIELD_INVALID` | 400 | Malformed field, URL, JSON, or missing `storage_id` |
| `UNAUTHENTICATED` | 401 | No valid credential |
| `PERMISSION_DENIED` | 403 | Authenticated but not allowed |
| `FILE_NOT_FOUND` | 404 | File id does not resolve |
| `UPLOAD_NOT_FOUND` | 404 | Session missing, aborted, expired-and-swept, or not yours |
| `UPLOAD_OFFSET` | 409 | `Upload-Offset` does not equal committed bytes |
| `UPLOAD_INCOMPLETE` | 409 | Complete before `offset == size` |
| `UPLOAD_COMPLETE` | 409 | Abort attempted on a completed session |
| `UPLOAD_EXPIRED` | 410 | Session TTL elapsed |
| `PAYLOAD_TOO_LARGE` | 413 | Multipart body, chunk, remaining size, or object exceeds a limit |
| `QUOTA_EXCEEDED` | 429 | Session-count or reserved-byte quota exceeded |
| `STORAGE_FULL` | 507 | Temp-file write failed with `ENOSPC` |
| `RANGE_NOT_SATISFIABLE` | 416 | Range starts beyond the object |
| `RATE_LIMITED` | 429 | Upload budget exhausted |
| `NO_STORAGE` | 400 | No mount is registered |
| `STORAGE_DISABLED` | 400 | Named mount is disabled |
| `STORAGE_UNAVAILABLE` | 400 | Named mount reports not ready |
| `CONFLICT` | 409 | File is still owned by an Echo/avatar/system |
| `INTERNAL` | 500 | Unexpected failure |

`STORAGE_DISABLED`, `STORAGE_UNAVAILABLE`, and `NO_STORAGE` are
`FailedPrecondition`; the gateway maps them to 400. A provider I/O failure maps
to `INTERNAL` or `UNAVAILABLE` depending on the call site.

## 3. Objects

### File

```json
{
  "id": "01J...",
  "kind": "managed",
  "name": "photo.png",
  "size": 204800,
  "content_type": "image/png",
  "url": "",
  "etag": "\"sha256:...\"",
  "created_at": "2026-12-04T19:00:00Z"
}
```

| Field | Type | Notes |
|---|---|---|
| `id` | string | File id |
| `kind` | string | `managed` or `linked` |
| `name` | string | Display name; never a path |
| `size` | int64 | Bytes; 0 for linked |
| `content_type` | string | Sniffed MIME for managed; hint/extension for linked |
| `url` | string | Present only for `linked` |
| `etag` | string | Quoted resource ETag |
| `created_at` | string | RFC 3339 |

There is no `status`, `finalized_at`, `visibility`, `storage_id`, or
`storage_key` in this response. A File is live when returned; deleted rows are
gone.

### Upload session

```json
{
  "upload_id": "01J...",
  "offset": 8388608,
  "size": 33554432,
  "chunk_size": 8388608,
  "expires_at": "2026-12-04T19:30:00Z",
  "file_id": "01J..."
}
```

`file_id` is omitted until complete. `offset` is the committed byte count.
`chunk_size` is a server maximum, not a required chunk size; smaller chunks are
allowed.

### Storage mount

```json
{
  "id": "s3",
  "type": "s3",
  "label": "S3",
  "enabled": true,
  "ready": true,
  "max_object_size": 5368709120
}
```

`max_object_size` is omitted when the provider advertises no limit.

## 4. Small upload

### `POST /files/upload`

`multipart/form-data`.

| Part | Required | Notes |
|---|---|---|
| `file` | yes | One or more file parts |
| `storage_id` | yes | Applied to every part |

The total request body is capped at `MaxMultipartBytes` (64 MiB by default, the
whole request, not a part). Parts larger than `MultipartMemoryBytes` (4 MiB)
spill to a temp file during parsing. Each part is committed independently; if a
later part fails, the handler best-effort deletes the Files already committed in
this request, newest first (managed Files are tombstoned, so the bytes are
removed asynchronously by the sweep).

Do not confuse the multipart body cap with the resumable chunk cap. They apply
to different endpoints and have separate config keys.

Response `201`:

```json
{"files": [{"id": "01J...", "kind": "managed", "name": "a.png", "...": "..."}]}
```

Errors: missing `file` → `FIELD_INVALID`; missing/unknown/disabled mount →
`FIELD_INVALID` or the storage reasons; over 64 MiB → `PAYLOAD_TOO_LARGE`.

```bash
curl -X POST "$BASE/files/upload" \
  -H "Authorization: Bearer $TOKEN" \
  -F storage_id=local \
  -F file=@photo.png
```

## 5. Resumable session

### `POST /files/uploads`

Create a session. JSON body:

```json
{
  "storage_id": "s3",
  "name": "video.mp4",
  "size": 104857600,
  "content_type": "video/mp4"
}
```

| Field | Required | Notes |
|---|---|---|
| `storage_id` | yes | Must exist, be enabled, ready, and writable |
| `name` | yes | Non-empty; metadata only |
| `size` | yes | `> 0` and `<= MaxObjectBytes`; also `<= mount.max_object_size` when set |
| `content_type` | no | Hint; the service sniffs the final stream |

Response `201`:

```json
{
  "upload_id": "01J...",
  "offset": 0,
  "size": 104857600,
  "chunk_size": 8388608,
  "expires_at": "2026-12-04T19:30:00Z"
}
```

`Location: /files/uploads/{upload_id}/status`.

No `files` row exists yet.

### `PATCH /files/uploads/{upload_id}`

Append one chunk.

| Header | Required | Notes |
|---|---|---|
| `Upload-Offset` | yes | Non-negative integer; must equal committed bytes |
| `Content-Type` | yes | `application/octet-stream` |

Body: raw bytes, at most `chunk_size` (`MaxChunkBytes`, 8 MiB by default). A
declared `Content-Length` above the cap is rejected before reading; a chunked
body is capped with `MaxBytesReader`.

Response `200`:

```json
{
  "upload_id": "01J...",
  "offset": 16777216,
  "size": 104857600,
  "chunk_size": 8388608,
  "expires_at": "2026-12-04T19:31:00Z"
}
```

`Upload-Offset` response header repeats the committed offset.

Errors: wrong offset → `409 UPLOAD_OFFSET`; empty body or wrong
`Content-Type` → `400 FIELD_INVALID`; over the chunk cap or the remaining
bytes → `413 PAYLOAD_TOO_LARGE`; `ENOSPC` → `507 STORAGE_FULL`; expired →
`410 UPLOAD_EXPIRED`; unknown/other user → `404 UPLOAD_NOT_FOUND`; completed →
`409 UPLOAD_COMPLETE`.

A short body is valid: the client may send fewer than the remaining bytes. The
server writes at the committed offset, not at an arbitrary seek. On an empty
or failed write it truncates back so the offset never advances past bytes
written in this process. The temp file is not fsynced.

### `GET /files/uploads/{upload_id}/status`

Returns the session object and `Upload-Offset` header. Use it after a network
error before resending. Status does not refresh the TTL; only begin, append,
and a successful complete do. Completed sessions return `200` with `file_id`;
aborted or unknown sessions return `404`; a session past its TTL returns `410`
until the sweep removes it, then `404`.

### `POST /files/uploads/{upload_id}/complete`

No body. Requires `offset == size`; otherwise `409 UPLOAD_INCOMPLETE`.

Response `201`:

```json
{"file": {"id": "01J...", "kind": "managed", "name": "video.mp4", "...": "..."}}
```

Repeating complete while the session lives returns the same File and `201`.
A successful complete refreshes the TTL once, so the idempotent retry window is
a full 30 minutes from the commit, not the remainder of the upload window.
After that TTL it returns `410` until the sweep removes it, then `404`; the
File itself still exists and can be fetched by id.

If the server commits the object and File but dies before responding, the
session is gone after restart; retrying complete returns `404` and may create a
duplicate. Exact-once across restart is not provided.

### `DELETE /files/uploads/{upload_id}`

Abort. Removes the temp file and metadata. Response `204`. Aborting a completed
session returns `409 UPLOAD_COMPLETE`. Aborting an unknown session returns
`404`; aborting an expired session returns `410` until the sweep removes it.

### Session limits

| Limit | Config key | Default |
|---|---|---|
| Object size | `MaxObjectBytes` | 1 GiB |
| Chunk size | `MaxChunkBytes` | 8 MiB |
| Idle TTL | `SessionTTL` | 30 min, sliding on begin/append/complete (not status) |
| Concurrent writers | — | 1 per session |
| Open sessions per user | `SessionsPerUser` | 4, enforced |
| Reserved bytes per user | `ReservedBytesPerUser` | 4 GiB, enforced |
| Reserved bytes, all users | `ReservedBytesTotal` | 16 GiB, enforced |

All keys live in `config.UploadConfig` with the `ECH0_UPLOAD_` prefix; see
`file-upload.md` §12 for the complete table.

## 6. Linked files

### `POST /api/v1/files/links`

Creates a File whose bytes live elsewhere. This is a protobuf API endpoint, not
part of the unversioned byte surface. JSON body:

```json
{"url": "https://example.com/photo.png", "name": "photo.png", "content_type": "image/png"}
```

| Field | Required | Notes |
|---|---|---|
| `url` | yes | Absolute `http`/`https`, host present, no userinfo, ≤4096 bytes |
| `name` | no | Defaults to the URL path base, then host |
| `content_type` | no | Defaults from the name extension, then `text/uri-list` |

Response `201` with the File object (`kind: "linked"`, `url` set).

No storage call and no byte read. The URL is not fetched or validated for
reachability.

## 7. File metadata and content

File metadata (`ListFiles`, `GetFile`, `RenameFile`, `DeleteFile`) is served by
the protobuf `/api/v1/files` API, including linked-file creation. The
unversioned surface below carries only bytes and storage discovery.

| Method | Path | Response |
|---|---|---|
| `GET`/`HEAD` | `/files/{id}/content` | linked `302`; managed `200`/`206`/`304`/`416` |
| `GET` | `/files/storages` | enabled, ready, writable mounts |
| `GET` | `/storages` | every mount with `enabled` and `ready`; admin only |

Read authorization is owner-based (`visibility.md`): uploader-only for
`upload`, the Echo's visibility for `echo`, public for `avatar`/`system`.
Deleting an attached File returns `409 CONFLICT`; detach it first.

`GET /files/{id}/content` supports `Range`, `If-None-Match`, and `If-Range`.
A linked File always redirects with `302` and `Cache-Control: no-store`; it does
not stream through the server. A managed File is streamed with
`Content-Length`, `Content-Type`, `Content-Disposition`, and `ETag`.

`HEAD` returns the same status and headers without a body.

## 8. Client resume loop

```text
if size <= MaxChunkBytes:
    POST /files/upload
else:
    session = POST /files/uploads
    persist {upload_id, name, size, lastModified}
    offset = 0
    while offset < size:
        if retry:
            offset = GET /files/uploads/{id}/status.offset
        chunk = file[offset : min(offset+MaxChunkBytes, size)]
        PATCH /files/uploads/{id} with Upload-Offset: offset
        offset = response.offset
    POST /files/uploads/{id}/complete (retry on network error)
```

Rules:

- Never send two PATCHes for one session concurrently.
- On `409`, call `GET` and continue from the returned offset.
- On `404`/`410`, discard the session and begin a new one.
- On `complete` failure, retry complete first; only re-begin if the server
  returns `404`.
- Verify `name + size + lastModified` before resuming a persisted session.

## 9. Idempotency and retries

| Operation | Idempotent? | Retry rule |
|---|---|---|
| `POST /files/upload` | No | A retry can create a second File |
| `POST /files/uploads` | No | A retry creates a second session; abort the old one |
| `PATCH` | At the protocol level, by offset | Resend only after reading status |
| `GET` | Yes | Safe |
| `POST .../complete` | Yes while session lives | Retry returns the same File |
| `DELETE .../uploads/{id}` | Yes for an existing session | `404` means already gone |
| `POST /api/v1/files/links` | No | A retry can create a duplicate row |

There is no `Idempotency-Key` support on this surface yet. Do not advertise it
until the server records and replays keys.

## 10. Versioning

- File metadata and JSON CRUD live under `/api/v1/files` (protobuf). Byte
  transfer, storage discovery, and resumable sessions stay on the unversioned
  `/files` surface.
- Additive fields are allowed; clients must ignore unknown fields. Removing a
  field, changing a status code, or changing the meaning of `Upload-Offset` is
  breaking.
- The resumable endpoints are new; they do not replace the multipart path.
- `POST /files/uploads` deliberately does not use `/api/v1`; a future gateway
  mirror, if added, must preserve the same body and header semantics rather
  than translating raw chunks through protobuf JSON.
