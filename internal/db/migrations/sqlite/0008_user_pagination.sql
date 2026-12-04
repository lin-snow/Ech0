-- Users are listed newest-first with the id tiebreak.
CREATE INDEX users_created ON users (created_at DESC, id DESC);
