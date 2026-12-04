-- Keyset pagination needs the id tiebreak on every created_at index.
DROP INDEX files_live;
CREATE INDEX files_live ON files (deleting_at, created_at DESC, id DESC);

DROP INDEX files_uploader;
CREATE INDEX files_uploader ON files (uploader_id, created_at DESC, id DESC);

