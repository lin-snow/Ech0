# File Upload

Status: implemented and tested on the server. The resumable session API in this
document and in `file-upload-api.md` is not yet used by the web client.

Deployment constraint: upload sessions are in-memory and the `data/uploads`
directory is process-local. Run a single instance, or give each instance its
own private upload directory. Two instances sharing one directory can delete
each other's `.part` files at startup.

Scope: how bytes enter a File, the small/large split, resumable session state,
failure handling, and the client protocol.

Out of scope: storage provider internals (`storage.md`), read authorization
(`visibility.md`), file metadata/list JSON (`proto/api/files.proto`), rate
limits (`rate-limit.md`).

## 1. Model

A File is either **managed** (bytes in a mount) or **linked** (an upstream
URL). The upload layer only creates managed Files. Linked Files are created by
`POST /api/v1/files/links` and own no bytes.

There is no presigned upload, no `pending` File row, no commit step, and no
promote. A managed File row exists only after its bytes are fully written. The
old pending/commit/promote state machine is deliberately not coming back.

Two upload paths share one service operation:

| Path | Request | Use |
|---|---|---|
| Small | `POST /files/upload`, one multipart request | Files up to 64 MiB total body |
| Resumable | `/files/uploads` session | Large files, retryable chunks |

Both end in `FileService.createManaged`: authorize, resolve mount, sniff MIME,
`storage.Put`, insert an active managed File. That function is the only place
that writes managed bytes. `UploadService` owns sessions and hands the assembled
temp file to `FileService` on complete.

## 2. Limits

| Limit | Default | Config key | Enforcement |
|---|---|---|---|
| Multipart total body | 64 MiB | `MaxMultipartBytes` | `http.MaxBytesReader` |
| Multipart in-memory parse | 4 MiB, rest spills to disk | `MultipartMemoryBytes` | `ParseMultipartForm` |
| Resumable object size | 1 GiB | `MaxObjectBytes` | service + mount |
| Resumable chunk | 8 MiB | `MaxChunkBytes` | handler `MaxBytesReader` |
| Session idle TTL | 30 min, sliding on begin/append/complete | `SessionTTL` | session store |
| Active sessions per user | 4 | `SessionsPerUser` | session store |
| Reserved bytes per user | 4 GiB | `ReservedBytesPerUser` | session store |
| Reserved temp bytes, all users | 16 GiB | `ReservedBytesTotal` | session store |
| Concurrent writers per session | 1 | — | per-session lock |
| Provider object limit | `Descriptor.MaxObjectSize` when non-zero | — | `FileService.writable` |

All eight values live in `config.UploadConfig` (`ECH0_UPLOAD_*`). The multipart
body and the resumable object limit are separate ceilings; a settings change
does not raise the in-memory parse limit unless both keys move together.

## 3. Layering

```text
HTTP /files/*
  internal/server/files
        │  parse multipart, headers, offsets; no policy
        ├──────────────────────────────┐
        ▼                              ▼
UploadService                   FileService
  sessions, offsets               managed writes, File rows
        │                              │
        └──── complete ───────────────►│
                                       ▼
                                storage.Storage
                                  Put(StorageID, io.Reader)
                                       ▼
                                provider/{local,s3,blob,mem}
```

`UploadService` depends on `FileService`; `FileService` does not know sessions.
The server wires both through `files.Module`, so transport never reaches into a
service's fields.

`uploadStore` is not a `storage.FS`. A session has an owner, a mutable offset,
an expiry, and append semantics; a storage object is an immutable key. Making
sessions a mount would pollute the byte plane and leak temporary state into
`/files/storages`.

Providers do not know about chunks. `complete` hands the provider one
`io.Reader` over the assembled temporary file.

## 4. Small multipart upload

`POST /files/upload` accepts `multipart/form-data`:

- one or more parts named `file`;
- one `storage_id` form field, applied to every part;
- each part filename becomes the File name;
- the part's `Content-Type` is a hint; the service sniffs the first 512 bytes.

Flow:

1. Authorize `FileCreate`; apply the upload rate limit.
2. `http.MaxBytesReader(w, r.Body, MaxMultipartBytes)`.
3. `r.ParseMultipartForm(MultipartMemoryBytes)`; larger parts spill to disk.
4. For each part: `FileService.Upload` → `createManaged`.
5. Respond `201 {"files":[...]}`.

No transaction spans parts. If a later part fails, the handler best-effort
deletes the Files already committed in this request, newest first. Managed
Files are tombstoned, so bytes disappear asynchronously through the sweep. A
delete failure is ignored: the response still reports the original upload
error, and the orphaned File remains reachable through the metadata API.

`storage_id` is required. There is no default mount; the client picks from
`GET /files/storages`.

## 5. Resumable sessions

### 5.1 Begin

`POST /files/uploads` with JSON:

```json
{"storage_id":"s3","name":"video.mp4","size":104857600,"content_type":"video/mp4"}
```

The service:

1. Authorizes `FileCreate`.
2. Rejects empty name, `size <= 0`, `size > MaxObjectBytes`.
3. Resolves `storage_id`; rejects unknown, disabled, unready, non-writable, or
   over-limit mounts.
4. Creates an in-memory session and an empty `data/uploads/<id>.part` file.
5. Returns `201` with `upload_id`, `offset=0`, `size`, `chunk_size`, and
   `expires_at`; `Location: /files/uploads/{id}/status`.

No File row is written.

### 5.2 Append

`PATCH /files/uploads/{id}` with a raw `application/octet-stream` body and
`Upload-Offset: <committed bytes>`.

The service:

1. Authorizes and checks the session owner.
2. Rejects expired, completed, or aborted sessions.
3. Requires `offset == session.offset`; otherwise `409 UPLOAD_OFFSET`.
4. Requires `Content-Type: application/octet-stream` and a non-empty body.
5. Caps the body at `chunk_size` (`413` if larger) and at the remaining bytes
   (`size - offset`); a body that would pass `size` is rejected and truncated
   back.
6. Writes at the current offset, then advances `offset` by bytes written.
7. On an empty body, a short write, or I/O error, truncates back to the old
   offset; the invariant is `offset == size of .part` at all times.
8. Refreshes `expires_at` and returns the new offset.

A short body is valid: the client may send less than the remaining bytes. The
handler rejects a declared `Content-Length > MaxChunkBytes` early, rejects
`Content-Length: 0`, and wraps the body in `MaxBytesReader`, so a lying or
chunked request cannot exceed the cap.

### 5.3 Status

`GET /files/uploads/{id}/status` returns the same session object plus
`Upload-Offset` header. A client that lost a response asks for the committed
offset before resending anything. Status is read-only: it does not extend the
TTL. Only begin, append, and a successful complete refresh `expires_at`.

Completed sessions keep returning `200` with `file_id` until TTL. Aborted or
unknown sessions return `404`; a session past its TTL returns `410` until the
sweep removes it, then `404`.

### 5.4 Complete

`POST /files/uploads/{id}/complete`.

1. Authorizes and checks owner/expiry.
2. If already completed, returns the existing File (idempotent).
3. Requires `offset == size`; otherwise `409 UPLOAD_INCOMPLETE`.
4. Seeks the temp file to 0 and calls `FileService.createManaged`.
5. Marks the session completed, records `file_id`, closes and removes `.part`,
   releases the session's quota, refreshes `expires_at` once, and keeps the
   metadata until TTL.
6. Returns `201 {"file":{...}}`.

Complete holds the session lock across `storage.Put` so append/abort cannot
race the commit. That means status/abort for the same session wait while a
large object is written. This is accepted for v1; it is why clients must not
send a second complete concurrently.

If `createManaged` fails, the session stays open at `offset == size`; the
client can retry complete. If the object was written but the File insert
failed, `createManaged` best-effort deletes the object.

### 5.5 Abort and expiry

`DELETE /files/uploads/{id}` removes the temp file, metadata, and quota
reservation atomically; `204`. Aborting a completed session returns
`409 UPLOAD_COMPLETE`. Aborting an expired session returns `410` until the
sweep removes it, then `404`.

Abort takes the map lock and then the session lock, and performs the `done`
transition before removing the `.part` file. A concurrent append either
finishes first (abort then sees the new offset) or sees `done` and gets
`404`; it can never write after abort returns.

A session is expired when `now >= expires_at`. Every operation checks expiry;
a background sweep runs at most once per minute and closes/removes expired
sessions. The store also sweeps lazily on `begin`, so a quiet server does not
retain files forever.

The store removes leftover `*.part` files the first time it initializes after
a process start. Their session metadata is gone, so they are unreachable.

## 6. State machine

```mermaid
stateDiagram-v2
  [*] --> Open: POST /files/uploads
  Open --> Open: PATCH offset == committed
  Open --> Completed: POST :complete (offset == size)
  Open --> Aborted: DELETE
  Open --> Expired: TTL
  Completed --> Completed: POST :complete (idempotent)
  Completed --> [*]: TTL cleanup
  Aborted --> [*]
  Expired --> [*]
```

Only `Open` accepts bytes. `Completed` is immutable; it exists only to make
complete retries and status checks idempotent.

## 7. Session store

```go
type uploadSession struct {
    id, path            string
    userID              entity.UserID
    storageID           string
    name, contentType   string
    size, offset        int64
    ttl                 time.Duration
    expires             time.Time
    file                *os.File
    fileID              entity.FileID
    completed, done     bool
    reserved            bool
    mu                  sync.Mutex
}
```

- Metadata lives in a `map[string]*uploadSession` guarded by one mutex.
- Bytes live in `data/uploads/<id>.part`, mode `0600`; the directory is `0700`.
- Each session has its own mutex. Append and complete serialize on it. The map
  lock is never held during provider I/O; abort and sweep hold it while closing
  and unlinking the temp file so the `done` transition cannot race a writer.
- `offset` is the only source of truth. `seek`/`write` use the file handle, not
  the path, so a renamed directory does not split a session.
- The temp filename is generated; the user's filename is metadata only and is
  never used in a path.
- Completed sessions hold no open file handle.

This store is intentionally in-memory. A server restart aborts every session.
Durable session metadata would require a table, leases, and crash recovery; it
is not worth it for uploads that clients can restart.

## 8. Consistency and failure model

- **File row after bytes.** A crash between `Put` and `Insert` can orphan an
  object; this is the same window as the small path. No provider supports
  `List`, so the orphan is unreachable but not enumerable.
- **Complete is at-least-once.** While the session lives, retrying complete
  returns the same File. If the server commits the object and File but dies
  before the response, the in-memory session is gone after restart, so a retry
  gets `404` and may create a duplicate. Exact-once would require a client
  token with a unique constraint or durable sessions. Not built in v1.
- **No partial File.** A session never creates a File row until complete, so
  list/read never see an incomplete object.
- **Compensation.** On insert failure, the object is deleted best-effort. On
  abort/expiry, only the temp file is deleted; no object exists yet.
- **No fsync guarantee.** The temp file is for retry within a running process,
  not for power-loss durability. A restart discards sessions by design.
- **Single writer.** Two concurrent PATCHes at the same offset: one wins, the
  other sees a changed offset and gets `409`. The client re-reads status.

## 9. Client protocol

1. If `file.size <= 8 MiB`, use multipart. Otherwise begin a session.
2. Persist `{uploadId, name, size, lastModified, offset}` in IndexedDB if the
   page may reload. Memory is enough for a page that stays open.
3. On resume, call `GET /files/uploads/{id}/status` first; trust the server's offset.
4. Send one chunk at a time: `PATCH` with `Upload-Offset` equal to the last
   committed offset. Do not parallelize chunks.
5. On network error or `409`: call status, then continue from the returned
   offset. On `404`/`410`: discard the session and start over with a new begin.
6. On `complete` network error: retry `complete`; it is idempotent while the
   session lives.
7. On user cancel: `DELETE` the session; ignore `404` (already gone).

The client must verify the local file fingerprint (`name + size +
lastModified`) before resuming. A different file at the same path must not be
appended to an old session.

## 10. Why not MemFS

`MemFS` is a `map[string][]byte` test double. It is not a temporary pool:

- a 1 GiB upload would hold at least 1 GiB in RAM, per concurrent session;
- `Put` reads the whole body into memory; there is no append;
- chunks would need repeated slice growth/copies or many keys plus a final
  concatenation;
- a process restart loses everything, including partially uploaded bytes;
- it has no disk quota, page cache, or OS-level cleanup.

The temp pool is an OS file. This is also not an extra full copy: the current
multipart path already spills bodies over 4 MiB to a temp file before the
provider reads them. Chunking changes request granularity, not the number of
full-file copies.

`MemFS` remains useful for storage tests and tiny objects, not for upload
sessions.

## 11. Security, quota, observability

- Every session operation re-authorizes `FileCreate` and binds the session to
  `actor.UserID()`. Another user's id is `404`, not `403`.
- `storage_id` is checked at begin and complete; a mount disabled mid-session
  fails complete rather than writing.
- The upload directory is private; filenames never become paths.
- Rate limits: `POST /files/uploads` and `POST /files/upload` share the upload
  budget (`rate-limit.md`). Quotas are enforced in the session store: 4 open
  sessions per user, 4 GiB reserved per user, 16 GiB reserved across all users.
  Bytes are reserved at begin and released on complete, abort, or expiry.
- A `ENOSPC` from the temp file becomes `STORAGE_FULL` (507), not `INTERNAL`.
- Metrics/logs: active sessions, committed bytes, expired/aborted sessions,
  complete failures by reason, temp directory size. Avoid logging URLs or
  filenames at info level.

## 12. Configuration

`config.UploadConfig` is the source of truth, loaded from `ECH0_UPLOAD_*`:

| Field | Env key | Default |
|---|---|---|
| `MaxMultipartBytes` | `ECH0_UPLOAD_MAX_MULTIPART_BYTES` | 64 MiB |
| `MultipartMemoryBytes` | `ECH0_UPLOAD_MULTIPART_MEMORY_BYTES` | 4 MiB |
| `MaxChunkBytes` | `ECH0_UPLOAD_MAX_CHUNK_BYTES` | 8 MiB |
| `MaxObjectBytes` | `ECH0_UPLOAD_MAX_OBJECT_BYTES` | 1 GiB |
| `SessionTTL` | `ECH0_UPLOAD_SESSION_TTL` | 30m |
| `SessionsPerUser` | `ECH0_UPLOAD_SESSIONS_PER_USER` | 4 |
| `ReservedBytesPerUser` | `ECH0_UPLOAD_RESERVED_BYTES_PER_USER` | 4 GiB |
| `ReservedBytesTotal` | `ECH0_UPLOAD_RESERVED_BYTES_TOTAL` | 16 GiB |

Startup rejects non-positive values, multipart memory above the multipart body,
chunk above object, and per-user reservation above the total. The app maps the
first three to `files.Limits` (HTTP parsing), the session limits to
`service.UploadLimits`, and `MaxObjectBytes` to `FileService` (sessions reuse
it at begin). The provider's `MaxObjectSize` remains a separate advisory cap;
the effective object limit is the lower of the two.

## 13. Implementation map

| Concern | Location |
|---|---|
| Routes, multipart, session HTTP | `internal/server/files/{contract,handler,upload,uploads,wire}.go` |
| Application DTOs | `internal/service/file_contract.go` |
| Session policy, limits, complete | `internal/service/uploads.go` |
| Temp files, offset, TTL sweep | `internal/service/upload_store.go` |
| Managed write, MIME sniff, compensation | `internal/service/files.go` `createManaged` |
| Object write | `internal/storage` `Put`; providers unchanged |
| File row | `internal/repository/files.go` `Insert` |
| Error reasons | `internal/apierror/reasons.go` |
| Limits | `internal/config/config.go` `UploadConfig` |
| Wiring | `internal/app/{app,server}.go` |

The design adds no capability to `internal/storage` and no column to `files`.

## 14. Tests

Implemented server coverage:

- begin → two appends → complete → read bytes back;
- offset mismatch, incomplete complete, and complete twice returning the same File;
- abort and status after abort;
- two concurrent PATCHes at the same offset: exactly one succeeds;
- quota exhaustion and release on abort;
- empty chunk and wrong `Content-Type` rejection;
- multipart later-part failure rolls back earlier Files;
- config validation for the upload limits.

Not yet covered: PATCH racing abort/complete, two concurrent completes, expiry
races, and restart cleanup of stale `.part` files. These remain test work, not
known gaps in the implementation.

## 15. Decisions

| # | Decision | Class |
|---|---|---|
| U1 | No presign, no pending File row, no commit/promote. | irreversible (architecture) |
| U2 | Small multipart remains; large files use resumable sessions. | cheap |
| U3 | Session metadata is in memory; bytes are a disk temp file. | cheap |
| U4 | Server restart aborts sessions; clients restart uploads. | cheap |
| U5 | Complete is idempotent while the session lives; exact-once is not promised. | cheap |
| U6 | `uploadStore` is not a `storage.FS`; providers stay chunk-unaware. | cheap |
| U7 | MemFS is not a temp pool. | cheap |
| U8 | A File row is created only after full bytes; session tables are not added. | irreversible (schema) |

Not built: durable/resumable-across-restart sessions, parallel chunks, per-chunk
checksums, deduplication, S3 multipart, and browser resumability across a
different device.
