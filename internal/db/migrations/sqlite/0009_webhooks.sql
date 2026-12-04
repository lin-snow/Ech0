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
