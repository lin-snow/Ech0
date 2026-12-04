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

-- One thread reads in creation order; both directions can scan this index.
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
