-- Dropping this loses the record of what sent messages carried; the messages
-- themselves are untouched, and read back as they did before the table — a
-- photo-only message as an empty bubble.
DROP TABLE IF EXISTS chat_message_attachments;
