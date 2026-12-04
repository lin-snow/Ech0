# Webhook

Status: implemented for the P0 slice: endpoint storage, the external envelope,
signing, delivery, the management API, and the egress guard. Echo write-path
producers remain deferred; the dispatcher and its tests are the current proof.
This document is the contract implementation follows.

Scope: outbound HTTP webhooks for Echo events — endpoint storage, the external
JSON envelope, signing, delivery, retries, the management API, and the security
boundary.

Out of scope: inbound webhooks, durable/at-least-once delivery, cross-process
fan-out, per-user ownership, and delivery history. [Events](events.md) remains
the authority for the bus; this document adds a subscriber, it does not change
the bus.

## 1. Decisions

1. A webhook is an edge adapter, not a bus feature. `internal/webhook` is a
   `bus.Subscriber`; the bus still has no HTTP, retry, or persistence.
2. The external wire contract is a proto message in `proto/event/event.proto`.
   Internal `event.*` structs are mapped at the boundary and never serialized.
3. Webhook endpoints are a domain table, not a settings group. They are a
   collection resource with their own lifecycle, secret, and status.
4. Delivery is best-effort. The in-process queue is bounded, retries are
   in-process, and a restart drops pending work. There is no delivery table in
   v1 because a non-transactional one would imply a guarantee it cannot keep.
5. `webhook-id` is stable for one event across every endpoint and retry. It is
   the receiver's idempotency key.
6. Signing follows [Standard Webhooks](https://www.standardwebhooks.com/): a
   `whsec_` secret and `webhook-id`, `webhook-timestamp`, `webhook-signature`.
7. One ingress and one FIFO worker per endpoint. Slow or failing endpoints are
   isolated; no endpoint can block a request or another endpoint.
8. Secrets are sealed at rest with `internal/secret.Cipher`, returned once on
   create or rotate, and never revealed by a read endpoint.
9. The v1 catalog is Echo only. Adding an event means a proto projection, a
   catalog entry, and a golden test; it is not automatic because a new internal
   event appears.

## 2. Boundary

```
EchoService ──Notify──► bus ──typed echo.*──► Dispatcher ──► per-endpoint queue ──► Sender ──► receiver
                                                    │
                                                    └── registry snapshot (webhooks table)
```

Rules:

1. Producers use `Notify`, never `Emit`, for an event a webhook may observe. A
   webhook must not make a request fail because its queue is full.
2. The subscriber handler performs no network I/O, no database read, and no
   protobuf marshal. It only offers the event to the dispatcher.
3. The dispatcher reads an immutable in-memory registry. A webhook CRUD call is
   the only writer, and it replaces the snapshot after the database commit.
4. The API service owns validation and configuration writes; it replaces the
   registry only after the database commit. The dispatcher owns delivery and
   never writes configuration.
5. `events.md` lists webhooks as out of scope for the bus. That remains true:
   the bus does not know HTTP exists; `internal/webhook` is just a subscriber.

## 3. Wire contract

### 3.1 Envelope

`proto/event/event.proto` defines one envelope. It is the only JSON a receiver
parses; `api.proto` messages are not reused.

```proto
syntax = "proto3";

package ech0.event.v1;

option go_package = "github.com/lin-snow/ech0/proto/gen/event;eventpb";

import "google/protobuf/struct.proto";
import "google/protobuf/timestamp.proto";

message Envelope {
  // evt_<uuidv7 body>; stable for this event across endpoints and retries.
  string id = 1;
  // echo.created, echo.updated, echo.deleted, comment.created,
  // comment.status.updated, comment.deleted, webhook.test.
  string type = 2;
  // Envelope schema version. Additive fields keep 1.
  uint32 version = 3;
  google.protobuf.Timestamp occurred_at = 4;

  oneof payload {
    EchoCreated echo_created = 10;
    EchoUpdated echo_updated = 11;
    EchoDeleted echo_deleted = 12;
    CommentCreated comment_created = 20;
    CommentStatusUpdated comment_status_updated = 21;
    CommentDeleted comment_deleted = 22;
    WebhookTest webhook_test = 99;
  }
}

message EchoCreated { Echo echo = 1; }
message EchoUpdated { Echo echo = 1; }
message EchoDeleted { string id = 1; }

message Echo {
  string id = 1;
  string author_id = 2;
  string content = 3;
  string layout = 4;
  string visibility = 5;
  repeated Attachment attachments = 6;
  repeated string tag_ids = 7;
  Extension extension = 8;
  google.protobuf.Timestamp created_at = 9;
  google.protobuf.Timestamp updated_at = 10;
  uint64 version = 11;
}

message Attachment {
  string file_id = 1;
  int32 position = 2;
}

message Extension {
  string type = 1;
  int32 schema_version = 2;
  google.protobuf.Struct payload = 3;
}

message WebhookTest {
  string webhook_id = 1;
  string message = 2;
}
```

Semantics:

1. `id` is allocated once per observed event, before fan-out. Every endpoint
   and every retry sees the same value.
2. `type` is the event's stable external name, not its Go type. It is also the
   value stored in an endpoint's `events` filter.
3. `occurred_at` is the domain time: `Echo.CreatedAt` for created,
   `Echo.UpdatedAt` for updated. For deleted, the internal event carries the
   pre-delete aggregate rather than a deletion instant; use the envelope build
   time.
4. Created and updated carry a full snapshot. Deleted carries only the id; a
   receiver removes by id. It does not need the old content.
5. The projection intentionally omits usernames, storage keys, checksums, and
   reaction counts. `author_id` is the reference; consumers resolve the rest
   through the API.
6. `EmitUnpopulated` is false. Absent optionals, empty repeated fields, and a
   nil extension are omitted. `protojson` uses lowerCamel JSON names; `uint64`
   is a JSON string.
7. The signature covers the exact bytes sent. JSON object key order is not a
   contract; receivers verify the body they received, not a re-marshaled one.

Example:

```json
{
  "id": "evt_01jq8m5r7k3f9x2c4v6b8n0p",
  "type": "echo.created",
  "version": 1,
  "occurredAt": "2026-12-02T12:34:56.789Z",
  "echoCreated": {
    "echo": {
      "id": "echo_01jq8m5r7k3f9x2c4v6b8n0p",
      "authorId": "user_01jq8m5r7k3f9x2c4v6b8n0p",
      "content": "hello",
      "layout": "waterfall",
      "visibility": "public",
      "attachments": [{"fileId": "file_01jq8m5r7k3f9x2c4v6b8n0p", "position": 0}],
      "tagIds": ["tag_01jq8m5r7k3f9x2c4v6b8n0p"],
      "createdAt": "2026-12-02T12:34:56.789Z",
      "updatedAt": "2026-12-02T12:34:56.789Z",
      "version": "1"
    }
  }
}
```

### 3.2 Catalog

| Type | Internal event | Payload |
| --- | --- | --- |
| `echo.created` | `event.EchoCreated` | full Echo snapshot |
| `echo.updated` | `event.EchoUpdated` | full Echo snapshot |
| `echo.deleted` | `event.EchoDeleted` | id only |
| `comment.created` | `event.CommentCreated` | approved public comment; no email, IP hash, user agent, or moderation status |
| `comment.status.updated` | `event.CommentStatusUpdated` | id, Echo id, status, version, timestamp |
| `comment.deleted` | `event.CommentDeleted` | id and Echo id only |
| `webhook.test` | none; API-only probe | test message |

`webhook.test` is never published on the bus and is not a valid value in an
endpoint's `events` filter. The catalog lives in `internal/webhook/catalog.go`
and is the single source for API validation and the golden test.

Adding an event:

1. Add a payload message and `oneof` field to `Envelope`.
2. Add a mapper case and a `bus.Registration` in the dispatcher.
3. Add the type to the catalog and its golden JSON fixture.
4. Existing endpoints do not receive the new type until their `events` array
   includes it. That is deliberate: a receiver's contract changes only when
   the admin changes it.

### 3.3 Versioning

`version` is the envelope schema version. Additive fields and new optional
payload fields keep version 1. A breaking shape change either bumps `version`
or introduces a new `type`; v1 does not change an existing type's meaning.
Unknown JSON fields are ignored by proto3 receivers. Unknown `type` values are
ignored by receivers that route on type.

## 4. Storage

### 4.1 Schema

`0009_webhooks.sql`, mirrored into `latest/LATEST.sql` (the replay test checks
that they match):

```sql
CREATE TABLE webhooks (
  id              TEXT PRIMARY KEY,              -- UUID canonical string
  name            TEXT NOT NULL CHECK (name <> ''),
  url             TEXT NOT NULL CHECK (url <> ''),
  secret          TEXT NOT NULL,                 -- AES-GCM envelope
  events          TEXT NOT NULL CHECK (json_valid(events)),
  enabled         INTEGER NOT NULL DEFAULT 1 CHECK (enabled IN (0, 1)),
  last_status     TEXT NOT NULL DEFAULT ''
                    CHECK (last_status IN ('', 'success', 'failed')),
  last_error      TEXT NOT NULL DEFAULT '',
  last_attempt_at INTEGER,                       -- unix nanos; NULL = never
  version         INTEGER NOT NULL DEFAULT 1 CHECK (version >= 1),
  created_at      INTEGER NOT NULL,
  updated_at      INTEGER NOT NULL
);

CREATE UNIQUE INDEX webhooks_name ON webhooks (lower(name));
```

Notes:

1. `id` follows the entity convention: typed `WebhookID` with a `webhook_`
   prefix at the API edge, canonical UUID in the row. Allocate it before
   sealing the secret so the AAD can bind the ciphertext to the row.
2. `events` is a JSON array of exact catalog strings, for example
   `["echo.created","echo.deleted"]`. It is not a wildcard and not a join
   table; endpoint counts are bounded and filtering happens in memory.
3. `secret` holds the `Cipher.Seal` envelope, with AAD `webhook:<id>`. It is
   never returned by a read RPC and never logged.
4. `last_status`, `last_error`, and `last_attempt_at` are operational
   denormalization. A status write touches only these columns; it does not bump
   `version` or `updated_at`.
5. A status write after a concurrent delete affects zero rows and is ignored.
6. There is no delivery table. Logs plus `last_*` are the v1 debugging surface.
   See [§11](#11-deferred-durable-delivery) for the outbox boundary.

### 4.2 Entity

```go
type Webhook struct {
    entity.Mutable[WebhookID]

    Name    string
    URL     string
    Secret  string   // sealed envelope; never JSON
    Events  []string // exact catalog types
    Enabled bool

    LastStatus    string
    LastError     string
    LastAttemptAt *time.Time
}
```

The registry snapshot holds values, not pointers. The service clones `Events`
on write, and nothing mutates a snapshot after it is published. `WebhookID`
uses the existing `entity` UUIDv7/prefix machinery.

### 4.3 Registry

The dispatcher must not query `webhooks` for every event. `internal/webhook`
owns a snapshot:

- `Load(ctx)` at startup reads every row once. A load failure aborts `app.New`;
  an empty table is a valid empty snapshot.
- `Enabled()` returns the current immutable list. `Get(id)` returns one value
  plus an `ok` flag.
- `Replace(endpoints)` is called by `WebhookService` after a successful
  create, update, delete, or rotate. It clones the slice and stores it with an
  atomic pointer.
- Single-process assumption: this snapshot is authoritative for this process.
  A second process writing the same database would need an invalidation
  mechanism; that is not supported in v1.

## 5. Delivery

### 5.1 Ingress

```go
func (d *Dispatcher) Registrations() []bus.Registration {
    return []bus.Registration{
        bus.On(d.acceptEchoCreated),
        bus.On(d.acceptEchoUpdated),
        bus.On(d.acceptEchoDeleted),
    }
}
```

`accept*` is synchronous and deliberately tiny:

```go
select {
case d.ingress <- evt:
    return nil
default:
    d.log.Warn("webhook ingress full; event dropped", ...)
    return nil
}
```

The ingress channel holds about 256 events. It never blocks the publisher. A
full ingress drops the newest event and logs it; `Notify` has no error path, and
returning an error here would only turn event delivery into request failure.

The handler does not build the envelope. If no endpoint subscribes, the
dispatcher drops the event without marshaling anything.

### 5.2 Dispatcher

One loop owns the registry snapshot, worker map, and envelope construction:

1. Receive an event from ingress.
2. Resolve the matching enabled endpoints from the registry. If none, stop.
3. Type-switch to the proto projection, allocate the event id, set
   `occurred_at`, and marshal the envelope once with `protojson`.
4. For each endpoint, enqueue a delivery containing the endpoint id, event id,
   type, and body bytes. The body is shared; each endpoint signs it with its own
   secret and its own attempt timestamp.

Envelope marshaling failure is a programming error: log it and drop the event.
An unknown event type is also a programming error; the catalog test should make
it unreachable.

### 5.3 Per-endpoint worker

Each active endpoint gets one worker and one FIFO queue:

| Property | Value | Reason |
| --- | --- | --- |
| queue capacity | 128 | absorbs a burst without unbounded memory |
| overflow | drop newest | a slow receiver must not block the dispatcher |
| concurrency | 1 per endpoint | preserves per-endpoint order |
| idle lifetime | 10 minutes | bounds goroutines as endpoints change |
| shutdown grace | 5 seconds | fits the process shutdown budget |

A worker is created lazily when the first delivery for an endpoint is
enqueued, and exits after its queue has been idle for the idle lifetime. The
dispatcher loop owns the map; a worker that finds its endpoint deleted,
disabled, or no longer subscribed discards remaining work and exits. The worker
signals the loop on exit so the map does not retain dead entries.

Per-endpoint order is the order the dispatcher accepted events, not the order
the database committed them across independent requests. There is no global
order across endpoints, and no ordering guarantee between different entities.

Retries block that endpoint's queue: a failing receiver delays its own later
events. That is the price of a simple FIFO and is acceptable for a timeline.
It never blocks another endpoint or the bus.

### 5.4 HTTP attempt

- `POST` the exact body bytes, `Content-Type: application/json`,
  `User-Agent: Ech0-Webhook/1`.
- `webhook-id`: envelope id.
- `webhook-timestamp`: Unix seconds, fresh for each attempt.
- `webhook-signature`: `v1,<base64(HMAC-SHA256(key, id + "." + timestamp + "." + body))>`.
- Per-attempt timeout: 10 seconds. The client has connect, TLS handshake, and
  response-header timeouts; the request context is the hard deadline.
- Success: any 2xx, including 204. Drain and discard at most 4 KiB of the
  response body, then close it.
- Failure: 3xx, other 4xx, network errors, TLS errors, and timeouts.
- Retryable: network errors, timeouts, 408, 425, 429, and 5xx.
- Non-retryable: other 4xx and every 3xx. Redirects are not followed; a
  receiver that redirects is misconfigured.
- Attempts: four total. Backoff before attempts 2–4 is 1s, 2s, 4s with full
  jitter, capped at 10s. A valid `Retry-After` (seconds or HTTP date) replaces
  the computed delay, capped at 30s.
- `webhook-timestamp` changes per attempt; `webhook-id` and the body do not.
  A receiver that deduplicates by id handles a retry correctly.

The sender owns a `*http.Client` built on `internal/egress`. It creates a new
request for every attempt from the same body bytes, so a retry cannot reuse a
consumed body.

### 5.5 Status

After the terminal attempt, one update records:

- `last_status`: `success` or `failed`.
- `last_error`: empty on success; otherwise a short class such as
  `http 500`, `timeout`, or `network`. Never the full URL, response body, or
  secret.
- `last_attempt_at`: the terminal attempt's finish time.

There is no per-attempt database write. Queue drops, endpoint deletion, and
shutdown cancellations are logged but do not write a synthetic failure status.
A test delivery does not update `last_*`.

### 5.6 Shutdown

`Dispatcher` implements `bus.Draining`:

```go
func (d *Dispatcher) Stop() // stop accepting ingress
func (d *Dispatcher) Wait() // drain, then cancel after 5s
```

`eventRuntime.Stop` closes the bus first, so no handler can send after `Stop`
begins. `Stop` closes ingress; the loop drains accepted events; each worker
finishes its current attempt and queue within the grace period. `Wait` then
cancels the dispatcher context, aborting in-flight HTTP. Pending work may be
lost; that is the best-effort contract.

The dispatcher starts its goroutine lazily on the first accepted event, not in
the constructor. A later `app.New` failure therefore cannot leak a running
dispatcher. HTTP attempts use the dispatcher context, never the publisher's
request context.

### 5.7 Why not the alternatives

- One global worker pool (old Ech0: 6 workers/6 queue; memos: 4 goroutines/128
  queue) gives no per-endpoint isolation or order and lets one slow receiver
  starve the rest.
- `UseObserver` is not a delivery mechanism. It fires once per accepted
  subscriber, so with more than one subscriber the same event arrives several
  times, and it has no drain contract for owned queues.
- An inline `http.Do` in the event handler makes a request wait on a remote
  server and ties retries to the request lifetime.

## 6. Signing and secrets

### 6.1 Secret format

```text
whsec_<base64(32 random bytes)>
```

The API returns the plaintext exactly once, in the create response or the
rotate response. List responses have no secret field at all. There is no
reveal endpoint: a lost secret is rotated, not recovered. This keeps a read
scope from becoming a credential-exfiltration scope and avoids a second audit
path for the same bytes.

The key used for HMAC is the base64-decoded bytes after `whsec_`. The
`whsec_` prefix is metadata, not part of the key.

### 6.2 Signature

Standard Webhooks, one signature:

```text
signed_content = webhook-id + "." + webhook-timestamp + "." + raw_body
signature      = base64(HMAC-SHA256(key, signed_content))
header         = "webhook-signature: v1," + signature
```

The receiver MUST compare in constant time, reject a timestamp outside its
tolerance window, and deduplicate by `webhook-id`. The signature covers the
body bytes actually sent; a receiver must verify before JSON parsing and must
not re-marshal before verifying.

### 6.3 Rotation

Rotation generates a new secret, seals it, commits the row, and replaces the
registry. A queued delivery picks up the new secret at its next attempt; an
in-flight attempt finishes with the old one. Receivers must update their
configured secret when the admin rotates. Dual-secret grace (accept old and new
for a window) is deferred; it requires two sealed columns and a retirement
clock, not a hidden second path.

## 7. Security

### 7.1 Egress and SSRF

`internal/egress` is shared by every outbound integration, not webhook-only.

1. Validate at create and update: parse the URL, require `http` or `https`,
   reject userinfo and fragments, resolve the host, and reject if any resolved
   address is blocked. An unresolvable host is invalid at write time.
2. Validate again at dial: a custom `DialContext` resolves the host, filters
   every address, and dials the checked IP directly. This closes the DNS
   rebinding window between validation and connection.
3. Block loopback, private, link-local, unspecified, multicast, CGNAT, and
   IPv4-mapped forms of those ranges. The exact table lives in `internal/egress`
   and is unit-tested.
4. Do not follow redirects. `CheckRedirect` returns
   `http.ErrUseLastResponse`; a 3xx is a delivery failure. This prevents a
   receiver from redirecting a signed request to another host.
5. `ECH0_EGRESS_ALLOW_PRIVATE=true` is the explicit development escape hatch.
   Default is false. It is a process-wide egress setting, not a per-webhook
   flag.
6. The response body is bounded and discarded; the sender never returns it to
   the caller or stores it.

### 7.2 Visibility

v1 delivers every Echo event, including `protected` and `private`, because a
webhook is an admin-configured outbound channel for the instance. The payload
carries `visibility`, so the receiver can enforce its own policy. The admin UI
must state this explicitly.

A public-only filter is deferred. A naive filter that drops non-public events
cannot retract an Echo that was public when created and then made private; the
receiver keeps a copy the instance no longer considers public. Doing this
correctly needs a retraction event or a snapshot protocol, not a filter.

### 7.3 Logging

Log `webhook_id`, `event_id`, `type`, `attempt`, `status_code`, `duration_ms`,
and a sanitized error class. Never log the secret, the signature, the full URL
with query parameters, or the response body. `last_error` follows the same
rule.

## 8. API

### 8.1 Service

`proto/api/webhook.proto`, package `ech0.api.v1`:

```proto
service WebhookService {
  rpc ListWebhooks(ListWebhooksRequest) returns (ListWebhooksResponse) {
    option (google.api.http) = {get: "/api/v1/webhooks"};
  }
  rpc CreateWebhook(CreateWebhookRequest) returns (CreateWebhookResponse) {
    option (google.api.http) = {post: "/api/v1/webhooks" body: "*"};
  }
  rpc UpdateWebhook(UpdateWebhookRequest) returns (UpdateWebhookResponse) {
    option (google.api.http) = {put: "/api/v1/webhooks/{id}" body: "*"};
  }
  rpc DeleteWebhook(DeleteWebhookRequest) returns (google.protobuf.Empty) {
    option (google.api.http) = {delete: "/api/v1/webhooks/{id}"};
  }
  rpc TestWebhook(TestWebhookRequest) returns (TestWebhookResponse) {
    option (google.api.http) = {post: "/api/v1/webhooks/{id}:test"};
  }
  rpc RotateWebhookSecret(RotateWebhookSecretRequest)
      returns (RotateWebhookSecretResponse) {
    option (google.api.http) = {post: "/api/v1/webhooks/{id}:rotate-secret"};
  }
}

message Webhook {
  string id = 1;
  string name = 2;
  string url = 3;
  repeated string events = 4;
  bool enabled = 5;
  string last_status = 6;
  string last_error = 7;
  google.protobuf.Timestamp last_attempt_at = 8;
  google.protobuf.Timestamp created_at = 9;
  google.protobuf.Timestamp updated_at = 10;
  uint64 version = 11;
}

message CreateWebhookRequest {
  string name = 1;
  string url = 2;
  repeated string events = 3;
  optional bool enabled = 4; // omitted = true
}
message CreateWebhookResponse {
  Webhook webhook = 1;
  string secret = 2; // plaintext, returned once
}

message UpdateWebhookRequest {
  string id = 1;
  string name = 2;
  string url = 3;
  repeated string events = 4;
  bool enabled = 5;
  optional uint64 expected_version = 6;
}
message UpdateWebhookResponse { Webhook webhook = 1; }

message DeleteWebhookRequest { string id = 1; }

message TestWebhookRequest { string id = 1; }
message TestWebhookResponse {
  bool ok = 1;
  int32 status_code = 2;
  int64 latency_ms = 3;
  string error = 4;
}

message RotateWebhookSecretRequest { string id = 1; }
message RotateWebhookSecretResponse { string secret = 1; }

message ListWebhooksRequest {}
message ListWebhooksResponse { repeated Webhook items = 1; }
```

### 8.2 Semantics

- `ListWebhooks` returns every endpoint, newest first. The collection is
  bounded, so it is not paginated.
- `CreateWebhook` validates name, URL, and every event type, seals a new
  secret, inserts the row, updates the registry, and returns the plaintext
  secret. It is not secret-bearing on input.
- `UpdateWebhook` is a full replacement of name, URL, events, and enabled. Send
  the complete desired state: an omitted `enabled` is false, not "keep
  current". It never changes the secret. An empty `events` list is invalid;
  disable the endpoint instead. `expected_version` gives optimistic
  concurrency and a stale value is a conflict.
- `DeleteWebhook` removes the row and the registry entry. Queued deliveries
  stop because workers re-check the registry before each attempt.
- `TestWebhook` builds a `webhook.test` envelope and performs exactly one
  attempt with a 5-second timeout. It ignores `enabled` and the event filter;
  it is an explicit probe. It does not retry and does not update `last_*`.
- `RotateWebhookSecret` generates a new secret, seals it, commits, replaces the
  registry, and returns the plaintext once.

Error mapping:

| Condition | Code |
| --- | --- |
| malformed URL, invalid event, empty name/events | `INVALID_ARGUMENT` |
| duplicate name | `ALREADY_EXISTS` |
| missing id | `NOT_FOUND` |
| stale `expected_version` | conflict (existing service mapping) |
| blocked URL / unresolvable host | `INVALID_ARGUMENT` |

### 8.3 Authorization

Add `webhook:read` and `webhook:write` to the public scope set. They are
independent: write does not imply read. The admin role gets both; the member
role gets neither; the owner inherits all. Each RPC has an `authz` action:
`WebhookRead`, `WebhookCreate`, `WebhookUpdate`, `WebhookDelete`,
`WebhookTest`, `WebhookRotateSecret`. `Test` and `Rotate` require write.

`WebhookService` is not a settings group and does not reuse settings scopes.
The handler embeds `apipb.UnimplementedWebhookServiceServer` and registers with
the existing API gateway alongside Echo, User, File, and Settings.

## 9. Composition

The cipher is currently built inside `buildSettings`. Webhook needs the same
cipher, so extract construction:

```text
open DB
  -> buildCipher (secret.LoadOrCreateInstanceSecret + secret.LoadOrCreate)
  -> buildSettings(cipher)
  -> buildStorage / registerAppliers / Bootstrap
  -> buildWebhook(cipher)   // repository, registry.Load, sender, dispatcher
  -> buildEvents(cfg, dispatcher)
  -> API services (APIService.SetWebhook)
  -> HTTP / lifecycle
```

`buildEvents` currently runs before settings; it moves after webhook
construction. No service publishes during construction, so this reorder is
safe. `buildWebhook` must fail closed: if `registry.Load` fails, `app.New`
fails rather than starting with an empty registry.

`NewDispatcher` constructs and starts no goroutine; `buildEvents` installs it
as a subscriber. The first accepted event starts the loop. `Dispatcher` is
drained by `eventRuntime.Stop` through `bus.Draining`; it is not a second
lifecycle component. If construction fails after the dispatcher exists but
before any event, there is no goroutine to leak.

`APIService` gains `SetWebhook`, following the existing optional-service
setter pattern used by `SetFiles` and `SetAuth`.

## 10. Configuration

v1 has no webhook-specific environment variables. The limits are constants in
`internal/webhook` so an accidental config change cannot silently turn a
bounded best-effort path into an unbounded one:

| Limit | Value |
| --- | --- |
| ingress capacity | 256 |
| per-endpoint queue | 128 |
| attempts | 4 |
| attempt timeout | 10s |
| backoff | 1s/2s/4s, full jitter, cap 10s |
| `Retry-After` cap | 30s |
| response drain | 4 KiB |
| worker idle | 10m |
| shutdown grace | 5s |

`ECH0_EGRESS_ALLOW_PRIVATE` is the only related setting; it belongs to
`internal/egress`, defaults to false, and is shared with future outbound
integrations.

If operational tuning is needed later, add a setting group only after the
feature has a measured need. Do not put webhook rows in that group.

## 11. Deferred: durable delivery

v1 does not promise at-least-once delivery. The server accepts each event at
most once per endpoint per process and retries it in memory; a retry can reach
a receiver more than once when a response is lost, so `webhook-id` is the
dedupe key. A restart drops queued work.

If the product needs a guarantee, the only correct shape is a transactional
outbox:

1. The domain service writes the event/outbox row in the same transaction as
   the Echo change. The current post-commit `Notify` is not enough.
2. A dispatcher claims rows with a lease, delivers, and records attempts with
   backoff.
3. Rows are marked delivered or dead; replay is explicit.

Do not add a delivery table written outside the domain transaction. It cannot
represent the case that matters: the Echo committed but the delivery row did
not. That is a fake guarantee with more state.

Other deferred items: per-user ownership (memos scopes webhooks to a user;
Ech0 is single-user), dual-secret rotation, public-only visibility with a
retraction event, per-endpoint rate limiting/circuit breaking, delivery
history, and replay.

## 12. Observability

Structured `slog` is the delivery log:

```text
webhook delivery failed webhook_id=... event_id=... type=echo.created attempt=2 status=500 duration_ms=1004 error=http 500
webhook event dropped webhook_id=... event_id=... type=echo.created reason=queue_full
```

Use `last_status`, `last_error`, and `last_attempt_at` for the admin UI. There
is no metrics dependency in v1; if one is added, expose accepted, delivered,
failed, dropped, and retried counters, labelled by endpoint id and type. Never
label by URL, which can contain a secret query parameter.

## 13. Testing

- Golden JSON for every catalog type, including absent optionals and the
  `echo.deleted` id-only shape. Compare decoded JSON, not byte order.
- Signature vector: fixed id, timestamp, body, secret; assert the exact
  `webhook-signature`. Verify with a Standard Webhooks receiver library if one
  is already available; do not add a dependency just for the test.
- SSRF table: loopback, RFC 1918, link-local, CGNAT, IPv6 unique-local,
  IPv4-mapped, userinfo, fragment, redirect, and a DNS-rebinding resolver.
- Dispatcher: per-endpoint FIFO, queue drop, ingress drop, stable id across
  retries, retry classification, `Retry-After`, registry re-check on
  disable/delete/rotate, shutdown drain.
- Service: secret is sealed, no read response contains a secret, rotate
  returns exactly once, event validation, version conflict, duplicate name.
- Integration: `httptest` receiver; create endpoint -> emit event -> verify
  headers, body, signature; test endpoint performs one attempt and does not
  alter `last_*`.
- Migration: update `LATEST.sql` and let `internal/db/migrate_test.go` prove
  replay equality.
- Commands: `just gen`, `just sqlc`, `just gen-check`, `just sqlc-check`,
  `just check`.

## 14. Implementation surface

```text
proto/event/event.proto                 envelope and projections
proto/api/webhook.proto                 management API
internal/db/migrations/sqlite/0009_webhooks.sql
internal/db/queries/webhooks.sql        sqlc queries
internal/entity/webhook.go              WebhookID + entity
internal/repository/webhooks.go         CRUD + status update
internal/egress/                        safe URL validation and dialer
internal/webhook/catalog.go             supported types
internal/webhook/payload.go             internal event -> eventpb.Envelope
internal/webhook/registry.go            immutable snapshot
internal/webhook/dispatcher.go          ingress, workers, retries
internal/webhook/sender.go              HTTP + Standard Webhooks signing
internal/service/webhook.go             CRUD, validation, secret lifecycle
internal/handler/webhook.go             RPC adapter
internal/app/webhook.go                 composition
internal/app/settings.go                share the cipher
internal/app/event.go                   pass the dispatcher to buildEvents
internal/authz/                         webhook scopes and actions
internal/server/api/                    gateway registration
```

When implemented, add the table and entity to
[Data Model](data-model.md), and remove the "webhooks are out of scope" caveat
from [Events](events.md) only if the bus itself changes. It should not.
