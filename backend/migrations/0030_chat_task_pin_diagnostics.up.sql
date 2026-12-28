-- What the app noticed about its own task pins, kept for 30 days so a pin that
-- disappeared can be traced after the fact.
--
-- The pins themselves stay on the device: `event` holds digests of task and
-- session ids and words from a closed vocabulary, never a title, a message or
-- a credential. `install` + `seq` is the order the device wrote in, and the
-- UNIQUE over them is what makes a repeated upload harmless.
CREATE TABLE IF NOT EXISTS chat_task_pin_events (
    id INTEGER PRIMARY KEY,
    user_id INTEGER NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    install TEXT NOT NULL,
    seq INTEGER NOT NULL,
    event TEXT NOT NULL,
    expires_at INTEGER NOT NULL,
    UNIQUE (user_id, install, seq)
);

CREATE INDEX IF NOT EXISTS idx_chat_task_pin_events_user
    ON chat_task_pin_events(user_id, id);

-- The expiry sweep reads across every user.
CREATE INDEX IF NOT EXISTS idx_chat_task_pin_events_expires
    ON chat_task_pin_events(expires_at);
