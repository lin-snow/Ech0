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
