# Settings and KV

Status: proposed. No settings or KV code exists yet.

This document defines how Ech0 stores runtime configuration and small internal
state. It is deliberately scoped to a single instance, a single process, and
SQLite. It is not a distributed configuration system.

## 1. Scope

The original WebUI exposes several kinds of "settings". They must not all use
the same persistence model:

| Surface | Kind | Storage |
|---|---|---|
| System, storage, OAuth2, passkey, comments, agent, embedding, snapshot schedule | Scalar configuration | Typed setting group |
| Access tokens, webhooks, connects, users, files | Collection resource | Domain table |
| Migration/export state, index state, short-lived cache | Internal state | `app_kv` |
| Dictionary | Product feature, not infrastructure | Deferred |

The main rule:

> One setting group is one row: a JSON object plus a revision. Collections are
> tables. Internal state is namespaced KV. No generic KV API backs the WebUI.

## 2. Decisions

- Use typed setting groups, not one generic key-value store for configuration.
- Store one group per row; never one row per field.
- Keep defaults in code. A missing row means "use defaults", not "write defaults".
- Use a monotonic `revision` per group for optimistic concurrency.
- Keep the desired state in an immutable in-memory snapshot.
- Make the setting service the only writer.
- Record whether the desired state has actually been applied.
- Keep access tokens, webhooks, connects, users, and files in domain tables.
- Keep bootstrap configuration in environment variables only.
- Do not build a dictionary module until a real product requirement exists.

## 3. Storage model

### 3.1 settings

```sql
CREATE TABLE settings (
    key              TEXT PRIMARY KEY,   -- setting.system
    value            TEXT NOT NULL,      -- JSON object, or an encrypted envelope
    revision         INTEGER NOT NULL DEFAULT 1,
    applied_revision INTEGER NOT NULL DEFAULT 0,
    apply_error      TEXT NOT NULL DEFAULT '',
    applied_at       INTEGER,
    updated_at       INTEGER NOT NULL,
    updated_by       TEXT NOT NULL DEFAULT ''
);
```

Rules:

- `key` is a stable group key such as `setting.system`.
- `value` is a JSON object. Secret-bearing groups may store an encrypted
  envelope instead; see section 8.
- `revision` increments on every successful write.
- `applied_revision` is the last revision that was successfully applied at
  runtime. Snapshot-only groups (`Hot=false`) set it equal to `revision` after
  commit.
- `apply_error` is the last apply failure, empty when healthy.
- A missing row is valid: defaults apply and the revision is `0`.
- The first write inserts with expected revision `0`; later writes compare and
  swap against the current revision.
- Do not materialize defaults during startup or migration.

Suggested keys:

```text
setting.system
setting.storage
setting.auth.oauth2
setting.auth.passkey
setting.comment
setting.agent
setting.embedding
setting.snapshot
```

### 3.2 app_kv

`app_kv` is for internal state only. It is not configuration storage.

```sql
CREATE TABLE app_kv (
    namespace  TEXT NOT NULL,       -- migration, embedding, job
    key        TEXT NOT NULL,
    value      TEXT NOT NULL,
    expires_at INTEGER,
    created_at INTEGER NOT NULL,
    updated_at INTEGER NOT NULL,
    PRIMARY KEY (namespace, key)
);

CREATE INDEX app_kv_expires_at ON app_kv (expires_at)
WHERE expires_at IS NOT NULL;
```

Use it for:

- one-time migration markers;
- the instance signing secret for sessions, CSRF, and similar tokens;
- embedding index state;
- job progress;
- short-lived cache entries.

The instance signing secret is generated on first boot if missing, stored under
`system/instance_secret`, and used for HMAC/JWT signing. It is not the settings
encryption key; a database leak must not reveal the key that decrypts other
database values.

Do not use `app_kv` for site settings, OAuth2, S3, SMTP, agent, or embedding
configuration. Do not expose generic KV CRUD over HTTP.

### 3.3 Domain tables

Keep collection resources relational:

- `access_tokens`
- `webhooks`
- `connects`
- `users`
- `files`

They need identity, uniqueness, ordering, joins, and pagination. JSON settings
would lose all of that.

## 4. What is not a setting

The following are not scalar configuration and must not be added to `settings`:

- access tokens;
- webhooks;
- connect records;
- users and sessions;
- uploaded files;
- migration and export jobs;
- arbitrary user-defined dictionaries.

If a dictionary feature is added later, model it as a domain table
(`dictionary_type`, `dictionary_item`), not as a generic KV namespace.

## 5. Go structure

```text
internal/
  config/
    config.go

  secret/
    cipher.go        // AES-GCM envelope, keyring, key bootstrap
    instance.go      // instance signing secret generation/validation

  setting/
    reconciler/      // drains the reconcile queue, no business rules
    spec.go          // Spec[T], Hot
    registry.go      // static group registration
    snapshot.go      // immutable desired-state snapshot
    codec.go         // JSON encode/decode, optional secret.Cipher
    specs.go         // defaults, Normalize, Validate

  repository/
    setting.go       // raw rows, revision CAS, apply status
    kv.go            // app_kv internal state, TTL

  service/
    setting.go        // only writer, reconcile queue, no goroutine
    setting_update.go // merge, CAS, commit

  storage/
    provider/s3/
      apply.go        // Mount/Apply: setting.Storage -> S3 mount

Long-running components belong to the setting domain, not `service`:
`setting/reconciler` owns the queue's lifetime, `service` owns the state machine,
and `app.New` constructs both and bootstraps interrupted rows before serving.
Provider-specific runtime transitions stay in their provider package.

Keep `specs.go` in `internal/setting` initially: splitting specs into a
subpackage too early creates import cycles between `Spec`, `registry`, and the
concrete specs.

Keep `internal/service` flat: one domain, one file prefix (`setting.go`,
`setting_update.go`). Split a service into a subpackage only when it needs a
separate dependency boundary, not just because it has multiple files.

Services depend on concrete repositories (`*repository.Settings`,
`*repository.Files`). Do not define a repository interface for a second
implementation that does not exist; tests use the real SQLite repository.

### 5.1 Spec

```go
type Spec[T any] struct {
    Key       string
    Default   func() T
    Normalize func(*T)
    Validate  func(T) error
    Encrypted bool
    Hot       bool // true when a runtime applier must run
}
```

`Spec` describes validation and runtime behavior. It does not contain SQL,
GORM tags, or HTTP details.

### 5.2 Snapshot

The snapshot is an immutable cache of the database desired state:

- built at startup from `settings`, with defaults for missing groups;
- carries the revision of each group;
- replaced atomically after a successful write;
- published monotonically per group: a snapshot with a revision less than or
  equal to the current revision is stale and must not replace it;
- read directly by business code;
- never mutated by callers.

Expose a read-only `Reader` to business code and a `Publisher` only to the
setting service. Do not let handlers call `Registry.Replace`.

The snapshot is desired state, not applied state. A group can have
`revision > applied_revision` after a failed apply. A stale
publish is not a write failure: the database commit already succeeded, so the
publisher logs it and leaves the newer snapshot in place.

## 6. Reads and writes

### 6.1 Reads

- Business reads: `Registry.Snapshot()`, no database access.
- Admin settings read: setting service reads the repository, so it returns the
  current revision and apply status.
- Public settings read: filtered view of the snapshot, never secrets.

### 6.2 Write path

```text
authorize
  -> repository load current row and revision
  -> merge request DTO, preserving omitted secrets
  -> normalize
  -> validate
  -> database CAS
  -> commit
  -> publish desired snapshot (monotonic per group)
  -> enqueue reconcile for the group
  -> return revision, applied_revision, status
```

Rules:

- Perform the CAS in SQL, not only in Go.
- Do not perform network I/O inside the database transaction.
- Do not roll back desired state when apply fails.
- Reconcile is serialized per group and coalesces queued work. It always
  applies the latest desired revision, not an arbitrary older one.
- A stale snapshot publish is a no-op, not a `409`; the write already committed.
- Return the new revision, `applied_revision`, and a derived `status`.
- On CAS conflict return `409`; on a missing expected row return `404`.
- Do not retry conflicts automatically on the server. The client must refetch
  and retry with the new revision.

### 6.3 Hot groups

| Group | Hot | Notes |
|---|---|---|
| `setting.system` | no | Replace snapshot; no runtime side effect. |
| `setting.storage` | yes | Rebuild the S3 mount; existing `s3/` keys keep resolving. |
| `setting.auth.oauth2` | no | Applier not wired yet. |
| `setting.auth.passkey` | no | Applier not wired yet. |
| `setting.comment` | no | Read from the snapshot on each comment request. |
| `setting.agent` | no | Applier not wired yet. |
| `setting.embedding` | no | Index rebuild is a separate job. |
| `setting.snapshot` | no | Scheduler not wired yet. |

A group is `Hot=true` only when an applier is registered before
`app.New` returns. A hot row with no applier fails reconcile: at startup
that fails the process, at runtime it becomes `failed` with `ErrNoApplier`.

`setting.storage` is hot-applied through `storage/provider/s3.Mount/Apply`,
registered by `app.registerAppliers`. The provider constructs an `s3.FS` from
the desired value and calls `storage.Storage.SetFS`.
Disabling keeps the existing mount registered but stops new reservations, so
already stored `s3/` objects remain readable. A failed S3 construction leaves
the previous mount in place and records `apply_error`.

At startup, reconcile hot groups whose `applied_revision < revision`. Snapshot-
only rows are marked applied without an applier. If a hot group such as storage
fails to apply at startup, record `apply_error` and fail startup.

### 6.4 Reconcile invariants

The write path is not "commit and call `Reload`". It is a per-group reconcile
loop:

```text
commit desired revision
  -> publish snapshot monotonically
  -> reconcile serially per group
  -> CAS applied_revision
```

Invariants:

1. Revision is per group. There is no global settings revision.
2. Snapshot publication is monotonic. If `next.revision <= current.revision`,
   keep the current snapshot and do not return `409`; the write already
   committed.
3. One reconcile worker per group. It coalesces queued work and always applies
   the latest desired revision. Do not run two applies for the same group
   concurrently.
4. Capture the desired revision before apply. After success, update status only
   if the row still has that revision:

   ```sql
   UPDATE settings
   SET applied_revision = ?, apply_error = '', applied_at = ?
   WHERE key = ? AND revision = ?;
   ```

   Zero rows affected means a newer desired revision exists; do not mark the
   old revision applied. Reconcile the newer one.

5. A failed apply uses the same guard:

   ```sql
   UPDATE settings
   SET apply_error = ?
   WHERE key = ? AND revision = ?;
   ```

   A stale apply failure must not overwrite the status of a newer revision.
   Clear `apply_error` when a newer revision commits; it describes the current
   desired revision only.

6. Apply is idempotent: build the new runtime, swap it in, then close the old
   one. A crash between apply and status update must be safe to retry.
7. `Hot=false` marks `applied_revision = revision` after commit using the same
   CAS. `Hot=true` uses the worker.
8. `status` is derived, not stored:
   - `failed`: `apply_error != ''`;
   - `applied`: `applied_revision == revision`;
   - `pending` / `applying`: the worker has not completed the latest revision.
9. A manual reconcile does not bump `revision`:
   `POST /api/v1/settings/{group}/reconcile`.

Concurrent updates must converge to the highest revision:

```text
A commits revision 6
B commits revision 7
B publishes revision 7
A publishes revision 6   -> rejected as stale
worker applies revision 7 (or finishes 6, then applies 7)
A's applied CAS for 6    -> 0 rows, ignored
final snapshot/runtime   -> revision 7
```

A global lock is not required. Per-group serialization is enough, and it keeps
unrelated settings groups independent.

## 7. API

The wire contract is `proto/api/settings.proto`. The generated grpc-gateway
handler is registered by `internal/server/api`; there is no hand-written
settings HTTP server. `SettingService` is composed into `APIService`;
`internal/handler/settings.go` only translates protobuf messages to its calls.

Expose one resource per group, not a generic settings document:

```text
GET   /api/v1/settings:public
GET   /api/v1/settings/system
PATCH /api/v1/settings/system
PUT   /api/v1/settings/system
GET   /api/v1/settings/storage
PATCH /api/v1/settings/storage
PUT   /api/v1/settings/storage
GET   /api/v1/settings/oauth2
PATCH /api/v1/settings/oauth2
PUT   /api/v1/settings/oauth2
GET   /api/v1/settings/passkey
PATCH /api/v1/settings/passkey
PUT   /api/v1/settings/passkey
GET   /api/v1/settings/comment
PATCH /api/v1/settings/comment
PUT   /api/v1/settings/comment
GET   /api/v1/settings/agent
PATCH /api/v1/settings/agent
PUT   /api/v1/settings/agent
GET   /api/v1/settings/embedding
PATCH /api/v1/settings/embedding
PUT   /api/v1/settings/embedding
GET   /api/v1/settings/snapshot
PATCH /api/v1/settings/snapshot
PUT   /api/v1/settings/snapshot
POST  /api/v1/settings/{group}/reconcile
```

The update body is the group object itself, not a wrapper:

```json
{"bucket":"ech0","region":"us-east-1"}
```

Clear a secret through the query string so the body stays a pure value object:

```text
PATCH /api/v1/settings/storage?clear_secret=true
PATCH /api/v1/settings/storage?clear_secrets=secret_key
```

`reconcile` is the explicit retry path. It does not change `revision`; it asks
the group worker to converge the current desired revision.

Every get, update, and reconcile returns a `SettingGroup`:

```json
{
  "key": "setting.storage",
  "value": {"bucket":"ech0","secret_key":""},
  "revision": "7",
  "appliedRevision": "6",
  "status": "pending",
  "hasSecret": true,
  "secretSet": {"secret_key": true},
  "applyError": ""
}
```

Proto JSON uses lowerCamelCase for message fields and encodes `int64` as a
string. The group value is a `google.protobuf.Struct`: the group schema stays in
`internal/setting`, and the transport does not need a new proto message for
every field.

`status` is derived, not stored: `applied`, `pending`, `applying`, or
`failed`. Do not return only `applied: false`; it cannot distinguish a failed
apply from a pending apply.

Use per-group permissions such as `setting.storage:write`. Do not introduce a
single `settings:write` scope.

## 8. Secrets

Secret fields are write-only in the API:

- GET returns `hasSecret: true` or `secretSet`, never plaintext.
- An omitted or empty field keeps the existing secret.
- An explicit `clear_secret=true` query parameter removes it.
- Never use `"******"` as a value that can be written back.
- Never log secrets, request bodies containing secrets, or decrypted values.

### 8.1 At-rest encryption (proposed)

Recommended v1: encrypt secret-bearing setting groups as a whole with
AES-256-GCM.

- Key: 32 bytes, resolved from `ECH0_SECRET_KEY`, `ECH0_SECRET_KEY_FILE`, or an
  auto-generated `data/secret.key`.
- Envelope: `enc:v1:<kid>:<base64url(nonce || ciphertext || tag)>`.
- `kid` is a short public key identifier, for example the first 8 hex
  characters of SHA-256(key). It is not secret.
- Nonce: 12 random bytes per write.
- AAD: `ech0:settings:v1:<kid>:<group-key>` to bind ciphertext to its key and
  group.
- Encrypt after JSON encoding, decrypt before JSON decoding.
- Keep plaintext only in memory, in the typed snapshot.
- A missing key is an error for encrypted groups; do not silently fall back to
  plaintext.

Whole-group encryption is recommended for v1 because it needs no reflection or
per-field tags, and the number of secret-bearing groups is small. Field-level
encryption is a later option if operators need to inspect non-secret fields in
the database.

### 8.2 Key management

Settings encryption works without manual configuration:

1. If `ECH0_SECRET_KEY` is set, use it.
2. Otherwise, if `ECH0_SECRET_KEY_FILE` is set, read that file; a missing
   explicitly configured file is an error.
3. Otherwise, read `$ECH0_DATA_PATH/secret.key`. If it does not exist, generate
   32 random bytes, write it with mode `0600`, fsync it, and continue.

The generated key is outside the database, so copying the database alone does not
copy the key. It is still inside the data directory, so a full data-directory
backup includes both. Document that the key must be backed up separately if the
backup scope includes it; use `ECH0_SECRET_KEY_FILE` to move it outside the data
directory for stronger separation.

Rules:

- Prefer a secret file (`ECH0_SECRET_KEY_FILE`, mode `0600`) over an environment
  variable when the deployment supports it.
- Never store the encryption key in the database, the repository, or the same
  backup as the database.
- Generate the key with a CSPRNG: `openssl rand -base64 32`.
- Backups must include the key separately; losing it makes encrypted settings
  unrecoverable.
- The envelope reserves `kid` for rotation. A future rotation can use a primary
  key plus a previous key, then re-encrypt all encrypted rows offline.
- V1 does not implement rotation. It must not silently try random keys.

Do not reuse the settings encryption key as the instance signing secret:

- the signing secret lives in `app_kv` and may be in a database backup;
- the encryption key must not be in a database backup;
- compromise of one must not compromise the other.

### 8.3 Secret cipher boundary

Keep the encryption boundary small and concrete:

```go
package secret

type Config struct {
    Key     string
    KeyFile string
    DataDir string
}

type Cipher struct {
    // primary key and optional previous keys
}

func LoadOrCreate(cfg Config) (*Cipher, error)

func (c *Cipher) Seal(plaintext []byte, aad string) (string, error)
func (c *Cipher) Open(envelope string, aad string) ([]byte, error)
```

- `Cipher` is a concrete type. Do not define an interface until a second
  backend (for example KMS) actually exists. `setting.Codec` holds
  `*secret.Cipher`.
- `LoadOrCreate` implements the resolution order in §8.2: explicit key, explicit
  file, default file, generate the default file.
- `Seal` and `Open` own the envelope, `kid`, nonce, and AAD. The codec only
  passes plaintext and the setting group key.
- Use the standard library (`crypto/aes`, `crypto/cipher`, `crypto/rand`,
  `encoding/base64`). Do not add a third-party crypto dependency.
- Test with a fixed key and real AES-GCM; no mock cipher is needed.

Bootstrap order is part of the contract:

```text
config
  -> db.Open
  -> schema migrations (settings, app_kv)
  -> secret.LoadOrCreateInstanceSecret(app_kv)
  -> secret.LoadOrCreate(cfg)
  -> setting.Codec
  -> settings data migrations
  -> load typed snapshot
  -> build services
  -> build graph
  -> App.Run starts server and settings reconciler
```

`app_kv.GetOrCreate` performs `INSERT ... ON CONFLICT DO NOTHING` and re-reads
the row, so concurrent startup and restarts converge on one value. An existing
value with the wrong length is an error; rotate the instance secret explicitly,
which invalidates sessions.

The instance signing secret may be auto-generated in `app_kv` (the Memos
pattern). It is a signing secret, not the settings encryption key, and must not
be reused for encryption.

### 8.4 Not the same as hashing

- Setting secrets are reversible and use encryption.
- Access tokens are not reversible; store a hash and show the token once.
- User passwords use a password hash (Argon2id or bcrypt), never encryption.
- TLS protects secrets in transit; encryption at rest does not replace it.

### 8.5 Deferred decisions

- Default key location is `$ECH0_DATA_PATH/secret.key` for v1. Use
  `ECH0_SECRET_KEY_FILE` when the key must live outside the data directory.
- Rotation is reserved via `kid` but not implemented in v1.
- Field-level encryption is not planned; whole-group encryption is the v1
  boundary.

## 9. Compatibility

This is a rewrite of an existing project. Choose one policy before release:

1. fresh install only, with an explicit breaking change; or
2. a one-time legacy importer from the old `keyvalue` rows and domain tables.

Prefer option 2. Import old settings through `Restore` semantics (normalize,
skip strict business validation), map old domain tables to the new schema, and
write a `legacy_import_v1` marker. Do not keep the old GORM KV model as a
runtime abstraction.

## 10. Non-goals

- Generic KV CRUD exposed to clients.
- One table column per setting field.
- One giant settings row for the whole application.
- Environment variables overriding database settings at runtime.
- Multi-instance cache invalidation or distributed locks.
- A dictionary module without a concrete product use case.

## 11. Implementation order

1. Add `0002_settings.sql` and update `LATEST.sql` with the covered version.
2. Add `app_kv` and the auto-generated `system/instance_secret` bootstrap.
3. Add `internal/secret.Cipher` with key resolution, envelope, AAD, and tests.
4. Add `Spec[T]`, registry, snapshot, and codec tests.
5. Add the SQLite repository with CAS and missing-row behavior.
6. Add the setting service with authz, DTO merge, and secrets.
7. Add the monotonic snapshot publisher, per-group reconcile worker, and derived
   apply status.
8. Ship `setting.system` first and validate the full read/write/reconcile path.
9. Add storage, auth, comment, agent, embedding, and snapshot groups.
10. Add startup reconciliation and hot appliers.
11. Add the legacy importer.
12. Add other `app_kv` namespaces only when a real internal state requirement
    appears.

## 12. Acceptance

- Missing rows return defaults without writing them.
- Adding a field needs no SQL migration.
- Bad stored JSON has a defined startup behavior.
- Two concurrent updates produce one success and one `409`.
- First insert with revision `0` works.
- Concurrent update and apply race cannot roll the snapshot or runtime back to
  an older revision; final state converges to the highest revision.
- A stale snapshot publish is a no-op and does not return `409`.
- A stale apply cannot overwrite `applied_revision`; the CAS matches zero rows
  and the newer desired revision is reconciled.
- `POST /settings/{group}/reconcile` retries the current revision without
  incrementing it.
- `status` distinguishes `applied`, `pending`, `applying`, and `failed`; it is
  derived, not stored.
- Apply is idempotent across a crash between runtime swap and status update.
- Apply failure leaves desired state committed and reports the failure.
- Secrets survive an empty update, can be explicitly cleared, and never appear
  in logs or GET responses.
- First boot creates `system/instance_secret` and `data/secret.key` without
  manual configuration, and logs neither value.
- A database-only copy without the key fails closed for encrypted groups.
- An explicitly configured missing key file fails startup; a missing default
  key file is generated once.
- Snapshot slices and maps cannot be mutated by callers.
- `LATEST.sql` matches a full migration replay.
- A legacy import is idempotent.
