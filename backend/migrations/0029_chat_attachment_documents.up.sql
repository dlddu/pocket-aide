-- Documents join photos as chat attachments (PRD-AI채팅 AC1).
--
-- SQLite cannot alter a CHECK constraint, so the table is rebuilt with the
-- wider one. The rows are copied rather than dropped: a photo somebody attached
-- a minute before this migration ran is still waiting to be sent.
ALTER TABLE chat_attachments RENAME TO chat_attachments_old;

CREATE TABLE chat_attachments (
    id TEXT PRIMARY KEY,
    user_id INTEGER NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    session_id INTEGER NOT NULL REFERENCES chat_sessions(id) ON DELETE CASCADE,
    filename TEXT NOT NULL,
    kind TEXT NOT NULL CHECK (kind IN ('jpeg', 'png', 'pdf', 'text')),
    bytes INTEGER NOT NULL,
    sha256 TEXT NOT NULL,
    created_at INTEGER NOT NULL DEFAULT (unixepoch())
);

INSERT INTO chat_attachments (id, user_id, session_id, filename, kind, bytes, sha256, created_at)
SELECT id, user_id, session_id, filename, kind, bytes, sha256, created_at FROM chat_attachments_old;

DROP TABLE chat_attachments_old;

CREATE INDEX IF NOT EXISTS idx_chat_attachments_created
    ON chat_attachments(created_at);
