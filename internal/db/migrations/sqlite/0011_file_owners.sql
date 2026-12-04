-- File read authority comes from one owner row. There is no per-file
-- visibility column.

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

-- A file can be attached to at most one Echo. Existing duplicates fail here
-- instead of being silently assigned to one of them.
DROP INDEX IF EXISTS echo_files_file;
CREATE UNIQUE INDEX echo_files_file ON echo_files (file_id);

INSERT INTO file_owners (file_id, owner_kind, owner_id, updated_at)
SELECT id, 'upload', COALESCE(uploader_id, ''), updated_at FROM files;

-- Echo attachments win over profile/system references: a public avatar must
-- never make a private Echo attachment public.
UPDATE file_owners
SET owner_kind = 'echo',
    owner_id = (SELECT echo_id FROM echo_files WHERE file_id = file_owners.file_id),
    updated_at = (SELECT updated_at FROM files WHERE id = file_owners.file_id)
WHERE owner_kind = 'upload'
  AND EXISTS (SELECT 1 FROM echo_files WHERE file_id = file_owners.file_id);

UPDATE file_owners
SET owner_kind = 'avatar',
    owner_id = (SELECT id FROM users WHERE avatar_file_id = file_owners.file_id LIMIT 1),
    updated_at = (SELECT updated_at FROM files WHERE id = file_owners.file_id)
WHERE owner_kind = 'upload'
  AND file_id IN (SELECT avatar_file_id FROM users WHERE avatar_file_id IS NOT NULL);

UPDATE file_owners
SET owner_kind = 'system',
    owner_id = 'logo',
    updated_at = (SELECT updated_at FROM files WHERE id = file_owners.file_id)
WHERE owner_kind = 'upload'
  AND file_id = (
    SELECT json_extract(value, '$.logo_file_id') FROM settings
    WHERE key = 'setting.system'
      AND json_extract(value, '$.logo_file_id') IS NOT NULL
      AND json_extract(value, '$.logo_file_id') <> ''
    LIMIT 1
  );
