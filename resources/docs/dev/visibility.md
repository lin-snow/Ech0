# Visibility

Status: implemented. File read authority comes from a single owner row, not
from a per-file visibility value. Echo attachments are read through their Echo;
unbound uploads stay private to the uploader.

Scope: who may read an Echo, an attachment, and a File's bytes. Out of scope:
write/update/delete policy, upload quotas, orphan and pending-file GC, signed
CDN URLs, comments, and reactions.

Normative language: MUST, SHOULD, MAY per RFC 2119.

## 1. Decision

Visibility belongs to the business resource that owns the content.

```
Echo owns visibility for its attachments.
File owns bytes and lifecycle only.
file_owners names the one parent that authorizes a read.
```

Rules:

1. `File` has no `visibility` field. `file_owners` has exactly one row per
   File.
2. A File is attached to at most one Echo. `echo_files.file_id` is unique.
3. Reading attachment bytes resolves the owner first:
   `echo` -> `EchoRead`; `avatar`/`system` -> public; `upload` -> uploader.
4. An unbound File is not public. Only its uploader may read it.
5. Role is a capability grant, not a visibility grant. `admin` and `owner` do
   not bypass `private` Echo visibility; moderation stays a separate action.
6. `echo_files` is the ownership edge for attachments. It does not grant
   access to any other Echo, and it does not make a File public by itself.

Why not copy `Echo.visibility` into `File`: one File with multiple parents has
no single answer, and copying creates drift when the Echo changes. Why single
parent: it removes the ambiguity instead of defining a union rule that every
future caller must remember.

## 2. Owner model

```
file_owners
  file_id     PRIMARY KEY REFERENCES files(id) ON DELETE CASCADE
  owner_kind  upload | echo | avatar | system
  owner_id    uploader id, echo id, user id, or "logo"
  updated_at  unix nanoseconds
```

| Kind | `owner_id` | Read rule |
| --- | --- | --- |
| `upload` | uploader user id | uploader only |
| `echo` | Echo id | `EchoRead(actor, echo)` |
| `avatar` | user id | public |
| `system` | `logo` | public |

`files.uploader_id` remains the audit field and the fallback when an Echo
attachment is detached. It is not the read authority for an attached File.

Owner transitions:

- upload -> echo when a File is attached to an Echo;
- echo -> upload when the last attachment edge is removed;
- upload -> avatar/system when a profile or system asset is selected;
- avatar/system -> upload only when no other profile or settings reference
  remains.

A File owned by one Echo cannot be attached to another Echo. A profile or
system asset cannot be an Echo attachment. The database enforces one owner;
the repository returns `ErrFileOwnerConflict` on a stale or illegal transition.

## 3. Read rules

### 3.1 Echo

| Echo visibility | Who may read |
| --- | --- |
| `public` | anyone, signed in or not |
| `protected` | authenticated actor with `echo:private` |
| `private` | author with `echo:private`; nobody else |

`private` denial is 404, not 403, so the caller cannot distinguish "exists but
forbidden" from "missing". `protected` without a credential is 401; with a
credential but without the scope is 403.

### 3.2 File bytes

`GET/HEAD /files/{id}/content` loads the active File, then its owner:

```
upload -> actor is authenticated and actor.id == owner_id
echo   -> EchoRead(actor, echo)
avatar -> public
system -> public
```

The response is the File's bytes, `Content-Type`, checksum ETag, and Range
semantics. A missing owner row is 404; never fall back to uploader or public.

`GET /files/{id}` is metadata: uploader or `file:manage`. It does not grant
bytes.

### 3.3 Echo attachments

`echo_files(echo_id, file_id, position)` is the attachment edge. `file_id` is
unique, so an attachment has one Echo parent.

Attachment reads use the same `/files/{id}/content` route: the owner row points
at the Echo, and `FileService` authorizes `EchoRead`. There is no second URL
and no File-level visibility check. A File ID alone is sufficient only because
the owner row supplies the parent decision.

Attachment mutations are explicit and versioned:

```
PUT    /api/v1/echo/{echo_id}/attachments/{file_id}   {"position": 2}
DELETE /api/v1/echo/{echo_id}/attachments/{file_id}
```

Both bump the Echo version and accept `expected_version`. `PUT` is an upsert:
it adds a new attachment or moves an existing one. `DELETE` on an absent edge
is a successful no-op. The full `PUT /api/v1/echo/{id}` remains atomic and
replaces the whole attachment list.

### 3.4 Unbound File

| Caller | Result |
| --- | --- |
| uploader | may preview metadata and bytes |
| anyone else, including admin | 404 |
| anonymous | 404 |

`file:manage` covers metadata and deletion, not preview bytes. If operators
later need to inspect abandoned uploads, add an explicit moderation action
rather than widening `file:manage`.

### 3.5 Public non-Echo assets

Avatar and system logo are public owner kinds:

- `users.avatar_file_id` MUST point to a finalized File owned by `avatar`.
  `UserService` checks uploader identity; `repository.Users.UpdateProfile`
  changes the owner in the same transaction as the profile update.
- `setting.System.LogoFileID` MUST point to a finalized File owned by `system`.
  The settings handler claims the owner before committing the settings row.
- These Files MUST NOT be Echo attachment targets. `claimEchoOwner` rejects
  them, and `claimPublicOwner` only takes `upload` owners.

If a File could be both an avatar and an Echo attachment, the avatar route
would make it public and bypass the private Echo. That is why ownership is
single across every reference, not only `echo_files`.

## 4. HTTP surface

All byte routes remain under `/files/`; the file mux owns them.

| Route | Policy |
| --- | --- |
| `GET/HEAD /files/{id}/content` | owner row: upload/echo/avatar/system |
| `GET /files/{id}` | uploader, or `file:manage` |
| `PATCH /files/{id}` | uploader, or `file:manage` |
| `DELETE /files/{id}` | uploader, or `file:manage`; owner must be `upload` |
| `PUT /files/{id}/content` | resumable upload; uploader |
| `POST /files/{id}:commit` | finalize a pending upload; uploader |

`Cache-Control`:

- `avatar`/`system`: `public, max-age=31536000, immutable`;
- `echo` public: public cache allowed after the owner decision; current code
  streams through the server, so it uses `private, no-store` conservatively;
- `echo` protected/private and `upload`: `private, no-store`.

Errors use the existing `apierror` contract: 401 for a missing credential on
`protected`, 403 for a missing scope, 404 for `private`/missing owner/missing
File.

Echo projections need only `echo_files[].file.id`; the client builds
`/files/${file.id}/content`. The URL does not contain the Echo id.

## 5. Service boundary

Authorization stays in the use case; storage stays policy-free.

```go
// FileService.Content is the one byte entrance.
func (s *FileService) Content(
    ctx context.Context, actor authz.Actor, id entity.FileID, rng *storage.Range,
) (entity.File, *storage.Object, error) {
    f, err := s.active(ctx, id)
    if err != nil { return entity.File{}, nil, err }
    owner, err := s.repo.Owner(ctx, id)
    if err != nil { return entity.File{}, nil, err }
    if err := s.authorizeOwner(ctx, actor, owner); err != nil {
        return entity.File{}, nil, err
    }
    return f, s.stg.Read(ctx, f, rng)
}
```

- `authorizeOwner` maps `upload` to uploader identity, `echo` to
  `authz.EchoRead`, and `avatar`/`system` to public.
- `storage.Storage` never sees an actor, owner, or visibility.
- Echo attachment mutations live in `EchoService` and `repository.Echoes`; they
  do not duplicate File policy.
- The HTTP handler performs no authorization itself.

## 6. Data model changes

```
files
  - visibility                 -- removed
  ... uploader_id, storage_id, storage_key, lifecycle timestamps

file_owners
  file_id PRIMARY KEY, owner_kind, owner_id, updated_at

echo_files
  echo_id, file_id, position
  UNIQUE (file_id)             -- one Echo per File
```

Migration `0011_file_owners.sql`:

1. Drops `files.visibility`.
2. Creates `file_owners` and its owner index.
3. Replaces the non-unique `echo_files_file` index with a unique one. Duplicate
   rows fail the migration instead of being silently assigned to one Echo.
4. Backfills `upload` from `files.uploader_id`, then upgrades rows referenced
   by `echo_files`, `users.avatar_file_id`, and the system logo. Echo wins over
   avatar/logo to avoid publishing a private attachment through a profile.
5. Backfills a missing uploader as an empty `owner_id`; such a File remains
   readable only by the internal path, never by an anonymous actor.

Rollback is a forward migration: restore `files.visibility` and drop
`file_owners`; do not edit an applied migration.

## 7. Tests

- Anonymous `GET /files/{publicEchoAttachment}/content` returns 200.
- Anonymous `GET /files/{protectedEchoAttachment}/content` returns 401.
- An authenticated actor without `echo:private` gets 403 on protected.
- Non-author gets 404 on private; author gets 200.
- A File attached to Echo A cannot be read through Echo B: the owner row is A,
  and the `echo_files.file_id` unique index prevents a second edge.
- A File ID with no edge is uploader-only.
- An attached File cannot be deleted through the file manager; owner kind is not
  `upload`.
- Avatar/logo direct reads work for anonymous readers.
- `HEAD`, `Range`, `If-None-Match`, and ETag behavior match the existing
  content route.
- Attachment `PUT`/`DELETE` bump the Echo version; stale `expected_version` is
  a conflict; deleting an absent edge is a no-op.
- `echo_files.file_id` and `file_owners.file_id` uniqueness are enforced by the
  database, not only by a service pre-check.

## 8. Non-goals

- Orphan and pending-file GC. This change does not add a sweep; unbound Files
  remain until explicitly deleted. The current `files.sweep` still only reaps
  tombstones. A future design needs a complete reference check (`file_owners`,
  `echo_files`, `users.avatar_file_id`, system logo) before deleting bytes.
- Multi-parent File reuse. If it is added later, the read route MUST carry an
  explicit parent context and define union semantics; a File-level visibility
  field is still the wrong fix.
- Admin read of `private` Echoes. Add `echo:moderate` or a dedicated action if
  that requirement appears; do not fold it into role visibility.
- Signed CDN URLs. Public Echo attachments may be presigned later; the owner
  decision still happens before minting the URL.
- A general ReBAC/ACL engine. One owner row and the existing policy functions
  are sufficient at this scale.
