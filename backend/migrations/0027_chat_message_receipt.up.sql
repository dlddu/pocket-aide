-- The platform receipt the write returned for the turn this message became
-- (session-platform AC-N11 `<run>-<n>`), so a later intent can name *this*
-- request rather than whichever turn happens to be running (AC-J9 targeting).
--
-- Empty on assistant replies and on rows written before this column. That is a
-- third answer rather than a missing one: a request with no receipt cannot be
-- named at all, which is different from one whose receipt the session's run no
-- longer knows.
ALTER TABLE chat_messages ADD COLUMN platform_ticket TEXT NOT NULL DEFAULT '';
-- The turn number that receipt became, as the platform accepted it. 0 means
-- the write did not say — the receipt alone is then what names the request, and
-- the platform is not held to a turn number nobody kept.
ALTER TABLE chat_messages ADD COLUMN platform_seq INTEGER NOT NULL DEFAULT 0;
