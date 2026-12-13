-- How far into the turn that starts at transcript_offset the user has already
-- been given (as an interrupted answer) when this server stopped following it.
-- 0 means transcript_offset is a turn boundary with nothing delivered past it.
ALTER TABLE chat_sessions ADD COLUMN transcript_delivered INTEGER NOT NULL DEFAULT 0;
