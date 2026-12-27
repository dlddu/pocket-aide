-- Photos a chat message carries, held only long enough to hand to the session.
--
-- The bytes live on the data volume beside the database rather than in a BLOB
-- column: a 10 MiB photo read through SQLite would be a 10 MiB allocation per
-- send, and the file is streamed to the platform instead.
--
-- This is a transfer copy, not a library. `created_at` is what the 24-hour
-- sweep reads, and the row and its file are deleted together.
CREATE TABLE IF NOT EXISTS chat_attachments (
    id TEXT PRIMARY KEY,
    user_id INTEGER NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    session_id INTEGER NOT NULL REFERENCES chat_sessions(id) ON DELETE CASCADE,
    filename TEXT NOT NULL,
    kind TEXT NOT NULL CHECK (kind IN ('jpeg', 'png')),
    bytes INTEGER NOT NULL,
    sha256 TEXT NOT NULL,
    created_at INTEGER NOT NULL DEFAULT (unixepoch())
);

-- The sweep reads oldest-first across every user.
CREATE INDEX IF NOT EXISTS idx_chat_attachments_created
    ON chat_attachments(created_at);

-- Attachments held with a message that is waiting behind a running turn, as a
-- JSON array of ids. They have to survive a restart for the same reason the
-- queued text does: the turn that would have sent them dies with the process,
-- and the app's next poll is what sends them (PRD-AI채팅 AC1).
ALTER TABLE chat_sessions ADD COLUMN queued_attachments TEXT;
