-- What a sent message carried, so the sender can tell later what they sent
-- (PRD-AI채팅 AC1).
--
-- `chat_attachments` cannot answer this. That table is a transfer copy: the row
-- and its file are deleted together twenty-four hours after the upload, and a
-- conversation outlives them by months. Re-opening a conversation after the
-- sweep showed a photo-only message as an empty bubble — the send had worked
-- and left nothing behind that said so.
--
-- So this is the record, and only the record: the name, the format, the size
-- and the digest of each file, in the order it was attached. No bytes. Keeping
-- the bytes would be keeping a library of every photo anyone ever sent, which
-- is what the twenty-four hour sweep exists to refuse; the sender gets to know
-- *which* file it was, not to download it again.
CREATE TABLE IF NOT EXISTS chat_message_attachments (
    message_id INTEGER NOT NULL REFERENCES chat_messages(id) ON DELETE CASCADE,
    -- The order the person attached them in, so the row set re-reads as the
    -- message rather than as a set.
    position INTEGER NOT NULL,
    filename TEXT NOT NULL,
    -- No CHECK on the format, unlike chat_attachments. That column constrains
    -- what this build will *accept*; this one records what was *sent*, and a
    -- format a later build stops offering must still read back as itself
    -- rather than fail the migration that drops it.
    kind TEXT NOT NULL,
    bytes INTEGER NOT NULL,
    sha256 TEXT NOT NULL,
    PRIMARY KEY (message_id, position)
);
