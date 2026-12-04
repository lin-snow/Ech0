-- OIDC nonce binding and OAuth 2.1 refresh-token rotation.

ALTER TABLE oauth_login_states ADD COLUMN nonce TEXT NOT NULL DEFAULT '';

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
