-- Back to photos only. A document row cannot satisfy the narrower constraint,
-- so it is dropped with the rollback rather than silently kept.
ALTER TABLE chat_attachments RENAME TO chat_attachments_new;

CREATE TABLE chat_attachments (
    id TEXT PRIMARY KEY,
    user_id INTEGER NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    session_id INTEGER NOT NULL REFERENCES chat_sessions(id) ON DELETE CASCADE,
    filename TEXT NOT NULL,
    kind TEXT NOT NULL CHECK (kind IN ('jpeg', 'png')),
    bytes INTEGER NOT NULL,
    sha256 TEXT NOT NULL,
    created_at INTEGER NOT NULL DEFAULT (unixepoch())
);

INSERT INTO chat_attachments (id, user_id, session_id, filename, kind, bytes, sha256, created_at)
SELECT id, user_id, session_id, filename, kind, bytes, sha256, created_at
FROM chat_attachments_new WHERE kind IN ('jpeg', 'png');

DROP TABLE chat_attachments_new;

CREATE INDEX IF NOT EXISTS idx_chat_attachments_created
    ON chat_attachments(created_at);
