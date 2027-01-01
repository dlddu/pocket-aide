package chat

import (
	"context"
	"path/filepath"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/dlddu/pocket-aide/backend/internal/db"
)

// A run that never reports, as one lost to a restart, ends as failed; its own
// late result still counts until the investigation is asked for again.
func TestInvestigation_ExpiresAndSettlesOnce(t *testing.T) {
	conn, err := db.Open(filepath.Join(t.TempDir(), "chat.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = conn.Close() })
	if _, err := conn.Exec(`INSERT INTO users (id, oidc_sub) VALUES (1, 'u1'), (2, 'u2')`); err != nil {
		t.Fatal(err)
	}
	ctx, store := context.Background(), New(conn)
	engine := NewEngine(store, nil, nil)
	now := time.Unix(1_000_000, 0)
	engine.now = func() time.Time { return now }
	running := func(userID int64) (int64, int64) {
		t.Helper()
		conv, err := store.Conversation(ctx, userID)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := store.CreateTopic(ctx, userID, conv.ID, NewTopic{Title: "조사", Investigate: true}); err != nil {
			t.Fatal(err)
		}
		id, run, err := store.takeInvestigation(ctx, userID, now.Unix())
		if err != nil || id == 0 || run != 1 {
			t.Fatalf("take = %d %d %v", id, run, err)
		}
		return id, run
	}
	state := func(userID, id int64) string {
		t.Helper()
		topic, err := store.Topic(ctx, userID, id)
		if err != nil {
			t.Fatal(err)
		}
		return topic.Investigation.State
	}
	settle := func(userID, id, run int64, to, result string) bool {
		t.Helper()
		ok, err := store.settleInvestigation(ctx, userID, id, run, to, result, now.Unix())
		if err != nil {
			t.Fatal(err)
		}
		return ok
	}
	mine, run := running(1)
	theirs, _ := running(2)

	now = now.Add((investigationStale - 1) * time.Second)
	engine.ResumeInvestigations(ctx, 1)
	if got := state(1, mine); got != InvestigationRunning {
		t.Fatalf("before the limit = %s", got)
	}
	now = now.Add(2 * time.Second)
	engine.claim(1)
	engine.ResumeInvestigations(ctx, 1)
	if got := state(1, mine); got != InvestigationRunning {
		t.Fatalf("with a turn in progress = %s", got)
	}
	engine.release(1)
	engine.ResumeInvestigations(ctx, 1)
	if got := state(1, mine); got != InvestigationFailed {
		t.Fatalf("after the limit = %s", got)
	}
	if got := state(2, theirs); got != InvestigationRunning {
		t.Fatalf("another user's = %s", got)
	}

	// The same run may still finish; a report that it is at work starts the
	// wait over.
	if !settle(1, mine, run, InvestigationRunning, "") || state(1, mine) != InvestigationRunning {
		t.Fatal("a run found alive did not count")
	}
	if settle(2, mine, run, InvestigationDone, "남") {
		t.Fatal("another user settled it")
	}
	var wins atomic.Int32
	var wg sync.WaitGroup
	for range 4 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			if ok, err := store.settleInvestigation(ctx, 1, mine, run, InvestigationDone, "결과", now.Unix()); err == nil && ok {
				wins.Add(1)
			}
		}()
	}
	wg.Wait()
	if wins.Load() != 1 {
		t.Fatalf("the result counted %d times", wins.Load())
	}

	// Asked for again, the earlier run counts neither waiting nor running.
	if _, err := store.QueueInvestigation(ctx, 1, mine, "", now.Unix()); err != nil {
		t.Fatal(err)
	}
	if settle(1, mine, run, InvestigationDone, "옛") || state(1, mine) != InvestigationQueued {
		t.Fatal("the earlier run settled a waiting one")
	}
	_, next, err := store.takeInvestigation(ctx, 1, now.Unix())
	if err != nil || next != run+1 {
		t.Fatalf("next run = %d %v", next, err)
	}
	if settle(1, mine, run, InvestigationFailed, "옛") || !settle(1, mine, next, InvestigationDone, "새") {
		t.Fatal("the wrong run settled")
	}
}
