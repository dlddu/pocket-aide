DROP INDEX IF EXISTS idx_chat_attachments_created;
DROP INDEX IF EXISTS idx_chat_attachments_owner;
DROP TABLE IF EXISTS chat_attachments;
ALTER TABLE chat_sessions DROP COLUMN queued_attachments;
