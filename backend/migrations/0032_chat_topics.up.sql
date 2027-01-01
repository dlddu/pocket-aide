-- Topics a person parks beside the one conversation (PRD-AI채팅 AC17~AC20).
-- They group messages; they never split the codex session's context.
CREATE TABLE IF NOT EXISTS chat_topics (
    id INTEGER PRIMARY KEY AUTOINCREMENT,
    user_id INTEGER NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    session_id INTEGER NOT NULL REFERENCES chat_sessions(id) ON DELETE CASCADE,
    title TEXT NOT NULL,
    title_source TEXT NOT NULL DEFAULT 'auto' CHECK (title_source IN ('auto', 'ai', 'user')),
    state TEXT NOT NULL DEFAULT 'waiting' CHECK (state IN ('waiting', 'active', 'held', 'done')),
    position INTEGER NOT NULL DEFAULT 0,
    needs_context INTEGER NOT NULL DEFAULT 1,
    -- The platform session that has heard what was said in the topic.
    told_session TEXT NOT NULL DEFAULT '',
    summary_agreed TEXT NOT NULL DEFAULT '',
    summary_result TEXT NOT NULL DEFAULT '',
    summary_open TEXT NOT NULL DEFAULT '',
    summary_next TEXT NOT NULL DEFAULT '',
    summary_message_id INTEGER NOT NULL DEFAULT 0,
    proposal TEXT NOT NULL DEFAULT '' CHECK (proposal IN ('', 'wrap_up')),
    investigation_state TEXT NOT NULL DEFAULT '' CHECK (investigation_state IN ('', 'queued', 'running', 'done', 'failed')),
    -- Counts the investigations asked for, so a result can say which one it answers.
    investigation_run INTEGER NOT NULL DEFAULT 0,
    investigation_question TEXT NOT NULL DEFAULT '',
    investigation_result TEXT NOT NULL DEFAULT '',
    investigation_at INTEGER NOT NULL DEFAULT 0,
    -- The app's key for the request that made it, and a digest of that request.
    client_key TEXT NOT NULL DEFAULT '',
    client_digest TEXT NOT NULL DEFAULT '',
    rev INTEGER NOT NULL DEFAULT 1,
    created_at INTEGER NOT NULL DEFAULT (unixepoch()),
    updated_at INTEGER NOT NULL DEFAULT (unixepoch())
);

CREATE UNIQUE INDEX IF NOT EXISTS idx_chat_topics_one_active
    ON chat_topics(user_id) WHERE state = 'active';
CREATE UNIQUE INDEX IF NOT EXISTS idx_chat_topics_client_key
    ON chat_topics(user_id, client_key) WHERE client_key <> '';
CREATE INDEX IF NOT EXISTS idx_chat_topics_user_state
    ON chat_topics(user_id, state, position, id);

CREATE TABLE IF NOT EXISTS chat_topic_notes (
    id INTEGER PRIMARY KEY AUTOINCREMENT,
    topic_id INTEGER NOT NULL REFERENCES chat_topics(id) ON DELETE CASCADE,
    content TEXT NOT NULL,
    delivered INTEGER NOT NULL DEFAULT 0,
    client_key TEXT NOT NULL DEFAULT '',
    client_digest TEXT NOT NULL DEFAULT '',
    created_at INTEGER NOT NULL DEFAULT (unixepoch())
);

CREATE INDEX IF NOT EXISTS idx_chat_topic_notes_topic ON chat_topic_notes(topic_id, id);
CREATE UNIQUE INDEX IF NOT EXISTS idx_chat_topic_notes_client_key
    ON chat_topic_notes(topic_id, client_key) WHERE client_key <> '';

CREATE TABLE IF NOT EXISTS chat_topic_note_attachments (
    note_id INTEGER NOT NULL REFERENCES chat_topic_notes(id) ON DELETE CASCADE,
    position INTEGER NOT NULL,
    attachment_id TEXT NOT NULL,
    filename TEXT NOT NULL,
    kind TEXT NOT NULL,
    bytes INTEGER NOT NULL,
    sha256 TEXT NOT NULL,
    PRIMARY KEY (note_id, position)
);

CREATE INDEX IF NOT EXISTS idx_chat_topic_note_attachments_attachment
    ON chat_topic_note_attachments(attachment_id);

CREATE TABLE IF NOT EXISTS chat_topic_tasks (
    topic_id INTEGER NOT NULL REFERENCES chat_topics(id) ON DELETE CASCADE,
    task_id TEXT NOT NULL,
    title TEXT NOT NULL DEFAULT '',
    source TEXT NOT NULL CHECK (source IN ('user', 'ai')),
    -- The investigation_run that handed the task over: 0 is none, -1 more than one use.
    run INTEGER NOT NULL DEFAULT 0,
    created_at INTEGER NOT NULL DEFAULT (unixepoch()),
    PRIMARY KEY (topic_id, task_id)
);

-- NULL is a general message, which is what every earlier row is.
ALTER TABLE chat_messages ADD COLUMN topic_id INTEGER REFERENCES chat_topics(id) ON DELETE SET NULL;
ALTER TABLE chat_messages ADD COLUMN topic_kind TEXT NOT NULL DEFAULT '';
-- The investigation_run a request or its reply belongs to.
ALTER TABLE chat_messages ADD COLUMN topic_run INTEGER NOT NULL DEFAULT 0;
-- Set on a reply whose topic could not be settled yet: what to apply once it is.
ALTER TABLE chat_messages ADD COLUMN topic_held TEXT NOT NULL DEFAULT '';
CREATE INDEX IF NOT EXISTS idx_chat_messages_held ON chat_messages(session_id, id) WHERE topic_held <> '';
CREATE INDEX IF NOT EXISTS idx_chat_messages_topic ON chat_messages(topic_id, id) WHERE topic_id IS NOT NULL;

ALTER TABLE chat_sessions ADD COLUMN queued_topic_id INTEGER;

-- A request written down before it goes to the platform, until its receipt is
-- recorded with its message. turn_key is the platform's name for the turn.
CREATE TABLE IF NOT EXISTS chat_sends (
    turn_key TEXT PRIMARY KEY,
    user_id INTEGER NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    session_id INTEGER NOT NULL REFERENCES chat_sessions(id) ON DELETE CASCADE,
    platform_session_id TEXT NOT NULL,
    -- The platform agent's run right before the write; '' is not known.
    epoch TEXT NOT NULL DEFAULT '',
    -- 'sent' may have been taken; 'refused' certainly was not.
    state TEXT NOT NULL DEFAULT 'sent' CHECK (state IN ('sent', 'refused')),
    attempts INTEGER NOT NULL DEFAULT 1,
    request TEXT NOT NULL,
    created_at INTEGER NOT NULL
);

CREATE INDEX IF NOT EXISTS idx_chat_sends_session ON chat_sends(session_id, created_at);

-- What an app's own key for a send stands for, so a repeat of it is answered
-- instead of sent. The words are not kept here, only a digest to compare.
CREATE TABLE IF NOT EXISTS chat_send_keys (
    session_id INTEGER NOT NULL REFERENCES chat_sessions(id) ON DELETE CASCADE,
    client_key TEXT NOT NULL,
    digest TEXT NOT NULL,
    -- Names the send everywhere else: 'chat-' || send_id is its turn_key and
    -- send_id its queued_id.
    send_id TEXT NOT NULL UNIQUE,
    message_id INTEGER NOT NULL DEFAULT 0,
    -- 'unconfirmed' is a send given up on without learning what became of it.
    outcome TEXT NOT NULL DEFAULT '' CHECK (outcome IN ('', 'canceled', 'unconfirmed')),
    created_at INTEGER NOT NULL,
    PRIMARY KEY (session_id, client_key)
);
