# Storage Architecture

Design for the byte plane: one contract vocabulary shared by every layer,
capability-gated filesystems, and a routing manager. This document owns
storage internals; `file-server-mux.md` owns the HTTP surface.

Status: implemented. `internal/storage` ships `provider/{local,mem,s3,blob}`;
File rows live in `internal/db/migrations/sqlite/0001_files.sql` with owners
in `0011_file_owners.sql`; the files service owns policy and sweep; the
`/files` HTTP surface is wired in `internal/app/storage.go`.

## 1. Layering

| Layer | Package | Owns | Must not know |
|---|---|---|---|
| Business | `internal/service` | policy, quota, MIME sniffing, authz, transactions, GC | bytes, key layout |
| Identity | `internal/entity` | `File` (kind, address, lifecycle, metadata), DB rows | how bytes are fetched |
| Storage | `internal/storage` | contract, registry, routing, sentinels | `entity`, `service`, `net/http` |
| Native core | `internal/storage/provider/{local,s3,blob,mem}` | bytes on one backend | each other, `entity`, HTTP |

Providers import `storage` for the contract; `storage` imports no provider.

## 2. Registry entry

```go
type Kind string // "local" | "s3" | "blob" | "mem"

type Capability uint16

const (
    CapRead    Capability = 1 << iota // Reader
    CapWrite                          // Writer
    CapDelete                         // Deleter
    CapStat                           // Statter
)

type Descriptor struct {
    ID            string // unique, stable, no "/"; names this mount in rows
    Kind          Kind
    Label         string
    Caps          Capability
    MaxObjectSize int64
}

type FS interface {
    Describe() Descriptor
    Ready() bool // cheap, no network I/O
    io.Closer
}
```

`Descriptor` is the only thing advertised to the API surface: no credentials,
no endpoints. `Ready` is the provider's own report; `Enabled` remains the
admin switch. Admins read every mount from `GET /storages`; uploaders read the
enabled, ready, writable subset from `GET /files/storages`.

## 3. Capability interfaces

Providers implement the subset they support; the manager asserts. `New`
requires the advertised set to equal the implemented set exactly — overstating
or understating a `Descriptor` is a construction error.

```go
type Reader interface {
    Get(ctx context.Context, key string, rng *Range) (*Object, error)
}
type Writer interface {
    Put(ctx context.Context, p Put) (ObjectInfo, error)
}
type Deleter interface {
    Delete(ctx context.Context, key string) error
}
type Statter interface {
    Stat(ctx context.Context, key string) (ObjectInfo, error)
}
```

| Bit | Interface |
|---|---|
| `CapRead` | `Reader` |
| `CapWrite` | `Writer` |
| `CapDelete` | `Deleter` |
| `CapStat` | `Statter` |

Provider methods receive the opaque object key unchanged. The manager selects
the mount by `storageID`; it never parses or rewrites the key. **Providers
assign the key**: `Put` has no key field.

## 4. Object vocabulary

```go
// Key is one provider's opaque object key. Pair it with a StorageID to
// address an object; a File row stores it without any mount prefix.
type Key string

// Range is a byte interval; Offset counts from 0. Length 0 means
// "through EOF". Negative values are ErrInvalidRange; Offset >= Size is
// ErrRangeNotSatisfiable (416).
type Range struct{ Offset, Length int64 }

type Put struct {
    StorageID   string // target mount
    Size        int64  // -1 = unknown (streaming)
    ContentType string
    Body        io.Reader
}

type ObjectInfo struct {
    Key     Key
    Size    int64
    ETag    string // unquoted; the HTTP layer adds quotes
    ModTime time.Time
}

// Object is a Get result. Body is set for managed bytes; URL is set only
// when the service returns a linked File's upstream address.
type Object struct {
    ObjectInfo
    ContentType string
    Body        io.ReadCloser
    URL         string
    Range       *Range
}
```

Invariants:

- `Object.Body` xor `Object.URL`.
- `ETag` is unquoted in the contract, and a provider reports one only when
  it comes for free: `s3` strips the quotes AWS returns; `local`/`mem` leave
  it empty and the HTTP layer falls back to the row checksum.
- Ranged `Get` backfills `Object.Range`; the HTTP layer builds
  `Content-Range` from it and `Size`. Storage applies ranges; the HTTP layer
  never uses `http.ServeContent`.
- Linked files never reach `storage.Get`; they are served as a 302 from the
  URL stored on the File row.

## 5. Manager

`storage.Storage` is the single entry point above the providers. Every
method: find the mount by `storageID` → assert capability → forward; the key
is passed through unchanged.

```go
func New(fs ...FS) (*Storage, error) // duplicate or empty ID = error
func (s *Storage) Mounts() []Mount   // Descriptor + Enabled + Ready
func (s *Storage) Ready() []Mount    // Ready providers only; ignores Enabled
func (s *Storage) SetEnabled(id string, enabled bool) error
func (s *Storage) Get(ctx context.Context, storageID string, key Key, rng *Range) (*Object, error)
func (s *Storage) Put(ctx context.Context, p Put) (ObjectInfo, error)
func (s *Storage) Stat(ctx context.Context, storageID string, key Key) (ObjectInfo, error)
func (s *Storage) Delete(ctx context.Context, storageID string, key Key) error
```

Every provider is registered at construction and starts enabled. `Enabled`
is the configuration switch — `local` and `blob` are always on, `s3` follows
its config. It gates new writes only: an existing key always resolves.
`Ready` is the provider's cheap self-report and is independent of `Enabled`:
`Storage.Ready()` filters only readiness, while `UploadStorages` applies
`Enabled && Ready && CapWrite` as business policy. `/storages` lists every
registered mount with both flags.

Sentinels (mapped to `apierror` only in the HTTP/service layer):

```go
var (
    ErrInvalidKey
    ErrFSNotFound
    ErrUnsupported
    ErrNotFound
    ErrInvalidRange
    ErrRangeNotSatisfiable
)
```

A `Key` is opaque to the manager: it is never parsed, split, or prefixed. An
empty key fails with `ErrInvalidKey`; an unknown `storageID` fails with
`ErrFSNotFound` before any provider is touched. Bytes are always addressed by
the pair `(storageID, key)`.

Lifetime: a returned `Object.Body` belongs to the caller until closed. The
manager never closes it. The FS set is fixed at boot; a future hot swap must
drain in-flight operations before `Close` on the old instance.

## 6. Identity: one File, two kinds

`entity.File` is the only address carrier. A File is either **managed**
(bytes in a mount) or **linked** (an upstream URL):

| Field | Managed | Linked |
|---|---|---|
| `Kind` | `"managed"` | `"linked"` |
| `StorageID` + `StorageKey` | required | empty |
| `URL` | empty | required absolute http(s) |
| `Size`, `Checksum` | actual | zero / empty |
| Delete | tombstone → sweep bytes → purge row | delete row immediately |

`File.Validate()` enforces the table; the database repeats it in a CHECK and
adds a partial unique index:

```sql
CHECK (
  (kind = 'managed' AND storage_id <> '' AND storage_key <> '' AND url = '')
  OR
  (kind = 'linked'  AND storage_id = '' AND storage_key = '' AND url <> ''
                    AND size = 0 AND checksum = '')
)
CREATE UNIQUE INDEX files_live_key ON files (storage_id, storage_key)
  WHERE kind = 'managed' AND deleting_at IS NULL;
```

There is no `visibility` column. Read authority comes from `file_owners`:
uploader-only for uploads, the Echo's visibility for Echo attachments, and
public for avatars/system files. Storage never learns either the owner or
the URL policy.

The table (`0001_files.sql`, extended by `0007` pagination and `0011`
owners) owns `DeletingAt`, `PurgeAt`, `GCLeaseUntil`, `Version`, and the
live-key index. `latest/LATEST.sql` is the fresh-install schema and must
match replaying every numbered migration; `internal/db/migrate_test.go`
compares `sqlite_master`.

## 7. Lifecycle

Upload (server-side streaming):

1. Authorize `FileCreate`; resolve the named mount; reject disabled or
   non-writable mounts.
2. Enforce `MaxObjectSize` when advertised; sniff at most 512 bytes to
   detect MIME if the client sends no usable type.
3. `storage.Put` assigns the key and writes bytes.
4. Insert the File row as active managed. If the insert fails, best-effort
   delete the object; a crash between Put and Insert can leave an orphan
   because no provider supports List.

Linked:

1. Authorize `FileCreate`; validate absolute http(s) URL, host present, no
   userinfo, ≤4096 bytes.
2. Derive MIME from `Content-Type` or the URL path; insert the File row
   active linked. No storage call.

Read: resolve UUID → active File → `file_owners` authorization → linked
returns `Object{URL}` (302); managed calls `storage.Get` (stream, Range
supported).

Delete: linked deletes the row; managed tombstones (`DeletingAt`, `PurgeAt`
= now + 24h), the sweep deletes bytes by the stored key, then purges the row.
A failed byte delete is retried by the same sweep. No state is unreachable.

`Sweep` claims batches under `GCLeaseUntil` (10 min lease, 100 rows), skips
rows whose bytes are already gone, and only then deletes the row.

## 8. Providers

| Provider | Capabilities | Notes |
|---|---|---|
| LocalFS | Read, Write, Delete, Stat | stdlib `os`/`io/fs`; layout `ab/cd/<opaque>.bin` (2-level hex fanout); `Put` writes a temp file then renames |
| S3FS | Read, Write, Delete, Stat | AWS SDK v2; any S3-compatible endpoint; flat `<uuid>` keys; ETag quotes stripped; single `PutObject` (no multipart) |
| BlobFS | Read, Write, Delete, Stat | takes an opened `*sql.DB`; creates `storage_blob` at open; dialect selects DDL and `$n` binding |
| MemFS | Read, Write, Delete, Stat | `map[string]object` + `RWMutex`; test double |

All four are built; no provider offers presign, promote, or URL-write.

## 9. HTTP surface

| Route | Purpose |
|---|---|
| `POST /files/upload` | multipart managed upload (`file`, optional `storage_id`) |
| `POST /api/v1/files/links` | create a linked File (`url`, optional `name`, `content_type`) |
| `GET\|HEAD /files/{id}/content` | 302 for linked; stream for managed, Range supported |
| `GET /files/storages` | enabled, ready, writable mounts |
| `GET /storages` | all mounts with `enabled` and `ready` (admin) |

File metadata and JSON CRUD are served by the protobuf `/api/v1/files` API.
The service rejects unknown status filters; `active` and `deleting` are the
only values.

## 10. Decisions

| # | Decision | Class |
|---|---|---|
| D1 | Ownership is explicit (`file_owners`); read authority is never a File column. | irreversible (schema) |
| D2 | Managed deletion is tombstone-based; linked deletion is a row delete. | irreversible (data loss) |
| D3 | A managed key is immutable once referenced; credentials rotate, but bucket/endpoint/region changes are a migration. | irreversible (addressing) |
| D4 | Providers assign keys; business stores them as black boxes. | cheap |
| D5 | Every write names a mount; there is no server default. | cheap |
| D6 | Linked files carry a URL on the File row; there is no external mount and no URL indirection table. | cheap |
| D7 | No presigned reads or writes. Managed bytes are streamed through the server; linked URLs redirect. | cheap |
| D8 | MIME is sniffed, not trusted; client input is a hint. | cheap |
| D9 | No delegated-upload state machine: no pending rows, commit, promote, or reservation sweep. | reversible |

Explicitly not built: provider factory/registry, central key generator,
placement policy, List capability, multipart upload, `FileStatus` enum
(status is derived from `DeletingAt`). Resumable upload sessions are specified
in `file-upload.md`; they are a service-layer concern, not a storage
capability.

## 11. Scenarios

| Scenario | Path |
|---|---|
| list usable mounts | `handler → service.UploadStorages → storage.Ready()` → `Enabled && Ready && CapWrite` |
| list all mounts | `handler → service.Storages → storage.Mounts()` |
| managed upload | authz → `storage.Put` → insert active File |
| linked file | authz → validate URL → insert active File |
| view file | resolve → authorize owner → linked 302 / managed `storage.Get` |
| delete | linked `DeleteNow`; managed tombstone → sweep → `Delete` bytes → purge row |
| GC | `service.Sweep` claims due rows, deletes bytes, purges rows |
