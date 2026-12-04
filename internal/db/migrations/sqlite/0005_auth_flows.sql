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
  created_at  INTEGER NOT NULL
);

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
