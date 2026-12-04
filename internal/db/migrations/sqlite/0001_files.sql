-- files is the domain row for one stored object or one URL reference.
-- Timestamps are unix nanoseconds in INTEGER: predictable across drivers,
-- BIGINT on Postgres. status is derived from deleting_at and is never stored.
--
-- uploader_id references users, which is created after this file. SQLite
-- resolves the foreign key at write time; closed dev starts from an empty
-- database, so there is no legacy row to backfill.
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

CREATE INDEX files_live ON files (deleting_at, created_at DESC);
CREATE INDEX files_purge ON files (purge_at) WHERE purge_at IS NOT NULL;
CREATE INDEX files_lease ON files (gc_lease_until) WHERE gc_lease_until IS NOT NULL;
CREATE INDEX files_uploader ON files (uploader_id, created_at DESC);
