package db_test

import (
	"database/sql"
	"errors"
	"fmt"
	"path/filepath"
	"strings"
	"testing"

	"github.com/golang-migrate/migrate/v4"
	"github.com/golang-migrate/migrate/v4/database/sqlite"
	"github.com/golang-migrate/migrate/v4/source/iofs"

	"github.com/dlddu/pocket-aide/backend/internal/db"
	"github.com/dlddu/pocket-aide/backend/migrations"
)

func dump(t *testing.T, conn *sql.DB, query string) string {
	t.Helper()
	rows, err := conn.Query(query)
	if err != nil {
		t.Fatalf("%s: %v", query, err)
	}
	defer func() { _ = rows.Close() }()
	cols, _ := rows.Columns()
	var out strings.Builder
	for rows.Next() {
		vals, at := make([]any, len(cols)), make([]any, len(cols))
		for i := range vals {
			at[i] = &vals[i]
		}
		if err := rows.Scan(at...); err != nil {
			t.Fatal(err)
		}
		for i := range vals {
			fmt.Fprintf(&out, "%s=%v ", cols[i], vals[i])
		}
		out.WriteString("\n")
	}
	if err := rows.Err(); err != nil {
		t.Fatal(err)
	}
	return out.String()
}

// The topic queue comes and goes without touching a conversation that was
// there before it, and a server that predates it can write beside it.
func TestChatTopicsMigrationUpDownUp(t *testing.T) {
	conn, err := db.Open(filepath.Join(t.TempDir(), "topics.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = conn.Close() })
	src, err := iofs.New(migrations.FS, ".")
	if err != nil {
		t.Fatal(err)
	}
	driver, err := sqlite.WithInstance(conn, &sqlite.Config{})
	if err != nil {
		t.Fatal(err)
	}
	m, err := migrate.NewWithInstance("iofs", src, "sqlite", driver)
	if err != nil {
		t.Fatal(err)
	}
	to := func(version uint) {
		t.Helper()
		if err := m.Migrate(version); err != nil && !errors.Is(err, migrate.ErrNoChange) {
			t.Fatalf("migrate to %d: %v", version, err)
		}
		if got := dump(t, conn, `PRAGMA foreign_key_check`) + strings.TrimPrefix(dump(t, conn, `PRAGMA integrity_check`), "integrity_check=ok \n"); got != "" {
			t.Fatalf("at %d: %s", version, got)
		}
	}
	exec := func(query string, args ...any) {
		t.Helper()
		if _, err := conn.Exec(query, args...); err != nil {
			t.Fatalf("%s: %v", query, err)
		}
	}
	// oldWrites is what the server before this migration writes.
	oldWrites := func(n int) {
		exec(`INSERT INTO chat_messages (session_id, role, content, interrupted, platform_ticket, platform_seq) VALUES (1, 'user', ?, 0, 'r-1', ?)`, fmt.Sprint("m", n), n)
		exec(`INSERT INTO chat_message_attachments (message_id, position, filename, kind, bytes, sha256) VALUES (last_insert_rowid(), 0, 'a.png', 'png', 3, 'x')`)
		exec(`UPDATE chat_sessions SET queued_id = ?, queued_content = 'later', queued_at = 5, queued_attachments = '["f1"]', transcript_offset = ? WHERE id = 1`, fmt.Sprint("q", n), n)
	}
	const schema = `SELECT type, name, tbl_name, sql FROM sqlite_master WHERE name NOT LIKE 'sqlite_%' ORDER BY type, name`
	const columns = `SELECT m.name AS t, c.name, c.type, c."notnull", c.dflt_value, c.pk FROM sqlite_master m JOIN pragma_table_info(m.name) c WHERE m.type = 'table' ORDER BY 1, c.cid`
	to(30)
	before := dump(t, conn, columns)
	exec(`INSERT INTO users (id, oidc_sub) VALUES (1, 'u1')`)
	exec(`INSERT INTO chat_sessions (id, user_id, title, platform_session_id) VALUES (1, 1, 't', 'cx1')`)
	exec(`INSERT INTO chat_attachments (id, user_id, session_id, filename, kind, bytes, sha256) VALUES ('f1', 1, 1, 'a.png', 'png', 3, 'x')`)
	oldWrites(1)
	rows := func() string {
		return dump(t, conn, `SELECT id, session_id, role, content, created_at, interrupted, platform_ticket, platform_seq FROM chat_messages ORDER BY id`) +
			dump(t, conn, `SELECT * FROM chat_message_attachments ORDER BY message_id`) + dump(t, conn, `SELECT * FROM chat_attachments`) +
			dump(t, conn, `SELECT id, title, platform_session_id, transcript_offset, transcript_delivered, queued_id, queued_content, queued_at, queued_attachments FROM chat_sessions`)
	}
	had := rows()

	to(32)
	if got := rows(); got != had {
		t.Fatalf("after up:\n%s\nwas\n%s", got, had)
	}
	if got := dump(t, conn, `SELECT COUNT(*) AS n FROM chat_messages WHERE topic_id IS NULL AND topic_kind = '' AND topic_run = 0 AND topic_held = ''`); got != "n=1 \n" {
		t.Fatalf("old messages are not general: %s", got)
	}
	up := dump(t, conn, schema)
	oldWrites(2)
	exec(`INSERT INTO chat_topics (id, user_id, session_id, title, state) VALUES (1, 1, 1, 't', 'active')`)
	if _, err := conn.Exec(`INSERT INTO chat_topics (user_id, session_id, title, state) VALUES (1, 1, 't', 'active')`); err == nil {
		t.Fatal("two active topics of one user")
	}
	exec(`INSERT INTO chat_topic_notes (id, topic_id, content) VALUES (1, 1, 'n')`)
	exec(`INSERT INTO chat_topic_note_attachments (note_id, position, attachment_id, filename, kind, bytes, sha256) VALUES (1, 0, 'f1', 'a.png', 'png', 3, 'x')`)
	exec(`INSERT INTO chat_topic_tasks (topic_id, task_id, source) VALUES (1, 't1', 'user')`)
	exec(`INSERT INTO chat_messages (session_id, role, content, topic_id) VALUES (1, 'assistant', 'in the topic', 1)`)
	exec(`UPDATE chat_sessions SET queued_topic_id = 1`)
	exec(`INSERT INTO chat_sends (turn_key, user_id, session_id, platform_session_id, request, created_at) VALUES ('chat-q2', 1, 1, 'cx1', '{}', 1)`)
	exec(`INSERT INTO chat_send_keys (session_id, client_key, digest, send_id, created_at) VALUES (1, 'k', 'd', 'q2', 1)`)
	had = rows()

	to(30)
	if got := rows(); got != had {
		t.Fatalf("after down:\n%s\nwas\n%s", got, had)
	}
	if got := dump(t, conn, columns); got != before {
		t.Fatalf("columns after down:\n%s\nwere\n%s", got, before)
	}
	oldWrites(3)
	had = rows()

	to(32)
	if got := rows(); got != had {
		t.Fatalf("after up again:\n%s\nwas\n%s", got, had)
	}
	if got := dump(t, conn, schema); got != up {
		t.Fatalf("schema after up again:\n%s\nwas\n%s", got, up)
	}
	if got := dump(t, conn, `SELECT COUNT(*) AS n FROM chat_topics`); got != "n=0 \n" {
		t.Fatalf("topics came back: %s", got)
	}
	// A user who is deleted takes the topics along.
	exec(`INSERT INTO chat_topics (user_id, session_id, title) VALUES (1, 1, 't')`)
	exec(`DELETE FROM users WHERE id = 1`)
	if got := dump(t, conn, `SELECT (SELECT COUNT(*) FROM chat_topics) + (SELECT COUNT(*) FROM chat_messages) AS n`); got != "n=0 \n" {
		t.Fatalf("left behind: %s", got)
	}
}
