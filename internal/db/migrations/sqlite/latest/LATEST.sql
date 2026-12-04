-- LATEST is the schema of a brand-new database, applied in one transaction
-- when schema_migrations is empty. Existing databases never read this file;
-- they walk the numbered migrations instead. It must produce exactly the
-- schema that replaying every numbered file does (internal/db/migrate_test.go
-- fails when it drifts).
--
-- covers: 0001_files 0002_settings 0003_identity 0004_content 0005_auth_flows 0006_oauth_refresh 0007_file_pagination 0008_user_pagination 0009_webhooks 0010_comments 0011_file_owners

-- files is the domain row for one stored object or one URL reference.
-- Timestamps are unix nanoseconds in INTEGER: predictable across drivers,
-- BIGINT on Postgres. status is derived from deleting_at and is never stored.
CREATE TABLE files (
  id             TEXT PRIMARY KEY,              -- UUID canonical string
  uploader_id    TEXT REFERENCES users(id) ON DELETE RESTRICT,
  kind           TEXT NOT NULL CHECK (kind IN ('managed', 'linked')),
  name           TEXT NOT NULL,
  mime_type      TEXT NOT NULL DEFAULT '',
  size           INTEGER NOT NULL CHECK (size >= 0),
  checksum       TEXT NOT NULL DEFAULT '',
  storage_id     TEXT NOT NULL DEFAULT '',      -- managed: mount id
  storage_key    TEXT NOT NULL DEFAULT '',      -- managed: object key
  url            TEXT NOT NULL DEFAULT '',      -- linked: absolute http(s) URL
  deleting_at    INTEGER,                       -- non-NULL = no new references
  purge_at       INTEGER,
  gc_lease_until INTEGER,
  version        INTEGER NOT NULL DEFAULT 1 CHECK (version >= 1),
  created_at     INTEGER NOT NULL,
  updated_at     INTEGER NOT NULL,
  CHECK (
    (kind = 'managed' AND storage_id <> '' AND storage_key <> '' AND url = '')
    OR
    (kind = 'linked' AND storage_id = '' AND storage_key = '' AND url <> ''
      AND size = 0 AND checksum = '')
  )
);

-- Two live rows must never point at the same object. Tombstones are excluded:
-- they keep their key until the sweep removes the row.
CREATE UNIQUE INDEX files_live_key ON files (storage_id, storage_key)
  WHERE kind = 'managed' AND deleting_at IS NULL;

CREATE INDEX files_live ON files (deleting_at, created_at DESC, id DESC);
CREATE INDEX files_purge ON files (purge_at) WHERE purge_at IS NOT NULL;
CREATE INDEX files_lease ON files (gc_lease_until) WHERE gc_lease_until IS NOT NULL;
CREATE INDEX files_uploader ON files (uploader_id, created_at DESC, id DESC);

-- One owner per file. The owner is the authorization parent for every read:
-- an Echo attachment follows the Echo, an avatar/logo is public, and an
-- unbound upload is visible only to its uploader.
CREATE TABLE file_owners (
  file_id    TEXT PRIMARY KEY REFERENCES files(id) ON DELETE CASCADE,
  owner_kind TEXT NOT NULL CHECK (owner_kind IN ('upload', 'echo', 'avatar', 'system')),
  owner_id   TEXT NOT NULL,
  updated_at INTEGER NOT NULL
);

CREATE INDEX file_owners_owner ON file_owners (owner_kind, owner_id, updated_at DESC);

-- Identity is profile data only. Passwords, external identities, and
-- sessions/tokens are separate rows so an account can exist without any one
-- authentication method.

CREATE TABLE users (
  id             TEXT PRIMARY KEY,              -- UUID canonical string
  username       TEXT NOT NULL,
  email          TEXT NOT NULL DEFAULT '',      -- '' = absent
  role           TEXT NOT NULL CHECK (role IN ('owner', 'admin', 'member')),
  status         TEXT NOT NULL CHECK (status IN ('active', 'disabled')),
  avatar_file_id TEXT REFERENCES files(id) ON DELETE RESTRICT,
  locale         TEXT NOT NULL DEFAULT '',
  timezone       TEXT NOT NULL DEFAULT '',
  version        INTEGER NOT NULL DEFAULT 1 CHECK (version >= 1),
  created_at     INTEGER NOT NULL,
  updated_at     INTEGER NOT NULL,
  CHECK (role <> 'owner' OR status = 'active')
);

-- Usernames are handles, not display names: ASCII, case-insensitive.
CREATE UNIQUE INDEX users_username ON users (lower(username));
CREATE UNIQUE INDEX users_email ON users (lower(email)) WHERE email <> '';
-- At most one owner. The transfer transaction is what guarantees at least one.
CREATE UNIQUE INDEX users_single_owner ON users (role) WHERE role = 'owner';
CREATE INDEX users_created ON users (created_at DESC, id DESC);

CREATE TABLE user_passwords (
  user_id       TEXT PRIMARY KEY REFERENCES users(id) ON DELETE CASCADE,
  password_hash TEXT NOT NULL,
  updated_at    INTEGER NOT NULL
);

CREATE TABLE auth_identities (
  id         TEXT PRIMARY KEY,                  -- UUID canonical string
  user_id    TEXT NOT NULL REFERENCES users(id) ON DELETE CASCADE,
  provider   TEXT NOT NULL,                     -- oidc, passkey, ...
  subject    TEXT NOT NULL,                     -- provider-local stable subject
  created_at INTEGER NOT NULL,
  UNIQUE (provider, subject)
);

CREATE INDEX auth_identities_user ON auth_identities (user_id);

CREATE TABLE credentials (
  id           TEXT PRIMARY KEY,                -- UUID canonical string
  user_id      TEXT NOT NULL REFERENCES users(id) ON DELETE CASCADE,
  kind         TEXT NOT NULL CHECK (kind IN ('session', 'token')),
  secret_hash  BLOB NOT NULL UNIQUE,            -- SHA-256 of the opaque secret
  name         TEXT NOT NULL DEFAULT '',
  scopes       TEXT NOT NULL DEFAULT '[]' CHECK (json_valid(scopes)),
  audience     TEXT NOT NULL DEFAULT '',
  expires_at   INTEGER NOT NULL,
  revoked_at   INTEGER,
  last_used_at INTEGER,
  created_at   INTEGER NOT NULL,
  updated_at   INTEGER NOT NULL
);

CREATE INDEX credentials_user ON credentials (user_id, kind);
CREATE INDEX credentials_expiry ON credentials (expires_at) WHERE revoked_at IS NULL;

-- settings stores one typed configuration group per row. value is JSON, or an
-- AES-GCM envelope for groups that contain secrets. A missing row means the
-- code defaults apply; defaults are never materialized.
CREATE TABLE settings (
  key              TEXT PRIMARY KEY,
  value            TEXT NOT NULL,
  revision         INTEGER NOT NULL DEFAULT 1 CHECK (revision >= 1),
  applied_revision INTEGER NOT NULL DEFAULT 0 CHECK (applied_revision >= 0),
  apply_error      TEXT NOT NULL DEFAULT '',
  applied_at       INTEGER,
  updated_at       INTEGER NOT NULL,
  updated_by       TEXT NOT NULL DEFAULT ''
);

-- app_kv is internal process state: migration markers, job progress, cache,
-- and the instance signing secret. It is not a settings store and has no
-- generic HTTP surface.
CREATE TABLE app_kv (
  namespace  TEXT NOT NULL,
  key        TEXT NOT NULL,
  value      TEXT NOT NULL,
  expires_at INTEGER,
  created_at INTEGER NOT NULL,
  updated_at INTEGER NOT NULL,
  PRIMARY KEY (namespace, key)
);

CREATE INDEX app_kv_expires_at ON app_kv (expires_at)
WHERE expires_at IS NOT NULL;

-- Content aggregates. Echo owns its attachment/tag links and its extension;
-- File, Tag, and Reaction stay independent rows.

CREATE TABLE tags (
  id         TEXT PRIMARY KEY,                  -- UUID canonical string
  name       TEXT NOT NULL,
  slug       TEXT NOT NULL,
  version    INTEGER NOT NULL DEFAULT 1 CHECK (version >= 1),
  created_at INTEGER NOT NULL,
  updated_at INTEGER NOT NULL
);

CREATE UNIQUE INDEX tags_slug ON tags (slug);
CREATE UNIQUE INDEX tags_name ON tags (lower(name));

CREATE TABLE echoes (
  id         TEXT PRIMARY KEY,                  -- UUID canonical string
  author_id  TEXT NOT NULL REFERENCES users(id) ON DELETE RESTRICT,
  content    TEXT NOT NULL DEFAULT '',
  layout     TEXT NOT NULL DEFAULT 'waterfall'
               CHECK (layout IN ('waterfall', 'grid', 'horizontal', 'carousel', 'stack', 'none')),
  visibility TEXT NOT NULL DEFAULT 'public'
               CHECK (visibility IN ('public', 'protected', 'private')),
  version    INTEGER NOT NULL DEFAULT 1 CHECK (version >= 1),
  created_at INTEGER NOT NULL,
  updated_at INTEGER NOT NULL
);

-- Public feed and author feed are the two hot paths.
CREATE INDEX echoes_feed ON echoes (created_at DESC, id DESC)
  WHERE visibility = 'public';
CREATE INDEX echoes_author ON echoes (author_id, created_at DESC, id DESC);

CREATE TABLE echo_files (
  echo_id  TEXT NOT NULL REFERENCES echoes(id) ON DELETE CASCADE,
  file_id  TEXT NOT NULL REFERENCES files(id) ON DELETE RESTRICT,
  position INTEGER NOT NULL CHECK (position >= 0),
  PRIMARY KEY (echo_id, file_id),
  UNIQUE (echo_id, position)
);

CREATE UNIQUE INDEX echo_files_file ON echo_files (file_id);

CREATE TABLE echo_tags (
  echo_id TEXT NOT NULL REFERENCES echoes(id) ON DELETE CASCADE,
  tag_id  TEXT NOT NULL REFERENCES tags(id) ON DELETE CASCADE,
  PRIMARY KEY (echo_id, tag_id)
);

CREATE INDEX echo_tags_tag ON echo_tags (tag_id);

-- One extension per Echo. echo_id is the primary key, so there is no separate
-- extension identity or version; echoes.version serializes edits.
CREATE TABLE echo_extensions (
  echo_id        TEXT PRIMARY KEY REFERENCES echoes(id) ON DELETE CASCADE,
  type           TEXT NOT NULL,
  schema_version INTEGER NOT NULL DEFAULT 1 CHECK (schema_version >= 1),
  payload        TEXT NOT NULL CHECK (json_valid(payload)),
  created_at     INTEGER NOT NULL,
  updated_at     INTEGER NOT NULL
);

CREATE TABLE reactions (
  id         TEXT PRIMARY KEY,                  -- UUID canonical string
  user_id    TEXT NOT NULL REFERENCES users(id) ON DELETE CASCADE,
  echo_id    TEXT NOT NULL REFERENCES echoes(id) ON DELETE CASCADE,
  type       TEXT NOT NULL,
  created_at INTEGER NOT NULL,
  UNIQUE (user_id, echo_id, type)
);

CREATE INDEX reactions_echo ON reactions (echo_id, type);

-- Ceremony and flow state for passkeys, OAuth login, OAuth authorization
-- codes, and the device grant. None of these rows is a user credential; they
-- are short-lived protocol state with an expiry.

CREATE TABLE webauthn_credentials (
  id              TEXT PRIMARY KEY,             -- UUID canonical string
  user_id         TEXT NOT NULL REFERENCES users(id) ON DELETE CASCADE,
  credential_id   BLOB NOT NULL UNIQUE,         -- raw WebAuthn credential id
  public_key      BLOB NOT NULL,
  sign_count      INTEGER NOT NULL DEFAULT 0,
  transports      TEXT NOT NULL DEFAULT '[]' CHECK (json_valid(transports)),
  backup_eligible INTEGER NOT NULL DEFAULT 0,
  backup_state    INTEGER NOT NULL DEFAULT 0,
  created_at      INTEGER NOT NULL,
  last_used_at    INTEGER
);

CREATE INDEX webauthn_credentials_user ON webauthn_credentials (user_id);

CREATE TABLE webauthn_sessions (
  ceremony_id TEXT PRIMARY KEY,
  kind        TEXT NOT NULL CHECK (kind IN ('registration', 'login')),
  user_id     TEXT REFERENCES users(id) ON DELETE CASCADE,
  data        TEXT NOT NULL CHECK (json_valid(data)),
  expires_at  INTEGER NOT NULL,
  created_at  INTEGER NOT NULL
);

CREATE INDEX webauthn_sessions_expiry ON webauthn_sessions (expires_at);

CREATE TABLE oauth_login_states (
  state_hash  BLOB PRIMARY KEY,
  provider    TEXT NOT NULL,
  verifier    TEXT NOT NULL,
  redirect_uri TEXT NOT NULL,
  expires_at  INTEGER NOT NULL,
  created_at  INTEGER NOT NULL ,
  nonce        TEXT NOT NULL DEFAULT '');

CREATE INDEX oauth_login_states_expiry ON oauth_login_states (expires_at);

CREATE TABLE oauth_codes (
  code_hash      BLOB PRIMARY KEY,
  client_id      TEXT NOT NULL,
  user_id        TEXT NOT NULL REFERENCES users(id) ON DELETE CASCADE,
  redirect_uri   TEXT NOT NULL,
  scopes         TEXT NOT NULL DEFAULT '[]' CHECK (json_valid(scopes)),
  audience       TEXT NOT NULL DEFAULT 'mcp',
  code_challenge TEXT NOT NULL,
  expires_at     INTEGER NOT NULL,
  consumed_at    INTEGER,
  created_at     INTEGER NOT NULL
);

CREATE INDEX oauth_codes_expiry ON oauth_codes (expires_at) WHERE consumed_at IS NULL;

CREATE TABLE device_codes (
  device_hash    BLOB PRIMARY KEY,
  user_code      TEXT NOT NULL UNIQUE,
  user_id        TEXT REFERENCES users(id) ON DELETE CASCADE,
  scopes         TEXT NOT NULL DEFAULT '[]' CHECK (json_valid(scopes)),
  audience       TEXT NOT NULL DEFAULT 'device',
  status         TEXT NOT NULL DEFAULT 'pending'
                   CHECK (status IN ('pending', 'approved', 'expired')),
  interval_seconds INTEGER NOT NULL DEFAULT 5,
  expires_at     INTEGER NOT NULL,
  last_polled_at INTEGER,
  created_at     INTEGER NOT NULL,
  approved_at    INTEGER
);

CREATE INDEX device_codes_expiry ON device_codes (expires_at);

CREATE TABLE oauth_refresh_tokens (
  token_hash  BLOB PRIMARY KEY,
  family_id   TEXT NOT NULL,
  client_id   TEXT NOT NULL,
  user_id     TEXT NOT NULL REFERENCES users(id) ON DELETE CASCADE,
  scopes      TEXT NOT NULL DEFAULT '[]' CHECK (json_valid(scopes)),
  audience    TEXT NOT NULL DEFAULT 'mcp',
  status      TEXT NOT NULL DEFAULT 'active'
                CHECK (status IN ('active', 'rotated', 'revoked')),
  expires_at  INTEGER NOT NULL,
  rotated_at  INTEGER,
  created_at  INTEGER NOT NULL
);

CREATE INDEX oauth_refresh_tokens_family ON oauth_refresh_tokens (family_id, status);
CREATE INDEX oauth_refresh_tokens_expiry ON oauth_refresh_tokens (expires_at);

-- Webhook endpoints are a domain table: each row has lifecycle, a sealed
-- secret, and operational status. They are not a settings group.
CREATE TABLE webhooks (
  id              TEXT PRIMARY KEY,
  name            TEXT NOT NULL CHECK (name <> ''),
  url             TEXT NOT NULL CHECK (url <> ''),
  secret          TEXT NOT NULL,
  events          TEXT NOT NULL CHECK (json_valid(events)),
  enabled         INTEGER NOT NULL DEFAULT 1 CHECK (enabled IN (0, 1)),
  last_status     TEXT NOT NULL DEFAULT ''
                    CHECK (last_status IN ('', 'success', 'failed')),
  last_error      TEXT NOT NULL DEFAULT '',
  last_attempt_at INTEGER,
  version         INTEGER NOT NULL DEFAULT 1 CHECK (version >= 1),
  created_at      INTEGER NOT NULL,
  updated_at      INTEGER NOT NULL
);

CREATE UNIQUE INDEX webhooks_name ON webhooks (lower(name));

-- Comments are their own aggregate. The author snapshot is stored with the
-- row so a guest never needs a synthetic user and a deleted account does not
-- erase comment history. parent_id is an adjacency edge; the composite FK
-- keeps a reply under the same Echo as its parent.
CREATE TABLE comments (
  id             TEXT PRIMARY KEY,
  echo_id        TEXT NOT NULL REFERENCES echoes(id) ON DELETE CASCADE,
  parent_id      TEXT,
  author_id      TEXT REFERENCES users(id) ON DELETE RESTRICT,
  author_name    TEXT NOT NULL DEFAULT '',
  author_email   TEXT NOT NULL DEFAULT '',
  author_website TEXT NOT NULL DEFAULT '',
  content        TEXT NOT NULL,
  status         TEXT NOT NULL DEFAULT 'pending'
                   CHECK (status IN ('pending', 'approved', 'rejected')),
  source         TEXT NOT NULL DEFAULT 'guest'
                   CHECK (source IN ('guest', 'member', 'integration')),
  hot            INTEGER NOT NULL DEFAULT 0 CHECK (hot IN (0, 1)),
  ip_hash        TEXT NOT NULL DEFAULT '',
  user_agent     TEXT NOT NULL DEFAULT '',
  created_at     INTEGER NOT NULL,
  updated_at     INTEGER NOT NULL,
  version        INTEGER NOT NULL DEFAULT 1 CHECK (version >= 1),
  deleted_at     INTEGER,
  CHECK (content <> '' AND length(content) <= 1000),
  CHECK (length(author_name) <= 100),
  CHECK (length(author_email) <= 254),
  CHECK (length(author_website) <= 512),
  CHECK (length(user_agent) <= 512),
  CHECK (parent_id IS NULL OR parent_id <> id),
  CHECK (source <> 'guest' OR author_id IS NULL),
  CHECK (source <> 'member' OR author_id IS NOT NULL),
  CHECK (source <> 'guest' OR author_email <> ''),
  CHECK (author_id IS NOT NULL OR author_name <> ''),
  UNIQUE (echo_id, id),
  FOREIGN KEY (echo_id, parent_id) REFERENCES comments (echo_id, id) ON DELETE CASCADE
);

CREATE INDEX comments_echo ON comments (echo_id, created_at, id);
CREATE INDEX comments_feed_public ON comments (created_at DESC, id DESC)
  WHERE status = 'approved' AND deleted_at IS NULL;
CREATE INDEX comments_moderation ON comments (status, created_at DESC, id DESC);
CREATE INDEX comments_parent ON comments (parent_id, created_at, id);
CREATE INDEX comments_rate_ip ON comments (ip_hash, created_at DESC)
  WHERE ip_hash <> '';
CREATE INDEX comments_rate_email ON comments (author_email, created_at DESC)
  WHERE author_email <> '';
CREATE INDEX comments_rate_author ON comments (author_id, created_at DESC)
  WHERE author_id IS NOT NULL;
CREATE INDEX comments_hot ON comments (created_at DESC, id DESC)
  WHERE hot = 1 AND status = 'approved' AND deleted_at IS NULL;
