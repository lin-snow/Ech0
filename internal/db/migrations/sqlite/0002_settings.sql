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
