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

CREATE INDEX echo_files_file ON echo_files (file_id);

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
