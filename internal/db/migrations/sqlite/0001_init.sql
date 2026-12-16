-- 0001_init.sql is the complete schema of a new database. Ech0 has no released
-- version, so history is squashed here; every later change is a new numbered
-- file applied on top, and sqlc reads this directory in file-name order.
--
-- Structure only. Conventions: resources/docs/dev/sql-style.md.

-- files: one stored object or URL reference; status is derived from deleting_at.
CREATE TABLE files (
  id               TEXT PRIMARY KEY,
  uploader_id      TEXT REFERENCES users(id) ON DELETE SET NULL,
  owner_kind       TEXT NOT NULL,
  owner_id         TEXT NOT NULL,
  owner_since      INTEGER NOT NULL,
  kind             TEXT NOT NULL,
  name             TEXT NOT NULL,
  alt              TEXT NOT NULL DEFAULT '',
  mime_type        TEXT NOT NULL DEFAULT '',
  size             INTEGER NOT NULL,
  checksum         TEXT NOT NULL DEFAULT '',
  storage_id       TEXT NOT NULL DEFAULT '',
  storage_key      TEXT NOT NULL DEFAULT '',
  url              TEXT NOT NULL DEFAULT '',
  deleting_at      INTEGER,
  purge_at         INTEGER,
  gc_lease_until   INTEGER,
  version          INTEGER NOT NULL DEFAULT 1,
  created_at       INTEGER NOT NULL,
  updated_at       INTEGER NOT NULL
) STRICT;

-- Live managed objects are unique; tombstones keep their key until swept.
CREATE UNIQUE INDEX idx_files_storage_id_storage_key ON files (storage_id, storage_key)
  WHERE kind = 'managed' AND deleting_at IS NULL;
CREATE INDEX idx_files_created_at_id ON files (created_at DESC, id DESC);
CREATE INDEX idx_files_uploader_id ON files (uploader_id) WHERE uploader_id IS NOT NULL;
CREATE INDEX idx_files_purge_at ON files (purge_at) WHERE purge_at IS NOT NULL;
CREATE INDEX idx_files_gc_lease_until ON files (gc_lease_until) WHERE gc_lease_until IS NOT NULL;

-- users
CREATE TABLE users (
  id             TEXT PRIMARY KEY,
  username       TEXT NOT NULL,
  nickname       TEXT NOT NULL DEFAULT '',
  email          TEXT NOT NULL DEFAULT '',
  role           TEXT NOT NULL,
  status         TEXT NOT NULL,
  avatar_file_id TEXT REFERENCES files(id) ON DELETE RESTRICT,
  locale         TEXT NOT NULL DEFAULT '',
  timezone       TEXT NOT NULL DEFAULT '',
  version        INTEGER NOT NULL DEFAULT 1,
  created_at     INTEGER NOT NULL,
  updated_at     INTEGER NOT NULL
) STRICT;

CREATE UNIQUE INDEX idx_users_username ON users (lower(username));
CREATE UNIQUE INDEX idx_users_email ON users (lower(email)) WHERE email <> '';
CREATE UNIQUE INDEX idx_users_role ON users (role) WHERE role = 'owner';
CREATE INDEX idx_users_created_at_id ON users (created_at DESC, id DESC);
CREATE INDEX idx_users_avatar_file_id ON users (avatar_file_id)
  WHERE avatar_file_id IS NOT NULL;

-- user_passwords
CREATE TABLE user_passwords (
  user_id       TEXT PRIMARY KEY REFERENCES users(id) ON DELETE CASCADE,
  password_hash TEXT NOT NULL,
  updated_at    INTEGER NOT NULL
) STRICT;

-- auth_identities
CREATE TABLE auth_identities (
  id         TEXT PRIMARY KEY,
  user_id    TEXT NOT NULL REFERENCES users(id) ON DELETE CASCADE,
  provider   TEXT NOT NULL,
  subject    TEXT NOT NULL,
  created_at INTEGER NOT NULL,
  UNIQUE (provider, subject)
) STRICT;

CREATE INDEX idx_auth_identities_user_id ON auth_identities (user_id);

-- credentials
CREATE TABLE credentials (
  id           TEXT PRIMARY KEY,
  user_id      TEXT NOT NULL REFERENCES users(id) ON DELETE CASCADE,
  kind         TEXT NOT NULL,
  secret_hash  BLOB NOT NULL UNIQUE,
  name         TEXT NOT NULL DEFAULT '',
  scopes       TEXT NOT NULL DEFAULT '[]',
  audience     TEXT NOT NULL DEFAULT '',
  client_id    TEXT NOT NULL DEFAULT '',
  expires_at   INTEGER NOT NULL,
  revoked_at   INTEGER,
  last_used_at INTEGER,
  auth_at      INTEGER NOT NULL,
  created_at   INTEGER NOT NULL,
  updated_at   INTEGER NOT NULL
) STRICT;

CREATE INDEX idx_credentials_user_id_kind ON credentials (user_id, kind);
CREATE INDEX idx_credentials_user_id_client_id ON credentials (user_id, client_id)
  WHERE client_id <> '';
CREATE INDEX idx_credentials_expires_at ON credentials (expires_at) WHERE revoked_at IS NULL;

-- settings: one typed config group per row; a missing row means defaults.
CREATE TABLE settings (
  key              TEXT PRIMARY KEY,
  value            TEXT NOT NULL,
  revision         INTEGER NOT NULL DEFAULT 1,
  applied_revision INTEGER NOT NULL DEFAULT 0,
  apply_error      TEXT NOT NULL DEFAULT '',
  applied_at       INTEGER,
  updated_at       INTEGER NOT NULL,
  updated_by       TEXT NOT NULL DEFAULT ''
) STRICT;

-- app_kv: internal process state; not settings, no HTTP surface.
CREATE TABLE app_kv (
  namespace  TEXT NOT NULL,
  key        TEXT NOT NULL,
  value      TEXT NOT NULL,
  expires_at INTEGER,
  created_at INTEGER NOT NULL,
  updated_at INTEGER NOT NULL,
  PRIMARY KEY (namespace, key)
) STRICT;

CREATE INDEX idx_app_kv_expires_at ON app_kv (expires_at) WHERE expires_at IS NOT NULL;

-- tags
CREATE TABLE tags (
  id         TEXT PRIMARY KEY,
  name       TEXT NOT NULL,
  slug       TEXT NOT NULL,
  version    INTEGER NOT NULL DEFAULT 1,
  created_at INTEGER NOT NULL,
  updated_at INTEGER NOT NULL
) STRICT;

CREATE UNIQUE INDEX idx_tags_slug ON tags (slug);
CREATE UNIQUE INDEX idx_tags_name ON tags (lower(name));

-- echoes: one aggregate, two surfaces. kind and status are written explicitly
-- on every insert; there is no default. status and published_at move together,
-- and an Article is the only kind allowed a title. A published Article must
-- carry one, so the timeline never renders an untitled article.
CREATE TABLE echoes (
  id           TEXT PRIMARY KEY,
  author_id    TEXT NOT NULL REFERENCES users(id) ON DELETE RESTRICT,
  kind         TEXT NOT NULL,
  title        TEXT NOT NULL,
  content      TEXT NOT NULL DEFAULT '',
  status       TEXT NOT NULL,
  published_at INTEGER,
  layout       TEXT NOT NULL DEFAULT 'waterfall',
  visibility   TEXT NOT NULL DEFAULT 'public',
  version      INTEGER NOT NULL DEFAULT 1,
  created_at   INTEGER NOT NULL,
  updated_at   INTEGER NOT NULL,
  CHECK (kind IN ('echo', 'article')),
  CHECK (status IN ('draft', 'published')),
  CHECK ((status = 'published') = (published_at IS NOT NULL)),
  CHECK (kind = 'article' OR title = ''),
  CHECK (status = 'draft' OR kind = 'echo' OR length(trim(title)) > 0)
) STRICT;

-- The timeline is the published set, newest publication first. Drafts are
-- listed per author by last edit and never enter the public indexes.
CREATE INDEX idx_echoes_timeline ON echoes (published_at DESC, id DESC)
  WHERE status = 'published';
CREATE INDEX idx_echoes_drafts ON echoes (author_id, updated_at DESC, id DESC)
  WHERE status = 'draft';
CREATE INDEX idx_echoes_author_id_published_at_id ON echoes (author_id, published_at DESC, id DESC)
  WHERE status = 'published';
CREATE INDEX idx_echoes_updated_at_id ON echoes (updated_at DESC, id DESC)
  WHERE visibility = 'public' AND status = 'published';

-- echo_files: a File belongs to at most one Echo, so the File is the key.
-- is_cover marks an Article's cover; the partial unique index keeps it single.
CREATE TABLE echo_files (
  file_id  TEXT PRIMARY KEY REFERENCES files(id) ON DELETE RESTRICT,
  echo_id  TEXT NOT NULL REFERENCES echoes(id) ON DELETE CASCADE,
  position INTEGER NOT NULL,
  is_cover INTEGER NOT NULL DEFAULT 0 CHECK (is_cover IN (0, 1)),
  UNIQUE (echo_id, position)
) STRICT;

CREATE UNIQUE INDEX idx_echo_files_cover ON echo_files (echo_id)
  WHERE is_cover = 1;

-- echo_tags
CREATE TABLE echo_tags (
  echo_id TEXT NOT NULL REFERENCES echoes(id) ON DELETE CASCADE,
  tag_id  TEXT NOT NULL REFERENCES tags(id) ON DELETE CASCADE,
  PRIMARY KEY (echo_id, tag_id)
) STRICT;

CREATE INDEX idx_echo_tags_tag_id ON echo_tags (tag_id);

-- echo_extensions: one extension per Echo; echoes.version serializes edits.
CREATE TABLE echo_extensions (
  echo_id        TEXT PRIMARY KEY REFERENCES echoes(id) ON DELETE CASCADE,
  type           TEXT NOT NULL,
  schema_version INTEGER NOT NULL DEFAULT 1,
  payload        TEXT NOT NULL,
  created_at     INTEGER NOT NULL,
  updated_at     INTEGER NOT NULL
) STRICT;

-- echo_likes: one row per (echo, actor). An actor is exactly one of a member
-- (user_id) or a browser Visitor (visitor_key, the hex SHA-256 of the signed
-- cookie's UUID). Like is binary and separate from the typed reaction table.
CREATE TABLE echo_likes (
  echo_id     TEXT NOT NULL REFERENCES echoes(id) ON DELETE CASCADE,
  user_id     TEXT REFERENCES users(id) ON DELETE CASCADE,
  visitor_key TEXT,
  created_at  INTEGER NOT NULL,
  CHECK ((user_id IS NULL) <> (visitor_key IS NULL))
) STRICT;

CREATE UNIQUE INDEX ux_echo_likes_member
  ON echo_likes (echo_id, user_id) WHERE user_id IS NOT NULL;

CREATE UNIQUE INDEX ux_echo_likes_visitor
  ON echo_likes (echo_id, visitor_key) WHERE visitor_key IS NOT NULL;

-- reactions: one row per (echo, type, actor). The actor follows the same
-- exclusive convention as echo_likes; a reaction type is a typed expression.
CREATE TABLE reactions (
  echo_id     TEXT NOT NULL REFERENCES echoes(id) ON DELETE CASCADE,
  type        TEXT NOT NULL,
  user_id     TEXT REFERENCES users(id) ON DELETE CASCADE,
  visitor_key TEXT,
  created_at  INTEGER NOT NULL,
  CHECK ((user_id IS NULL) <> (visitor_key IS NULL))
) STRICT;

CREATE UNIQUE INDEX ux_reactions_member
  ON reactions (echo_id, type, user_id) WHERE user_id IS NOT NULL;

CREATE UNIQUE INDEX ux_reactions_visitor
  ON reactions (echo_id, type, visitor_key) WHERE visitor_key IS NOT NULL;

-- webauthn_credentials
CREATE TABLE webauthn_credentials (
  id              TEXT PRIMARY KEY,
  user_id         TEXT NOT NULL REFERENCES users(id) ON DELETE CASCADE,
  credential_id   BLOB NOT NULL UNIQUE,
  public_key      BLOB NOT NULL,
  sign_count      INTEGER NOT NULL DEFAULT 0,
  name            TEXT NOT NULL DEFAULT '',
  aaguid          BLOB NOT NULL DEFAULT X'',
  transports      TEXT NOT NULL DEFAULT '[]',
  backup_eligible INTEGER NOT NULL DEFAULT 0,
  backup_state    INTEGER NOT NULL DEFAULT 0,
  compromised_at  INTEGER,
  created_at      INTEGER NOT NULL,
  last_used_at    INTEGER
) STRICT;

CREATE INDEX idx_webauthn_credentials_user_id ON webauthn_credentials (user_id);

-- webauthn_sessions
CREATE TABLE webauthn_sessions (
  ceremony_id TEXT PRIMARY KEY,
  kind        TEXT NOT NULL,
  user_id     TEXT REFERENCES users(id) ON DELETE CASCADE,
  data        TEXT NOT NULL,
  expires_at  INTEGER NOT NULL,
  created_at  INTEGER NOT NULL
) STRICT;

CREATE INDEX idx_webauthn_sessions_expires_at ON webauthn_sessions (expires_at);
CREATE INDEX idx_webauthn_sessions_user_id ON webauthn_sessions (user_id)
  WHERE user_id IS NOT NULL;

-- oauth_login_states
CREATE TABLE oauth_login_states (
  state_hash   BLOB PRIMARY KEY,
  provider     TEXT NOT NULL,
  verifier     TEXT NOT NULL,
  redirect_uri TEXT NOT NULL,
  expires_at   INTEGER NOT NULL,
  created_at   INTEGER NOT NULL,
  nonce        TEXT NOT NULL DEFAULT '',
  link_user_id TEXT REFERENCES users(id) ON DELETE CASCADE,
  step_up_user_id TEXT REFERENCES users(id) ON DELETE CASCADE,
  step_up_credential_id TEXT NOT NULL DEFAULT '',
  return_to    TEXT NOT NULL DEFAULT ''
) STRICT;

CREATE INDEX idx_oauth_login_states_link_user_id ON oauth_login_states (link_user_id)
  WHERE link_user_id IS NOT NULL;

CREATE INDEX idx_oauth_login_states_step_up_user_id ON oauth_login_states (step_up_user_id)
  WHERE step_up_user_id IS NOT NULL;

CREATE INDEX idx_oauth_login_states_expires_at ON oauth_login_states (expires_at);

-- oauth_codes
CREATE TABLE oauth_codes (
  code_hash      BLOB PRIMARY KEY,
  client_id      TEXT NOT NULL,
  user_id        TEXT NOT NULL REFERENCES users(id) ON DELETE CASCADE,
  redirect_uri   TEXT NOT NULL,
  scopes         TEXT NOT NULL DEFAULT '[]',
  audience       TEXT NOT NULL DEFAULT 'mcp',
  code_challenge TEXT NOT NULL,
  expires_at     INTEGER NOT NULL,
  consumed_at    INTEGER,
  created_at     INTEGER NOT NULL
) STRICT;

CREATE INDEX idx_oauth_codes_expires_at ON oauth_codes (expires_at);
CREATE INDEX idx_oauth_codes_user_id ON oauth_codes (user_id);

-- device_codes
CREATE TABLE device_codes (
  device_hash      BLOB PRIMARY KEY,
  user_code        TEXT NOT NULL UNIQUE,
  user_id          TEXT REFERENCES users(id) ON DELETE CASCADE,
  scopes           TEXT NOT NULL DEFAULT '[]',
  audience         TEXT NOT NULL DEFAULT 'device',
  client_id        TEXT NOT NULL DEFAULT '',
  status           TEXT NOT NULL DEFAULT 'pending',
  interval_seconds INTEGER NOT NULL DEFAULT 5,
  expires_at       INTEGER NOT NULL,
  last_polled_at   INTEGER,
  created_at       INTEGER NOT NULL,
  approved_at      INTEGER
) STRICT;

CREATE INDEX idx_device_codes_expires_at ON device_codes (expires_at);
CREATE INDEX idx_device_codes_user_id ON device_codes (user_id)
  WHERE user_id IS NOT NULL;

-- oauth_refresh_tokens
CREATE TABLE oauth_refresh_tokens (
  token_hash BLOB PRIMARY KEY,
  family_id  TEXT NOT NULL,
  client_id  TEXT NOT NULL,
  user_id    TEXT NOT NULL REFERENCES users(id) ON DELETE CASCADE,
  scopes     TEXT NOT NULL DEFAULT '[]',
  audience   TEXT NOT NULL DEFAULT 'mcp',
  status     TEXT NOT NULL DEFAULT 'active',
  expires_at INTEGER NOT NULL,
  rotated_at INTEGER,
  revoked_at INTEGER,
  created_at INTEGER NOT NULL
) STRICT;

CREATE INDEX idx_oauth_refresh_tokens_family_id_status ON oauth_refresh_tokens (family_id, status);
CREATE INDEX idx_oauth_refresh_tokens_expires_at ON oauth_refresh_tokens (expires_at);
CREATE INDEX idx_oauth_refresh_tokens_user_id ON oauth_refresh_tokens (user_id);

-- webhooks
CREATE TABLE webhooks (
  id              TEXT PRIMARY KEY,
  name            TEXT NOT NULL,
  url             TEXT NOT NULL,
  secret          TEXT NOT NULL,
  events          TEXT NOT NULL,
  enabled         INTEGER NOT NULL DEFAULT 1,
  last_status_code INTEGER NOT NULL DEFAULT 0,
  last_error      TEXT NOT NULL DEFAULT '',
  last_attempt_at INTEGER,
  version         INTEGER NOT NULL DEFAULT 1,
  created_at      INTEGER NOT NULL,
  updated_at      INTEGER NOT NULL
) STRICT;

CREATE UNIQUE INDEX idx_webhooks_name ON webhooks (lower(name));

-- comments: the author snapshot is stored so guests and deleted accounts keep history.
CREATE TABLE comments (
  id             TEXT PRIMARY KEY,
  echo_id        TEXT NOT NULL REFERENCES echoes(id) ON DELETE CASCADE,
  parent_id      TEXT,
  author_id      TEXT REFERENCES users(id) ON DELETE RESTRICT,
  author_name    TEXT NOT NULL DEFAULT '',
  author_email   TEXT NOT NULL DEFAULT '',
  author_website TEXT NOT NULL DEFAULT '',
  content        TEXT NOT NULL,
  status         TEXT NOT NULL DEFAULT 'pending',
  source         TEXT NOT NULL DEFAULT 'guest',
  pinned         INTEGER NOT NULL DEFAULT 0,
  ip_hash        TEXT NOT NULL DEFAULT '',
  user_agent     TEXT NOT NULL DEFAULT '',
  created_at     INTEGER NOT NULL,
  updated_at     INTEGER NOT NULL,
  version        INTEGER NOT NULL DEFAULT 1,
  deleted_at     INTEGER,
  UNIQUE (echo_id, id),
  FOREIGN KEY (echo_id, parent_id) REFERENCES comments (echo_id, id) ON DELETE CASCADE
) STRICT;

CREATE INDEX idx_comments_echo_id_created_at_id ON comments (echo_id, created_at, id);
CREATE INDEX idx_comments_created_at_id ON comments (created_at DESC, id DESC);
CREATE INDEX idx_comments_echo_id_parent_id ON comments (echo_id, parent_id);
CREATE INDEX idx_comments_ip_hash_created_at ON comments (ip_hash, created_at DESC)
  WHERE ip_hash <> '';
CREATE INDEX idx_comments_author_email_created_at ON comments (author_email, created_at DESC)
  WHERE author_email <> '';
CREATE INDEX idx_comments_author_id_created_at ON comments (author_id, created_at DESC)
  WHERE author_id IS NOT NULL;

-- file_metadata: display metadata for one File; kind decides which columns matter.
CREATE TABLE file_metadata (
  file_id    TEXT PRIMARY KEY REFERENCES files(id) ON DELETE CASCADE,
  kind       TEXT NOT NULL,
  payload    TEXT NOT NULL DEFAULT '',
  updated_at INTEGER NOT NULL
) STRICT;

-- notifications: the immutable fact. Kind is opaque to the schema; the
-- notification feature owns the catalog and decodes payload by kind/version.
CREATE TABLE notifications (
  id              TEXT PRIMARY KEY,
  kind            TEXT NOT NULL,
  category        TEXT NOT NULL,
  actor_id        TEXT REFERENCES users(id) ON DELETE SET NULL,
  subject_type    TEXT NOT NULL,
  subject_id      TEXT NOT NULL,
  payload         TEXT NOT NULL,
  payload_version INTEGER NOT NULL DEFAULT 1,
  created_at      INTEGER NOT NULL
) STRICT;

CREATE INDEX idx_notifications_created_at ON notifications (created_at DESC, id DESC);
CREATE INDEX idx_notifications_subject ON notifications (subject_type, subject_id);

-- notification_recipients is the in-app inbox. Read state is per recipient.
CREATE TABLE notification_recipients (
  notification_id TEXT NOT NULL REFERENCES notifications(id) ON DELETE CASCADE,
  user_id         TEXT NOT NULL REFERENCES users(id) ON DELETE CASCADE,
  read_at         INTEGER,
  archived_at     INTEGER,
  created_at      INTEGER NOT NULL,
  PRIMARY KEY (notification_id, user_id)
) STRICT;

CREATE INDEX idx_notification_recipients_inbox
  ON notification_recipients (user_id, read_at, created_at DESC);
CREATE INDEX idx_notification_recipients_unread
  ON notification_recipients (user_id) WHERE read_at IS NULL;

-- notification_deliveries is the outbound work queue and delivery log. In-app
-- never writes here. Push and SMS are accepted vocabulary, not implementations.
CREATE TABLE notification_deliveries (
  notification_id TEXT NOT NULL REFERENCES notifications(id) ON DELETE CASCADE,
  user_id         TEXT NOT NULL REFERENCES users(id) ON DELETE CASCADE,
  channel         TEXT NOT NULL,
  status          TEXT NOT NULL,
  attempts        INTEGER NOT NULL DEFAULT 0,
  next_attempt_at INTEGER NOT NULL,
  last_error      TEXT NOT NULL DEFAULT '',
  sent_at         INTEGER,
  PRIMARY KEY (notification_id, user_id, channel)
) STRICT;

CREATE INDEX idx_notification_deliveries_due
  ON notification_deliveries (status, next_attempt_at);

-- Only rows that differ from the kind's defaults are stored.
CREATE TABLE notification_preferences (
  user_id    TEXT NOT NULL REFERENCES users(id) ON DELETE CASCADE,
  category   TEXT NOT NULL,
  channel    TEXT NOT NULL,
  enabled    INTEGER NOT NULL,
  updated_at INTEGER NOT NULL,
  PRIMARY KEY (user_id, category, channel)
) STRICT;

-- connect_peers is the instance's subscription list. It stores the remote
-- profile snapshot and probe state; peer Echoes are never stored.
CREATE TABLE connect_peers (
  id            TEXT PRIMARY KEY,
  instance_id   TEXT NOT NULL UNIQUE,
  url           TEXT NOT NULL UNIQUE,
  name          TEXT NOT NULL DEFAULT '',
  description   TEXT NOT NULL DEFAULT '',
  logo_url      TEXT NOT NULL DEFAULT '',
  version       TEXT NOT NULL DEFAULT '',
  locale        TEXT NOT NULL DEFAULT '',
  status        TEXT NOT NULL DEFAULT 'unknown',
  last_error    TEXT NOT NULL DEFAULT '',
  enabled       INTEGER NOT NULL DEFAULT 1,
  last_probe_at INTEGER,
  created_at    INTEGER NOT NULL,
  updated_at    INTEGER NOT NULL
) STRICT;

CREATE INDEX idx_connect_peers_created_at_id ON connect_peers (created_at DESC, id DESC);
