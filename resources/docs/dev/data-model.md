# Data Model

Status: implemented in migrations `0001`–`0010`. User, webhook, Echo, Tag,
Reaction, and Comment repositories, services, and HTTP handlers are implemented.
The entity and schema shapes below are the source of truth.

## 1. Space

One Ech0 instance hosts exactly one Space. Space is a logical boundary, not a
row: it owns the user set and all content. There is no `spaces` table, no
`memberships` table, and no `space_id` column in v1.

A Space has users, and every user has one role: `owner`, `admin`, or `member`.
Exactly one user is the owner. Content belongs to a user, not to the Space
directly.

If multi-space is ever needed, add `spaces`, `memberships`, and `space_id` in
one migration. Do not pre-build them.

## 2. Relationships

```mermaid
erDiagram
    SPACE ||--o{ USER : contains
    USER ||--o{ ECHO : authors
    USER ||--o{ FILE : uploads
    ECHO ||--o{ ECHO_FILE : has
    FILE ||--o{ ECHO_FILE : attached
    ECHO ||--o{ ECHO_TAG : tagged
    TAG ||--o{ ECHO_TAG : labels
    ECHO ||--o| ECHO_EXTENSION : extends
    ECHO ||--o{ REACTION : receives
    ECHO ||--o{ COMMENT : has
    USER ||--o{ COMMENT : authors
    COMMENT ||--o{ COMMENT : replies
```

`SPACE` is dashed in meaning, not in the diagram: it has no table. Every other
box is a stored entity.

## 3. Entities

| Entity | Table | Key fields | Notes |
| --- | --- | --- | --- |
| User | `users` | `id`, `username` unique, `email`, `role`, `status`, `avatar_file_id`, `locale`, `timezone`, `version`, timestamps | Profile only. No password, avatar URL, or last-login column; those are `user_passwords`, `auth_identities`, and `credentials`. |
| Echo | `echoes` | `id`, `author_id`, `content`, `layout`, `visibility`, `version`, timestamps | `author_id` is immutable; `layout` is `waterfall\|grid\|horizontal\|carousel\|stack\|none`; no username snapshot. |
| File | `files` | `id`, `uploader_id`, `kind`, `name`, `mime_type`, `size`, `checksum`, `storage_id`, `storage_key`, `url`, `deleting_at`, `purge_at`, `gc_lease_until`, `version`, timestamps | `uploader_id` is nullable until auth assigns a user. `kind` is `managed` or `linked`; managed Files name the mount in `storage_id` and store an opaque `storage_key`; linked Files store their upstream URL in `url` and leave the storage columns empty. Status is derived, never stored. |
| FileOwner | `file_owners` | `file_id` PK, `owner_kind`, `owner_id`, `updated_at` | Exactly one parent per File: `upload`, `echo`, `avatar`, or `system`; it is the read authority. |
| EchoFile | `echo_files` | `echo_id`, `file_id`, `position` | Join row; `file_id` is unique, so a File has at most one Echo; `position` is render order; deleting an Echo removes its links, not the File. |
| Tag | `tags` | `id`, `name`, `slug`, `version`, timestamps | Shared; `name` unique case-insensitively, `slug` unique; no stored usage count. |
| EchoTag | `echo_tags` | `echo_id`, `tag_id` | Join row; tag order carries no meaning. |
| EchoExtension | `echo_extensions` | `echo_id` PK, `type`, `schema_version`, `payload`, timestamps | Optional 1:1 rich card; `payload` is opaque JSON; no separate identity or version. |
| Reaction | `reactions` | `id`, `user_id`, `echo_id`, `type`, `created_at` | Login-only in v1; unique `(user_id, echo_id, type)`. |
| Comment | `comments` | `id`, `echo_id`, `parent_id`, `author_id` nullable, `author_name`, `author_email`, `author_website`, `content`, `status`, `source`, `hot`, `ip_hash`, `user_agent`, `deleted_at`, `version`, timestamps | Adjacency list, one level of storage and arbitrary reply depth. The author snapshot is immutable; `author_email`, `ip_hash`, and `user_agent` never appear in public projections. |
| Webhook | `webhooks` | `id`, `name` unique case-insensitively, `url`, `secret` sealed, `events` JSON, `enabled`, `last_status`, `last_error`, `last_attempt_at`, `version`, timestamps | Admin-configured outbound endpoint; `events` is an exact-topic allowlist, never a wildcard; no delivery rows in v1. |
| Credential | `credentials` | `id`, `user_id`, `kind`, `secret_hash`, `scopes`, `expires_at`, `revoked_at`, timestamps | Sessions and API tokens; opaque secrets, hash only. |

## 4. Roles

Role is a property of User, not an entity. There are no `roles` or
`permissions` tables.

| Role | Cardinality | Meaning |
| --- | --- | --- |
| `owner` | exactly one | Owns the instance; can transfer ownership; every scope |
| `admin` | zero or more | Operates users and settings; cannot manage the owner; every scope except `user:transfer` |
| `member` | zero or more | Authors content; no user or settings management |

Rank is `member < admin < owner`. Rank is used only for user management. It does
not grant content access; content decisions use authorship and visibility. See
`resources/docs/dev/auth.md` for the scope and decision rules.

The database enforces at most one owner:

```sql
CREATE UNIQUE INDEX users_single_owner ON users (role) WHERE role = 'owner';
```

The first registration bootstraps the owner; `TransferOwnership` is the only
transaction that changes the owner, demoting the old owner before promoting the
new one.

## 5. Visibility

> Implemented model: `visibility.md`. `files.visibility` no longer exists.
> Echo keeps `public|protected|private`; File bytes are authorized by
> `file_owners`.

Echo visibility:

| Value | Who may read |
| --- | --- |
| `public` | anyone, signed in or not |
| `protected` | any authenticated user of the Space |
| `private` | the author only |

File reads resolve one owner:

| Owner kind | Who may read |
| --- | --- |
| `upload` | the uploader only |
| `echo` | whoever may read that Echo |
| `avatar` | anyone |
| `system` | anyone |

Rules:

- Anonymous readers see public Echoes and public avatar/logo bytes only.
- `protected` requires a valid session or token; `private` requires
  `author_id == principal.UserID`; admins do not bypass it.
- A File is attached to at most one Echo; `echo_files.file_id` is unique.
- `uploader_id` is the audit field and the fallback owner when an attachment is
  detached; it is not the read authority for an attached File.
- A Reaction follows the Echo's read rule and requires a signed-in user in v1.
- Lists filter in SQL; never fetch all rows and drop them in Go.

Direct file reads use the owner row, not an Echo id in the URL. `echo_files`
links are not a second visibility grant. Moderation is separate: `echo:manage`
may delete or hide a `public` or `protected` Echo; it does not read or rewrite a
`private` one. `file:manage` covers metadata and deletion, not `private` bytes.

Echo visibility stores exactly `public|protected|private`; there is no legacy
mapping or compatibility alias. File rows have no visibility column.

## 6. Invariants

- At most one user has role `owner`; `InitOwner`/`TransferOwnership` keep one.
  Ownership moves only to an active admin, in one transaction that checks both
  versions.
- `users.avatar_file_id` must reference a public, finalized file uploaded by
  that user; the User service enforces this.
- `ListUsers` is cursor-paginated by `(created_at DESC, id DESC)`; the token is
  bound to the caller's authorization scope.
- No `space_id` anywhere in v1.
- `echoes.author_id` and `files.uploader_id` never change.
- Users are disabled, not hard-deleted; a hard delete would orphan authorship.
  If erasure is required, replace `author_id`/`uploader_id` with a tombstone
  user and keep the rows.
- Deleting an Echo cascades `echo_files`, `echo_tags`, `echo_extensions`, and
  `reactions`; File rows survive until garbage collection.
- A File is garbage only when no `echo_files` row and no `users.avatar_file_id`
  points at it; every future reference must join this check.
- `tags.slug` is unique; `lower(tags.name)` is unique; usage is computed.
- `reactions` is unique on `(user_id, echo_id, type)`.
- A comment parent must belong to the same Echo (`(echo_id, parent_id)` composite FK); deleting an Echo cascades its comments.
- Comment moderation is a status (`pending|approved|rejected`), while deletion is `deleted_at`. A hidden parent stays as a tombstone when an approved child still needs the edge; children are never cascade-hidden.
- Guest comments require an author name and email snapshot and have `author_id = NULL`; signed-in comments require `author_id` and derive their name from the user at write time. `ip_hash` is an HMAC, never a raw address.
- Visibility is a three-value string, never a boolean.
- `version` starts at 1 and increments only when a field changes; updates use
  `WHERE id = ? AND version = ?`.

## 7. API alignment

The proto files mirror these entities. Read-only projections are marked in the
comments and are never stored: `Echo.username` is resolved from `author_id`,
`Tag.usage_count` is computed from `echo_tags`, and `File.status` is derived
from its lifecycle timestamps.

- `proto/api/echo.proto`: `visibility` (three values), `author_id`, attachment
  `position`, `tag_ids` on input, `EchoExtension.schema_version`, `version`,
  and reaction `type` replace the old `private`, `user_id`, `emoji`, and
  `TagInput`.
- `proto/api/files.proto`: `storage_id` + `storage_key`, `uploader_id`,
  `visibility`, `checksum`, `version`, and lifecycle timestamps replace
  `kind`, `ref_url`, `access`, `object_key`, `width`, and `height`.
- `proto/api/user.proto`: `avatar_file_id`, `timezone`, `version`, and
  timestamps replace the avatar URL; `DeleteUser` is removed because accounts
  are disabled, not hard-deleted; `TransferOwnership` remains the only owner
  transition.
- `proto/api/comments.proto`: public comments omit email, IP hash, user agent,
  and moderation status; `AdminComment` adds them behind `comment:moderate`.
  Threads keep arbitrary parent links but only expose approved comments and
  the tombstones needed to preserve approved replies.

## Non-goals

- Multiple Spaces, shared Spaces, or cross-Space content.
- Custom roles, per-object ACLs, or a general RBAC engine.
- Soft-deleted users or anonymous ownership of content.
- Anonymous reactions in v1.
