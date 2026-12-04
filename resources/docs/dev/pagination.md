# Cursor Pagination

Status: implemented for `ListEchos`, `ListTags`, `ListFiles`, `ListUsers`, and
the comment lists.
This document is the contract those endpoints follow.

Scope: cursor-only pagination for unbounded collections exposed by the API,
the shared opaque token codec, the keyset SQL rules, and the client behavior.

Out of scope: offset or page-number pagination, total counts in a page
response, sorting by mutable aggregates, and pagination for bounded catalogs.

Implements: the flat field shape of
[AIP-158](https://google.aip.dev/158) (`page_size`, `page_token`,
`next_page_token`).

Normative language: MUST, SHOULD, MAY per RFC 2119.

## 1. Decisions

1. One mode per endpoint. A list RPC is cursor-paginated or not paginated;
   there is no `page` fallback and no dual mode.
2. Pagination fields are flat fields on each request and response. There is no
   nested `PageRequest` message.
3. The wire names are `page_size`, `page_token`, and `next_page_token`.
4. `page_token` is an opaque string encoded from an internal protobuf message.
   Clients MUST NOT parse it.
5. Ordering is a total order `(<sort_key>, id)`, both in the same direction.
   `id` is the tiebreaker; equal timestamps are normal.
6. The service fetches `limit + 1` rows and returns `next_page_token` only when
   the extra row exists. End of collection is signalled by an empty token, and
   by nothing else.
7. A page response carries no `total`, and v1 has no `Count*` RPC. A future
   concrete need may add a separate exact or estimated count; never a total on
   the scroll path.
8. Cursor mode supports `sort_by=created_at` only. Reaction counts change
   while a client pages, so they are not a keyset key.
9. The token is bound to the query that produced it: filters, ordering, and
   the caller scope are hashed into it. A mismatch is `INVALID_ARGUMENT`.
10. `page_size` follows AIP-158: `0` selects the default, a value above the
    maximum is coerced down, and a negative value is `INVALID_ARGUMENT`.
11. Bounded catalogs stay unpaginated. They MAY become paginated later without
    changing the rule above.
12. `created_at` is immutable after insert. Imports may set it once; a
    user-editable display time needs a separate field and is not a keyset key.
13. This API is pre-release. Field numbers may change until the first tagged
    release; after that they are contracts, removed fields are reserved, and
    new fields append.
14. There is no `GetTodayEchos` endpoint. A today view is `ListEchos` with
    `date_from`/`date_to`; there is one list RPC and one paging rule.
15. There are no `Count*` RPCs and no totals in v1. Add a count only when a
    concrete screen needs it; do not reserve speculative endpoints.

## 2. Current state

The protocol and the runtime disagree today. This is the state to replace:

| RPC | Request pagination | Response pagination | Runtime |
| --- | --- | --- | --- |
| `ListEchos` | `page_size` + `page_token` | `next_page_token` | Implemented in `EchoService.List` |
| `ListFiles` | `page_size` + `page_token` | `next_page_token` | Implemented in `FileService.List` |
| `ListUsers` | `page_size` + `page_token` | `next_page_token` | Implemented in `UserService.List` |
| `ListComments` | `page_size` + `page_token` | `next_page_token` | Implemented in `CommentService.List` |
| `ListAdminComments` | `page_size` + `page_token` | `next_page_token` | Implemented in `CommentService.ListAdmin` |
| `GetTodayEchos` | none | all items | Removed; use `ListEchos` date filters |
| `ListTags` / `ListReactionCatalog` | none | all items | Implemented; fixed catalogs |

The database already has the right shape for keyset reads:

- `echoes_feed (created_at DESC, id DESC) WHERE visibility = 'public'`
- `echoes_author (author_id, created_at DESC, id DESC)`
- `comments_feed_public (created_at DESC, id DESC) WHERE status = 'approved' AND deleted_at IS NULL`
- `comments_moderation (status, created_at DESC, id DESC)`
- `comments_echo (echo_id, created_at, id)`

See `internal/db/migrations/sqlite/0004_content.sql:30-32`. The file and user
indexes need the `id` tiebreaker; see section 5.5.

`proto/api/pagination.proto` currently contains only `syntax`, `package`, and
`go_package`. It gains one real job in this design: the internal `PageToken`
message. It never holds a shared request message.

## 3. Wire contract

### 3.1 Field semantics

| Field | Where | Type | Rule |
| --- | --- | --- | --- |
| `page_size` | list request | `int32` | `0` -> default 20; negative -> `INVALID_ARGUMENT`; above 100 -> 100 |
| `page_token` | list request | `string` | empty -> first page; otherwise an opaque token from a previous response |
| `next_page_token` | list response | `string` | empty -> end of collection; otherwise pass to `page_token` |

The page size default is 20 and the maximum is 100. The default MUST be
documented in the proto comment and enforced in the service, not left to each
repository.

`page_size` is not part of the token binding. A client MAY change it between
pages; the service MUST honor the new value. AIP-158 requires this.

Request limits, all `INVALID_ARGUMENT` on violation:

- `search` is at most 128 bytes. Do not pass unbounded `LIKE` patterns.
- `tag_ids` contains at most 20 ids; every id parses.
- `visibility` is empty, `public`, `protected`, or `private`; `status` uses the
  resource enum.
- `date_from` is not after `date_to`.
- `storage_id` and `uploader_id` parse as UUIDs when present.

These are request limits, not token fields. They are validated before the
filter hash is computed.

### 3.2 Proto shape

The repository is pre-release: `README.md` is empty, there is no tagged
release, and no external client exists. Compatibility is therefore not a
current requirement; field numbers below are a plan, not a contract. They
preserve existing numbers because generated code already exists in-tree. If
this is cut over before the first release, a one-time clean renumber to
`1 = page_size`, `2 = page_token` is acceptable. After the first tagged
release, field numbers become contracts: preserve them, reserve removed
numbers, and append new fields.

`proto/api/echo.proto`:

```proto
message ListEchosRequest {
  reserved 1;                  // removed: page
  int32 page_size = 2;         // 0 -> 20; above 100 -> 100
  string search = 3;
  repeated string tag_ids = 4;
  string sort_by = 5;          // created_at only
  string sort_order = 6;       // asc|desc, default desc
  google.protobuf.Timestamp date_from = 7;
  google.protobuf.Timestamp date_to = 8;
  string visibility = 9;
  bool mine = 10;
  string page_token = 11;      // renamed from cursor; empty = first page
}

message ListEchosResponse {
  repeated Echo items = 1;
  reserved 2;                  // removed: total
  string next_page_token = 3;  // renamed from next_cursor; empty = last page
}
```

`proto/api/files.proto`:

```proto
message ListFilesRequest {
  reserved 1;                  // removed: page
  int32 page_size = 2;
  string search = 3;
  reserved 4, 7, 8, 9;
  string status = 5;
  string visibility = 6;
  string storage_id = 10;
  string uploader_id = 11;
  string page_token = 12;
}

message ListFilesResponse {
  repeated File items = 1;
  reserved 2;                  // removed: total
  string next_page_token = 3;
}
```

`proto/api/user.proto`:

```proto
message ListUsersRequest {
  int32 page_size = 1;
  string page_token = 2;
}

message ListUsersResponse {
  repeated User items = 1;
  reserved 2;                  // removed: total
  string next_page_token = 3;
}
```

`proto/api/pagination.proto`:

```proto
syntax = "proto3";

package ech0.api.v1;

option go_package = "github.com/lin-snow/ech0/proto/gen/api;apipb";

// PageToken is the internal wire format of an opaque page token. No RPC
// references this message. Clients MUST treat page_token as an opaque string
// and MUST NOT depend on this layout.
message PageToken {
  uint32 version = 1;      // 1
  string kind = 2;         // echo | file | user | comment
  string order = 3;        // created_at:desc | created_at:asc
  int64 sort_key = 4;      // unix nanoseconds
  string id = 5;           // canonical resource id (UUID for current entities)
  uint64 filter_hash = 6;  // canonical filters + caller scope
}
```

Do not add `PageRequest` or `PageInfo` and embed them in the list messages.
proto3 has no message inheritance; embedding a shared message changes the JSON
shape to `{"page":{...}}` and changes a GET query to `?page.pageSize=...`.
That is not the AIP shape and it makes the generated clients worse.

### 3.3 Paginated vs bounded

| RPC | Collection | Paginated | Stable order |
| --- | --- | --- | --- |
| `ListEchos` | unbounded | yes | `created_at DESC, id DESC` |
| `ListFiles` | unbounded | yes | `created_at DESC, id DESC` |
| `ListUsers` | unbounded | yes | `created_at DESC, id DESC` |
| `ListComments` / `ListAdminComments` | unbounded | yes | `created_at DESC, id DESC` |
| `ListTags` | bounded catalog | no | defined by the service |
| `ListReactionCatalog` | fixed catalog | no | display order |
| `ListCredentials` | per-user bounded | no | defined by the service |
| `ListAuthMethods` | fixed | no | n/a |

A collection is bounded only when the product guarantees a small upper bound.
"Currently small" is not a bound. If tags can grow without a limit, give
`ListTags` the same two fields later.

`GetTodayEchos` is removed. A today view is `ListEchos` with `date_from` and
`date_to` computed for the caller's timezone. This keeps one collection, one
set of filters, and one paging rule; an unbounded day cannot bypass the page
cap through a second endpoint.

### 3.4 No totals

A page response MUST NOT contain `total`, `total_size`, or `count`. A count is
a separate query with a separate cost, and a client that scrolls does not need
it. v1 also has no `Count*` RPC: add one only when a concrete screen needs a
number, and document whether the value is exact or estimated. Do not add a
count "for the future."

### 3.5 Example

First page:

```http
POST /api/v1/echo:query
Content-Type: application/json

{"pageSize": 20, "sortBy": "created_at", "sortOrder": "desc"}
```

```json
{
  "items": [
    {"id": "0192f...", "content": "...", "createdAt": "2026-12-02T12:00:00Z"}
  ],
  "nextPageToken": "CgNlY2hvEgtjcmVhdGVkX2F0..."
}
```

Next page sends the token back unchanged; the response's empty
`nextPageToken` ends the collection:

```http
POST /api/v1/echo:query
Content-Type: application/json

{"pageSize": 20, "sortBy": "created_at", "sortOrder": "desc",
 "pageToken": "CgNlY2hvEgtjcmVhdGVkX2F0..."}
```

The token is opaque. The client never derives a timestamp or id from it.

## 4. Token

### 4.1 Encoding

The token is:

```text
base64url(proto.Marshal(PageToken))
```

Use `base64.RawURLEncoding` and `proto.MarshalOptions{Deterministic: true}` so
tests and logs are stable. Do not use a human-readable `v1|...` payload:
base64-encoding a transparent token is not sufficient opacity under AIP-158.
A serialized internal protobuf message is the shape AIP-158 explicitly allows
for non-sensitive tokens.

The maximum accepted token length is 512 characters, checked before base64
decoding. Reject anything longer.

### 4.2 Fields

- `version` MUST be `1`. An unknown version is invalid. Version 1 field
  meanings are fixed; a future version may append fields but must not change
  the meaning of an existing field.
- `kind` MUST match the endpoint: `echo`, `file`, `user`, or `comment`.
- `order` MUST match the normalized request: `created_at:desc` or
  `created_at:asc`. Empty `sort_by`/`sort_order` normalize to
  `created_at:desc` before hashing, validation, and SQL.
- `sort_key` is the last row's sort value. For `created_at`, it is unix
  nanoseconds, matching the `INTEGER` columns in the schema. Any `int64` is a
  valid position; imported data may legitimately carry zero or negative
  timestamps. Request timestamp validation is stricter than token validation;
  a token produced from a valid row is always accepted.
- `id` is the last row's canonical id. For current entities it is the UUID
  string. It is validated with the resource parser.
- `filter_hash` is a 64-bit hash of the canonical query and caller scope. It is
  an integrity check for the query binding, not a security primitive.

### 4.3 Filter binding

AIP-158 requires the caller to keep every other argument the same when paging,
and requires the API to return `INVALID_ARGUMENT` when they differ. Encode a
`filter_hash` and reject a mismatch.

Hash input, in this order, with each part length-prefixed:

- `kind`
- normalized `sort_by`, `sort_order`
- `search`
- `tag_ids`, sorted and deduplicated
- `date_from`, `date_to` normalized with a nil marker and unix nanoseconds
- `visibility`
- `mine`
- resource-specific filters (`status`, `storage_id`, `uploader_id` for files)
- caller scope: `anon`, or `user:<id>`, or `admin:<id>`

Hash the normalized values, not raw proto strings. `sort_by=""` and
`sort_by="created_at"` MUST hash identically; the same holds for an empty
`sort_order` and `desc`. Tag order and repeated tags MUST NOT change the hash.
`page_size` is not included. A token issued for a public feed by user A is not
valid for user B; this is intentional. A change in the caller's scope class
(for example user to admin) invalidates old tokens; a permission change within
the same class does not, and the server re-applies authorization.

Use FNV-1a 64 from `hash/fnv`. It is not cryptographic. A client can recompute
it for any filter set, and a collision can admit a token whose filters differ;
the server still re-applies every filter and authorization rule, so the worst
case is a surprising page, not a data leak. Treat `filter_hash` as a
consistency check for well-behaved clients, not a security boundary. If strict
token integrity becomes a requirement, MAC the entire `PageToken` as a new
version (section 4.6), not just `filter_hash`. Do not replace FNV with a
hand-rolled concatenation; length-prefix each part so `a` + `b:c` and `a:b` +
`c` cannot collide.

On mismatch, return `INVALID_ARGUMENT` with field `page_token` and a message
such as `page_token does not match the request`.

### 4.4 Integrity and authorization

The token is not a capability. A crafted `sort_key` or `id` only moves the
starting position; it is equivalent to issuing a fresh query with a different
date range. The service re-applies visibility, authorship, and every filter on
each request. v1 does not sign tokens and does not store them server-side.
Signing adds key management without changing what an attacker can read. If
strict token integrity becomes a requirement, MAC the entire token as a new
version with `mac` and `key_id`; HMAC of `filter_hash` alone leaves `sort_key`
and `id` forgeable. Rate limiting and request-size limits, not a MAC, control
scanning and database load.

Tokens do not expire. A keyset position remains usable after the row at the
position is deleted. If a future implementation stores tokens, expiry becomes
a storage concern; this design does not.

### 4.5 Validation order

1. Length <= 512.
2. Base64url decode.
3. `proto.Unmarshal` into `PageToken`.
4. `version == 1`.
5. `kind` and `order` equal the endpoint's expected values.
6. `id` parses as the resource id.
7. `filter_hash` equals the hash computed from the request.
8. `sort_key` is accepted as-is.

Any failure is `INVALID_ARGUMENT`, field `page_token`. Never return
`INTERNAL` for a bad token.

### 4.6 Versioning

Version 1 field meanings are frozen. A future version MUST NOT reinterpret an
existing field; it may append fields and bump `version`. `Decode` branches on
`version`; an unknown version is `INVALID_ARGUMENT`, not a best-effort parse.

There is no MAC in v1. If one is added, it is a new version with `mac` and
`key_id`, and it covers the entire serialized token, including `sort_key` and
`id`. A MAC over only `filter_hash` does not prevent position forgery and MUST
NOT be described as token integrity.

## 5. Keyset reads

### 5.1 Total order

Every paginated query MUST order by `(<sort_key> <dir>, id <dir>)` with both
directions equal. `created_at` alone is not unique; the pair is the key.

`created_at` MUST be immutable after insert. Imports may set it once. Editing
it would move a row across a cursor and can produce duplicates or gaps. If a
user-editable display time is needed, add a separate field and do not use it as
the keyset key.

This is keyset pagination over current database state, not a snapshot across
requests. A row inserted with a sort key before the current cursor can appear
on a later page; see section 9.

Descending predicate:

```sql
(sort_key < :after_key OR (sort_key = :after_key AND id < :after_id))
```

Ascending predicate uses `>` in both comparisons. Do not mix directions.

### 5.2 SQL shape

Use `sqlc.narg` for the optional cursor. The `id` comparison is the tiebreaker,
not an `OFFSET`.

```sql
-- name: ListEchos :many
SELECT id, author_id, content, layout, visibility, version, created_at, updated_at
FROM echoes
WHERE (sqlc.narg(after_created_at) IS NULL
       OR created_at < sqlc.narg(after_created_at)
       OR (created_at = sqlc.narg(after_created_at) AND id < sqlc.narg(after_id)))
  AND (sqlc.narg(visibility) IS NULL OR visibility = sqlc.narg(visibility))
  AND (sqlc.narg(author_id) IS NULL OR author_id = sqlc.narg(author_id))
  AND (sqlc.narg(search) IS NULL OR content LIKE sqlc.narg(search))
ORDER BY created_at DESC, id DESC
LIMIT sqlc.arg(limit);
```

Rules:

- Tag filters use `EXISTS (SELECT 1 FROM echo_tags ...)`, not `JOIN` followed by
  `DISTINCT`. `DISTINCT` can force a sort and lose the index order.
- Every visibility and authorship rule is applied in SQL. Never fetch all rows
  and drop them in Go.
- Use separate named queries for ascending and descending order. Do not build
  `ORDER BY` from user input.
- Postgres needs explicit casts for `sqlc.narg` timestamps and ids; keep the
  SQLite and Postgres query sets in sync.
- `LIMIT` is `limit + 1` from the service. The repository never guesses why.

### 5.3 Service algorithm

```go
sort, err := normalizeSort(req.GetSortBy(), req.GetSortOrder())
if err != nil {
    return nil, apierror.InvalidField("sort_by", "cursor mode supports created_at only")
}

limit, err := pagination.Limit(req.GetPageSize())
if err != nil {
    return nil, apierror.InvalidField("page_size", "must not be negative")
}

hash, err := echoFilterHash(req, sort, scope)
if err != nil {
    return nil, err
}

tok, err := pagination.Decode(req.GetPageToken(), pagination.KindEcho, sort.TokenOrder(), hash)
if err != nil {
    return nil, apierror.InvalidField("page_token", "invalid or mismatched token")
}

rows, err := repo.List(ctx, filter, tok.After(), limit+1)
if err != nil {
    return nil, err
}

next := ""
if len(rows) > limit {
    rows = rows[:limit]
    last := rows[len(rows)-1]
    next, err = pagination.Encode(pagination.Token{
        Version:    1,
        Kind:       pagination.KindEcho,
        Order:      sort.TokenOrder(),
        Key:        pagination.Key{Sort: last.CursorSort, ID: last.ID.String()},
        FilterHash: hash,
    })
    if err != nil {
        return nil, err
    }
}
```

`filter` is built from the same normalized `sort`. `last.CursorSort` is the
raw `int64` read from the database; do not reconstruct it with
`time.Time.UnixNano()`, which is undefined outside the years 1678–2262.

`normalizeSort` trims whitespace, maps empty `sort_by` to `created_at`, maps
empty `sort_order` to `desc`, and rejects every other `sort_by`. The normalized
pair is the only form passed to the hash, the token, and SQL; never hash raw
request strings.

The token is encoded from the last row returned by the repository page query,
**before** hydration. Hydration is enrich-only and MUST NOT add, remove, or
reorder rows. If a hydration step would drop a row, return an error or move the
condition into the page query; do not silently filter after the boundary.

`len(rows) == 0` or `len(rows) <= limit` both produce an empty
`next_page_token`. A full last page still produces an empty token if the
`limit + 1` read found nothing after it.

### 5.4 Hydration

Attachments, tags, author names, and reaction summaries are loaded after the
page query. The page boundary is fixed by the repository rows before
hydration. Hydration MUST be enrich-only: it must not add, remove, or reorder
items. If an associated row is missing, return an error or a placeholder; do
not drop the Echo. A join that can filter belongs in the page query as an
`EXISTS` condition.

### 5.5 Indexes

Current indexes that already match the design:

- `echoes_feed (created_at DESC, id DESC) WHERE visibility = 'public'`
- `echoes_author (author_id, created_at DESC, id DESC)`
- `comments_feed_public (created_at DESC, id DESC) WHERE status = 'approved' AND deleted_at IS NULL`
- `comments_moderation (status, created_at DESC, id DESC)`
- `comments_echo (echo_id, created_at, id)`

Indexes to change or add:

- `files_live (deleting_at, created_at DESC, id DESC)`; consider a partial
  index `WHERE deleting_at IS NULL` if `EXPLAIN` shows the leading column is
  not selective enough.
- `files_uploader (uploader_id, created_at DESC, id DESC)`.
- `users_created (created_at DESC, id DESC)`; no user list index exists today.

For a mixed visibility feed (`public` + `protected`, or an administrator
view), verify with `EXPLAIN QUERY PLAN` before adding an index. A partial
`echoes_feed` cannot serve a query that includes `protected`. Add
`(visibility, created_at DESC, id DESC)` only if the plan shows a scan or a
temporary B-tree.

### 5.6 Counts

Do not run `COUNT(*)` on the list path. The list path returns one page and the
presence of a next page; that is all cursor pagination needs. A count endpoint,
if added, is a separate query and a separate cache decision.

## 6. Layering

### 6.1 `internal/pagination`

The package is stdlib plus the generated `apipb` token type. It knows nothing
about entities, SQL, HTTP, or policy.

```go
package pagination

type Key struct {
    Sort int64  // unix nanoseconds for created_at
    ID   string
}

type NormalizedSort struct {
    By    string // created_at
    Order string // asc|desc
}

func (s NormalizedSort) TokenOrder() string { return s.By + ":" + s.Order }

type Token struct {
    Version    uint32
    Kind       string
    Order      string
    Key        Key
    FilterHash uint64
}

type Query struct {
    Limit int
    After *Key // nil on the first page
}

func Limit(n int) (int, error) // 0 -> 20; <0 -> error; >100 -> 100
func Hash(parts ...string) uint64
func Encode(t Token) (string, error)
func Decode(raw, kind, order string, hash uint64) (Token, error)
func (t Token) After() *Key // nil when the token is empty (first page)
```

`Decode` validates version, kind, order, id, and hash in the order listed in
section 4.5. `Encode` uses deterministic proto marshaling and raw URL-safe
base64.

### 6.2 Repository

The repository accepts a cursor key and a limit. It never sees base64.

```go
func (r *Echos) List(ctx context.Context, f EchoFilter, after *pagination.Key, limit int) ([]entity.Echo, error)
```

The filter struct carries only validated values. Visibility and authorship are
part of the filter; they are never derived from the token.

The repository returns an empty, non-nil slice when there are no rows. It never
decodes tokens, never runs `COUNT`, and never applies a business filter in Go
after SQL. Errors are wrapped with context; the service maps them to API
errors. The result carries the raw `int64` sort key used by the token (for
example `CursorSort`); the service must not recompute it from `time.Time`.

### 6.3 Service

The service owns:

- page-size normalization;
- token decode and encode;
- canonical filter hashing;
- `limit + 1`;
- authorization and visibility policy.

The handler owns only proto mapping. It MUST NOT parse tokens or compute the
filter hash.

### 6.4 Canonical hash helper

Each resource has one function that builds the hash input, and both the token
creation and the token validation call it. Do not duplicate the field list in
the request path and the response path; a missing field silently weakens the
binding.

```go
func echoFilterHash(req *apipb.ListEchosRequest, sort NormalizedSort, scope string) (uint64, error) {
    tags := slices.Clone(req.GetTagIds())
    slices.Sort(tags)
    tags = slices.Compact(tags) // tag_ids is a set; SQL uses EXISTS

    from, err := normalizeTimestamp(req.GetDateFrom())
    if err != nil {
        return 0, apierror.InvalidField("date_from", "invalid timestamp")
    }
    to, err := normalizeTimestamp(req.GetDateTo())
    if err != nil {
        return 0, apierror.InvalidField("date_to", "invalid timestamp")
    }

    parts := []string{"echo", sort.By, sort.Order, req.GetSearch()}
    for _, tag := range tags {
        parts = append(parts, "tag", tag)
    }
    parts = append(parts,
        "from", from,
        "to", to,
        "visibility", req.GetVisibility(),
        "mine", strconv.FormatBool(req.GetMine()),
        "scope", scope,
    )
    return pagination.Hash(parts...), nil
}

func normalizeTimestamp(ts *timestamppb.Timestamp) (string, error) {
    if ts == nil {
        return "nil", nil
    }
    if !ts.IsValid() {
        return "", errInvalidTimestamp
    }
    t := ts.AsTime()
    if t.Before(minNano) || t.After(maxNano) {
        return "", errTimestampRange
    }
    return "ts:" + strconv.FormatInt(t.UnixNano(), 10), nil
}
```

`pagination.Hash` length-prefixes each part. Empty optional timestamps MUST
normalize to the same value in both calls. `AsTime` is nil-safe; the helper is
not a nil guard. It rejects invalid and out-of-range timestamps, and keeps
`nil` distinct from epoch (`ts:0`). `minNano` and `maxNano` are
`time.Unix(0, math.MinInt64)` and `time.Unix(0, math.MaxInt64)`; this is the
1678–2262 range that `UnixNano` can represent.

Tag ids are sorted and deduplicated because the filter is a set. If the product
ever treats `tag_ids` as an ordered sequence, remove `Compact` and document
that change; do not let hash semantics and SQL semantics diverge.

## 7. Client contract

Every cursor client uses one composable. The composable owns the token; screens
do not.

```ts
const page = useCursorPage({
  query,
  fetch: (q, token, signal) =>
    api.listEchos({ ...q, pageToken: token }, { signal }),
  key: (echo) => echo.id,
})
```

Rules:

1. The first request sends an empty `pageToken` (or omits it).
2. The response's `nextPageToken` is stored verbatim and sent back unchanged.
3. An empty `nextPageToken` means the collection ended. There is no `hasMore`
   field to disagree with it.
4. When `query` changes, the composable aborts the in-flight request, clears
   the items, and starts again with an empty token. It also increments a
   monotonic `generation`; a result from an older generation is discarded even
   if the abort arrives late.
5. A retry reuses the token that failed. It never advances on failure.
6. Items are deduplicated by id defensively. A page whose rows are all
   duplicates still advances the token; deduplication must not stall the
   chain. Cap the automatic chain at a small number of consecutive empty
   pages to catch a server bug.
7. The token is never parsed, concatenated, or persisted in business state.
   It may be kept in memory for back-navigation, but the next request after a
   filter change uses a fresh token.
8. At most one `loadMore` is in flight. A second call with the same token is
   ignored, not queued. On unmount, abort and invalidate the generation; an
   old error must not overwrite the new query's state.

## 8. Errors

| Condition | Code | Field |
| --- | --- | --- |
| malformed base64 or protobuf | `INVALID_ARGUMENT` | `page_token` |
| unknown token version | `INVALID_ARGUMENT` | `page_token` |
| token kind or order mismatch | `INVALID_ARGUMENT` | `page_token` |
| filter hash mismatch | `INVALID_ARGUMENT` | `page_token` |
| token longer than 512 characters | `INVALID_ARGUMENT` | `page_token` |
| negative `page_size` | `INVALID_ARGUMENT` | `page_size` |
| `page_size` above 100 | coerced to 100 | n/a |
| `page_size` equal to 0 | default 20 | n/a |
| unsupported `sort_by` in cursor mode | `INVALID_ARGUMENT` | `sort_by` |
| `sort_order` not `asc` or `desc` | `INVALID_ARGUMENT` | `sort_order` |
| unknown filter value | `INVALID_ARGUMENT` | filter field |
| malformed id in a filter | `INVALID_ARGUMENT` | filter field |
| `date_from` after `date_to` | `INVALID_ARGUMENT` | `date_from` |
| invalid or out-of-range timestamp | `INVALID_ARGUMENT` | `date_from` / `date_to` |
| `search` longer than 128 bytes | `INVALID_ARGUMENT` | `search` |
| more than 20 `tag_ids` | `INVALID_ARGUMENT` | `tag_ids` |

A bad token is never `INTERNAL`. A token from another resource, another order,
another filter set, or another caller is rejected rather than silently
reinterpreted.

## 9. Edge cases

| Case | Behavior |
| --- | --- |
| new row with sort key after the cursor | not returned on later pages; a refresh shows it |
| new row with a backdated sort key before the cursor | may appear on a later page; keyset is not a snapshot |
| `created_at` edited after insert | forbidden; otherwise duplicates or gaps are possible |
| equal `created_at` values | `id` tiebreaker; both directions equal |
| row deleted between pages | page may be shorter; the token remains valid |
| filter changed | client discards the token; server also rejects a reused one |
| token used on another resource | `INVALID_ARGUMENT` |
| token used by another caller | `INVALID_ARGUMENT`; scope is in the hash |
| token tampered to a different position | allowed; only the starting point moves, authorization is re-applied |
| last page exactly full | `limit + 1` finds no extra row; `next_page_token` is empty |
| empty result | `items: []`, `next_page_token: ""` |
| imported zero or negative `created_at` | valid sort key; do not reject |
| nil `date_from` / `date_to` | distinct from epoch; hash uses `nil`, not `ts:0` |
| `date_from` outside 1678–2262 | `INVALID_ARGUMENT`; cannot normalize to `UnixNano` |
| `sort_by=reactions` in cursor mode | `INVALID_ARGUMENT`; use a separate ranked endpoint or materialized score |
| `page_size` negative | `INVALID_ARGUMENT` |
| `page_size` above 100 | 100 |

## 10. Testing

Unit tests for `internal/pagination`:

- round-trip for every kind and both orders;
- unknown version, wrong kind, wrong order, bad base64, truncated protobuf,
  oversized token, empty id, non-UUID id;
- filter hash stability across reordered and repeated tag ids and repeated
  calls;
- `sort_by=""` and `sort_by="created_at"` produce the same hash;
  `sort_order=""` and `"desc"` produce the same hash;
- nil `date_from` and epoch (`ts:0`) produce different hashes;
- filter hash mismatch;
- `Limit`: `0`, `1`, `100`, `101`, `-1`.

Service and repository tests:

- five rows sharing one `created_at`, page size two, three pages, five unique
  ids, empty token on the last page;
- insert a normal row between pages; no duplicate or skipped existing row in
  descending order;
- insert a backdated row before the cursor; it may appear on a later page, and
  existing rows are not duplicated;
- delete the row at the cursor; the next page still works;
- exact `limit` rows and `limit + 1` rows; only the latter returns a token;
- token issued with one filter set and used with another -> `INVALID_ARGUMENT`;
- token issued to one principal and used by another -> `INVALID_ARGUMENT`;
- visibility and `mine` are applied in SQL; a token cannot widen them;
- the update path never writes `created_at`; if the database does not enforce
  immutability, a trigger or a repository test must;
- invalid timestamp, reversed date range, overlong search, too many tag ids ->
  `INVALID_ARGUMENT`;
- an empty result returns an empty, non-nil slice and an empty token.

SQL checks:

- `EXPLAIN QUERY PLAN` (SQLite) and `EXPLAIN` (Postgres) show the expected
  index and no temporary B-tree for the hot feeds;
- the ascending and descending queries both use the same `(sort, id)` index;
- file and user lists use the new indexes after the migration.

Frontend tests:

- a query change aborts the in-flight request and resets the token;
- a stale response from the previous generation is discarded even if the abort
  is late;
- a failed load keeps the token for retry;
- duplicate rows do not stop the chain;
- an empty token stops further automatic loads;
- a second `loadMore` with the same token is ignored while one is in flight.

## 11. Rollout

1. Add `PageToken` to `proto/api/pagination.proto`; keep it unreferenced by any
   RPC.
2. Change `ListEchos`, `ListFiles`, and `ListUsers` as in section 3.2. Remove
   `page`, and reserve the removed numbers. Remove `GetTodayEchos` and its
   `/api/v1/echo:today` route; replace the router test that expects `501` with
   the `ListEchos` date-filter tests.
3. Regenerate: `just gen` and `just types`.
4. Add `internal/pagination` with tests.
5. Update the migrations and SQL queries; add the file and user indexes; run
   `just sqlc`.
6. Implement `ListEchos` end to end first. It exercises tags, visibility,
   `mine`, hydration, and both orders.
7. Reuse the codec and client composable for `ListFiles` and `ListUsers`.
8. Update the docs that mention the old shape:
   `resources/docs/dev/api-mux.md:44` (`/api/v1/echo:today`),
   `resources/docs/dev/api-mux.md:78` (`nextCursor`), and
   `resources/docs/dev/file-server-mux.md:40,179` (`?cursor=&limit=` and the
   raw-string `List` signature).

Do not implement a second pagination path for compatibility. There is no
released client; the current proto is pre-runtime. Regenerate every artifact
(`just gen`, `just types`, `just sqlc`) rather than hand-editing generated
files.

Compatibility means one thing here: after the first tagged release, a field
number or field meaning cannot change; removed fields are reserved. Before
that release there is no wire contract to preserve. This is a release
boundary, not a reason to keep `page` or `cursor` beside the new fields.

### 11.1 Observability

v1 uses the existing `log/slog` access log and structured service errors. Do
not add Prometheus, OpenTelemetry, or a metrics dependency for pagination.
`cache.md` and `scheduler.md` already put a metrics stack out of scope. Log
invalid tokens, filter mismatches, and repository errors with enough context to
debug one request; add counters only when the project has an observability
stack and an operator who will use them.

## 12. Rejected alternatives

- **Offset + cursor in one request.** Two query paths, two response shapes, a
  count query in cursor mode, and a client that must detect which mode it got.
- **A shared nested `PageRequest`.** proto3 has no message inheritance;
  embedding changes JSON to `{"page":{...}}` and GET queries to
  `?page.pageSize=...`. It is not the AIP shape and it complicates every
  generated client.
- **`total` in the page response.** A count is a separate query with a
  separate cost; it does not belong on the scroll path.
- **A separate `GetTodayEchos` endpoint.** It duplicates `ListEchos` with
  `date_from`/`date_to` and creates a second paging rule for an unbounded day.
- **`Count*` RPCs in v1.** No screen needs a total yet, and a speculative
  count endpoint becomes a compatibility and performance obligation.
- **A readable `v1|...` token.** Base64 of a transparent payload is not
  sufficient opacity under AIP-158. Use the internal protobuf message.
- **HMAC-signed `filter_hash` in v1.** The token is not a capability; a MAC
  over only `filter_hash` leaves `sort_key` and `id` forgeable, so it does not
  provide token integrity. If strict integrity becomes a requirement, MAC the
  entire token as a new version with `mac` and `key_id`.
- **Server-side token storage.** Keyset tokens are stateless; a stored token
  only adds expiry and cleanup work.
- **Reaction-count ordering in cursor mode.** The key changes while a client
  pages, producing duplicates and gaps. Use a separate ranked endpoint or a
  materialized score with a documented consistency window.

## 13. Resolved product decisions

- `GetTodayEchos` is removed. A today view is `ListEchos` with timezone-derived
  `date_from`/`date_to`; there is no second collection or paging rule.
- No `Count*` RPC in v1. Add one per resource only when a concrete screen needs
  a number; document exact vs estimated then.
- `ListTags` stays unpaginated until tag count has a product bound. If it can
  grow without one, it gains `page_size`/`page_token`/`next_page_token` later,
  under the same rules.
