# Ech0

Ech0 is a self-hosted, single-space microblog. Each instance hosts exactly
one Space and one local Timeline.

## Domain Language

### Core

**Space**:  
The single collaboration boundary of one Instance. It owns the user set and all
content but is not a database entity. Content belongs to a User, not directly
to the Space.  
_Not_: a tenant, workspace, or database row.  
_Avoid_: tenant, workspace, group

**User**:  
The profile and public identity of one account: username, nickname, email, role,
status, avatar, locale, and timezone. Authentication data is stored separately.  
_Not_: an authentication record.  
_Avoid_: account (as a synonym for the profile), member (as a synonym for User)

**Username**:  
The unique public handle of a User and its key in URLs. It is restricted to a
conservative ASCII alphabet.  
_Avoid_: nickname (as a synonym), display name

**Nickname**:  
The non-unique display name of a User. Empty means "use the Username".  
_Avoid_: username (as a synonym), handle

**Role**:  
The user-management rank of a User: `owner`, `admin`, or `member`, ordered
`member < admin < owner`. Exactly one User is the owner.  
_Not_: a permission or content-access grant.  
_Avoid_: permission, group, ACL

**Actor**:  
An authenticated subject together with its effective scopes. It is the only
identity shape used by policy. The zero value represents an anonymous Actor.  
_Not_: a User row or a stored permission set.  
_Avoid_: principal, user (when meaning effective authority)

**Setup**:  
The one-way lifecycle from an empty database to a claimed owner.  
_Avoid_: registration, onboarding, first user

### Content

**Echo**:
The content aggregate: an immutable author, Markdown content, and references to
Files and Tags rather than ownership. `kind` selects its product surface:
`echo` is the short post read inline, `article` is long-form writing with a
title and a reading page.
_Avoid_: post, memo, note, tweet, status

**Article**:
An Echo with `kind=article`. It has a title and renders on `/articles/{id}`.
It is not a second aggregate, table, or wire resource.
_Avoid_: page, document, blog post

**Draft**:
An Echo with `status=draft`: author-only, excluded from public read paths, and
never published (or withdrawn after publishing). MAY be empty.
_Avoid_: unpublished post, private post

**Published**:
An Echo with `status=published`; readable according to its Visibility and
carrying `published_at` from its latest publish transition.
_Avoid_: live, released

**Timeline**:  
The local Instance's reader-facing sequence of Echoes a viewer may read. It is
not a stored collection.  
_Avoid_: feed (for local content), stream

**Attachment**:  
One ordered File reference inside an Echo. The position belongs to the
Echo–File relationship, not to the File. A File is attached to at most one Echo.  
_Not_: the File itself or an authorization grant.  
_Avoid_: echo file, media item, upload

**Echo extension**:  
The optional one-to-one rich payload of an Echo, keyed by `echo_id`. It has no
independent identity and stores versioned opaque JSON.  
_Avoid_: embed, card, metadata

**Layout**:  
The presentation preset for an Echo's Attachments: `waterfall`, `grid`,
`horizontal`, `carousel`, `stack`, or `none`.  
_Avoid_: display mode, view style

**Visibility**:  
The read scope of an Echo: `public` for anyone, `protected` for signed-in users,
and `private` for the author alone.  
_Not_: a boolean or a property of a File.  
_Avoid_: privacy, access level, public flag

**Tag**:  
A shared label referenced by Echoes through typed IDs. Each normalized name
identifies one Tag. Usage counts are computed on read.  
_Avoid_: category, label, keyword

**Tag name**:  
The display name of a Tag, unique case-insensitively.  
_Avoid_: tag title, label

**Tag slug**:  
The unique, URL-safe lookup key of a Tag. It is derived lossily from the name,
so collisions must be resolved by the caller.  
_Avoid_: tag key, tag ID, normalized name

**Reaction**:  
One actor's typed response to one Echo, keyed by `(echo, type, actor)`. The
actor is a User or a Visitor. It has no independent identity and is immutable.  
_Not_: binary approval (that is a Like), a generic response type for Comments.  
_Avoid_: like (as the generic term), vote, favorite

**Reaction type**:  
One key in the fixed reaction catalog: `haha`, `wow`, `sad`, `cry`, `party`, `full_moon`, `new_moon`, `fire`, `mind_blown`, `melon`, `dead`, `think`, `eyes`, or `clown`,
each with its display emoji. `like` is deliberately not a reaction key.  
_Avoid_: emoji, reaction ID

**Like**:  
One actor's binary endorsement of one Echo, keyed by `(echo, actor)`. It is
separate from Reaction and carries no type. Visitor likes count toward the
total; the member portion can be listed.  
_Not_: a ReactionType, a vote.  
_Avoid_: heart (for this action), favorite, reaction

**Visitor**:  
A server-signed, non-credential browser identity that may like or react without
an account. Its stored key is a digest of the signed cookie, it is never merged
into a User, and it never authorizes anything else.  
_Avoid_: guest user, anonymous user, account

**Comment**:  
A message under an Echo and an aggregate of its own. It supports arbitrary reply
depth through an adjacency list and captures an immutable author snapshot.
A guest Comment has no User row.  
_Not_: part of the Echo aggregate or a separate reply type.  
_Avoid_: reply (as a separate type), message, review

**Guest comment**:  
A Comment without a User row. It relies on its author snapshot and requires an
author name and email.  
_Avoid_: anonymous comment, external comment

**Comment status**:  
The moderation state of a Comment: `pending`, `approved`, or `rejected`. Only
approved, undeleted Comments are public. Deletion is tracked separately by
`deleted_at`.  
_Avoid_: hidden state, deleted flag

**Author snapshot**:  
The immutable author name, email, and website copied onto a Comment at write
time. Public projections never expose the email.  
_Avoid_: profile reference, denormalized User

**Tombstone**:  
A hidden Comment retained to preserve a parent edge required by an approved
reply.  
_Avoid_: soft delete, hidden comment

### Files

**File**:  
One stored object or URL reference, together with its lifetime metadata.  
_Not_: an Attachment; an Attachment is the relationship that places a File
inside an Echo.  
_Avoid_: attachment (as a synonym), upload, asset, image

**Managed file**:  
A File whose bytes are stored by Ech0. A storage mount and object key locate it,
and it carries a checksum.  
_Avoid_: uploaded file, local file

**Linked file**:  
A File that references an upstream HTTP(S) URL instead of storing bytes. It
carries no stored size or checksum.  
_Avoid_: remote file, external file, proxy file

**File owner**:  
The single authorization parent of a File: `upload`, `echo`, `avatar`, or
`system`. It determines who may read the bytes.  
_Not_: a visibility column or a second access grant.  
_Avoid_: visibility, permission, ACL

**File status**:  
The derived lifecycle state of a File: `active` or `deleting`.  
_Avoid_: deleted flag, state column

### Authentication

**Credential**:  
One session or API token. It is an auth aggregate separate from User. It stores
only a secret hash and carries scopes, audience, expiry, and `auth_at`, the last
proof of possession for freshness-gated actions.  
_Not_: a Password verifier.  
_Avoid_: password, token (as the generic term), login

**Auth identity**:  
The mapping from one external provider subject to a local User.  
_Not_: an account or a source of roles.  
_Avoid_: account, OAuth user, provider profile

**Password**:  
The verifier row for one User, separate from User and Credential.  
_Avoid_: credential, hash (as the concept)

**Passkey**:  
One WebAuthn credential. The local row ID differs from the authenticator's
credential ID.  
_Avoid_: security key, biometric login

**WebAuthn ceremony**:  
Short-lived server-side challenge state for passkey registration or login.  
_Not_: a Credential.  
_Avoid_: challenge, passkey session

**Device code**:  
One OAuth 2.0 device authorization grant. The device code is stored as a hash;
the user code is entered by the user.  
_Avoid_: pairing code, login code

### Notifications & Integration

**Notification**:  
An append-only user-facing fact with an opaque, versioned payload. The
notification feature owns its kind catalog.  
_Not_: a bus event.  
_Avoid_: event (reserved for the event bus), message, alert

**Notification recipient**:  
One User's inbox entry for a Notification, with independent read and archive
state.  
_Avoid_: subscriber, delivery

**Notification delivery**:  
One outbound retry track for a Notification recipient, currently email.
In-app delivery is the recipient entry, not a delivery.  
_Not_: the inbox entry.  
_Avoid_: channel, inbox row

**Notification preference**:  
A per-User override for one notification category and outbound channel. A missing
row means "follow the site policy".  
_Avoid_: subscription, opt-in

**Webhook**:  
An administrator-configured outbound endpoint. Events are an exact-topic
allowlist, never a wildcard. The secret is sealed and never returned or logged.  
_Avoid_: callback, subscription, integration

**Connect peer**:  
One Ech0 Instance this installation subscribes to. Ech0 stores the peer's
profile snapshot and probe state, not its remote Echoes.  
_Not_: a mutual federation relationship.  
_Avoid_: remote server, federation peer, mirror

**Connect feed**:  
The live, merged view of Echoes from Connect peers. Nothing is persisted, and
it is separate from the local Timeline.  
_Avoid_: timeline, aggregate feed, cache

### Identifiers & Consistency

**Canonical ID**:  
The typed UUIDv7 stored in the database. It carries no prefix and is not exposed
as an API identifier.  
_Avoid_: raw ID, database ID, UUID string, public ID

**Wire ID**:  
The prefixed transport form of a Canonical ID, such as `echo_<uuid>` or
`user_<uuid>`. Feature code parses it through `entity.Parse*`; a failed parse
is never accepted as a valid ID.  
_Avoid_: Canonical ID, slug (for IDs), public ID

**Version**:  
The optimistic-concurrency counter on a mutable row. It starts at 1, increments
only when a field changes, and updates require `WHERE id AND version`.  
_Not_: the settings revision, which is a separate counter.  
_Avoid_: revision, etag

## Naming

The definitions above are normative. This table is a quick reference.

| Prefer | Avoid |
| --- | --- |
| Space | tenant, workspace, group |
| User | account (as a synonym), member (as a synonym for User) |
| Username | nickname (as a synonym), display name |
| Nickname | username (as a synonym), handle |
| Role | permission, group, ACL |
| Actor | principal, user (when meaning effective authority) |
| Setup | registration, onboarding, first user |
| Echo | post, memo, note, tweet, status |
| Timeline | feed (for local content), stream |
| Attachment | echo file, media item, upload |
| Echo extension | embed, card, metadata |
| Layout | display mode, view style |
| Visibility | privacy, access level, public flag |
| Tag | category, label, keyword |
| Reaction | like (as the generic term), vote, favorite |
| Like | heart (for this action), favorite, reaction |
| Visitor | guest user, anonymous user, account |
| Comment | reply (as a separate type), message, review |
| Comment status | hidden state, deleted flag |
| File | attachment (as a synonym), upload, asset, image |
| File owner | visibility, permission, ACL |
| Credential | password, token (as the generic term), login |
| Auth identity | account, OAuth user, provider profile |
| Passkey | security key, biometric login |
| Notification | event (reserved for the event bus), message, alert |
| Notification recipient | subscriber, delivery |
| Notification delivery | channel, inbox row |
| Webhook | callback, subscription, integration |
| Connect peer | remote server, federation peer, mirror |
| Connect feed | timeline, aggregate feed, cache |
| Canonical ID | raw ID, database ID, UUID string, public ID |
| Wire ID | Canonical ID, slug (for IDs), public ID |
| Version | revision, etag |
