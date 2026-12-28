package chat_test

import (
	"context"
	"path/filepath"
	"testing"
	"time"

	"github.com/dlddu/pocket-aide/backend/internal/chat"
	"github.com/dlddu/pocket-aide/backend/internal/db"
)

func pinStore(t *testing.T, now *time.Time) (*chat.TaskPinEvents, func() int) {
	t.Helper()
	conn, err := db.Open(filepath.Join(t.TempDir(), "pins.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = conn.Close() })
	for _, sub := range []string{"alice", "bob"} {
		if _, err := conn.Exec(`INSERT INTO users (oidc_sub) VALUES (?)`, sub); err != nil {
			t.Fatal(err)
		}
	}
	rows := func() int {
		var n int
		if err := conn.QueryRow(`SELECT count(*) FROM chat_task_pin_events`).Scan(&n); err != nil {
			t.Fatal(err)
		}
		return n
	}
	return chat.NewTaskPinEventsWithClock(conn, func() time.Time { return *now }), rows
}

func seen(seq int64, at time.Time) chat.TaskPinEvent {
	return chat.TaskPinEvent{
		Install: pinInstall, Seq: seq, At: at.UnixMilli(), Process: "cccccccc", VM: vmA,
		Kind: "list_refreshed", Session: oldSession, Stored: []string{}, Shown: pinIDs(1),
	}
}

func record(t *testing.T, s *chat.TaskPinEvents, user int64, events ...chat.TaskPinEvent) int {
	t.Helper()
	n, err := s.Record(context.Background(), user, events)
	if err != nil {
		t.Fatal(err)
	}
	return n
}

func list(t *testing.T, s *chat.TaskPinEvents, user int64) []chat.TaskPinRow {
	t.Helper()
	rows, err := s.List(context.Background(), user)
	if err != nil {
		t.Fatal(err)
	}
	return rows
}

func TestTaskPinEventsAreScopedAndRetriesAreHarmless(t *testing.T) {
	now := time.Unix(1_800_000_000, 0)
	s, _ := pinStore(t, &now)

	if got := record(t, s, 1, seen(1, now), seen(2, now)); got != 2 {
		t.Fatalf("kept = %d, want 2", got)
	}
	if got := record(t, s, 1, seen(2, now), seen(3, now)); got != 2 {
		t.Fatalf("retry kept = %d, want 2 — a repeat is accepted, not refused", got)
	}
	// The same device under another account is another history.
	record(t, s, 2, seen(1, now))

	alice := list(t, s, 1)
	if len(alice) != 3 || alice[0].Event.Seq != 1 || alice[2].Event.Seq != 3 {
		t.Fatalf("alice = %+v, want 1,2,3 once each", alice)
	}
	if e := alice[0].Event; e.Stored == nil || len(e.Stored) != 0 || e.Hidden != nil {
		t.Fatalf("event = %+v, want «none stored» and «hidden not said» kept apart", e)
	}
	if bob := list(t, s, 2); len(bob) != 1 {
		t.Fatalf("bob = %+v, want its own one", bob)
	}
}

func TestTaskPinEventsExpireAfterThirtyDays(t *testing.T) {
	start := time.Unix(1_800_000_000, 0)
	now := start
	s, rows := pinStore(t, &now)
	record(t, s, 1, seen(1, start), seen(2, start.Add(24*time.Hour)))

	now = start.Add(chat.TaskPinRetention - time.Second)
	if got := list(t, s, 1); len(got) != 2 {
		t.Fatalf("just inside the window = %d events, want 2", len(got))
	}
	now = start.Add(chat.TaskPinRetention)
	if got := list(t, s, 1); len(got) != 0 {
		// The second event claimed a time a day ahead of the server. It counts
		// from when it arrived, so it goes with the first.
		t.Fatalf("past the window = %+v, want none", got)
	}
	if rows() != 2 {
		t.Fatalf("rows = %d, want them still on disk before the sweep", rows())
	}
	if err := s.Prune(context.Background()); err != nil {
		t.Fatal(err)
	}
	if rows() != 0 {
		t.Fatalf("rows after the sweep = %d, want 0", rows())
	}
	if got := record(t, s, 1, seen(3, start)); got != 0 || rows() != 0 {
		t.Fatalf("an event already past the window was stored (kept %d)", got)
	}
}

func TestTaskPinEventsKeepTheNewestUnderTheCap(t *testing.T) {
	now := time.Unix(1_800_000_000, 0)
	s, _ := pinStore(t, &now)
	record(t, s, 2, seen(1, now))
	const over = 20
	batch := []chat.TaskPinEvent{}
	for seq := int64(1); seq <= chat.TaskPinPerUserCap+over; seq++ {
		batch = append(batch, seen(seq, now))
		if len(batch) == chat.TaskPinMaxBatch || seq == chat.TaskPinPerUserCap+over {
			record(t, s, 1, batch...)
			batch = batch[:0]
		}
	}
	got := list(t, s, 1)
	if len(got) != chat.TaskPinPerUserCap || got[0].Event.Seq != over+1 {
		t.Fatalf("kept %d from seq %d, want %d from %d", len(got), got[0].Event.Seq, chat.TaskPinPerUserCap, over+1)
	}
	if len(list(t, s, 2)) != 1 {
		t.Fatal("one user's volume pushed out another's event")
	}
}

func TestTaskPinEventsRefuseAnythingThatIsNotADigestOrAKnownWord(t *testing.T) {
	now := time.Unix(1_800_000_000, 0)
	for name, spoil := range map[string]func(*chat.TaskPinEvent){
		"a raw task id":     func(e *chat.TaskPinEvent) { e.Target = "plugin-marketplace-monitor-risk-based-review" },
		"a title in a list": func(e *chat.TaskPinEvent) { e.Before = []string{"작업 제목"} },
		"a raw session":     func(e *chat.TaskPinEvent) { e.Session = "session-1" },
		"an unknown kind":   func(e *chat.TaskPinEvent) { e.Kind = "message" },
		"a free reason":     func(e *chat.TaskPinEvent) { e.Reason = "java.io.IOException: /data/…" },
		"a free call site":  func(e *chat.TaskPinEvent) { e.Source = "Bearer abc" },
		"no order":          func(e *chat.TaskPinEvent) { e.Seq = 0 },
		"too many ids":      func(e *chat.TaskPinEvent) { e.Shown = make([]string, 65) },
	} {
		e := seen(1, now)
		spoil(&e)
		if e.Valid() {
			t.Errorf("%s was accepted: %+v", name, e)
		}
	}
}
