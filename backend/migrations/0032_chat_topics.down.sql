ALTER TABLE chat_sessions DROP COLUMN queued_topic_id;
DROP INDEX IF EXISTS idx_chat_messages_topic;
ALTER TABLE chat_messages DROP COLUMN topic_run;
ALTER TABLE chat_messages DROP COLUMN topic_kind;
ALTER TABLE chat_messages DROP COLUMN topic_id;
DROP TABLE IF EXISTS chat_topic_tasks;
DROP TABLE IF EXISTS chat_topic_note_attachments;
DROP TABLE IF EXISTS chat_topic_notes;
DROP TABLE IF EXISTS chat_topics;
