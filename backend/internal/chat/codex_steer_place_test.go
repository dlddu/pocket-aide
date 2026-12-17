package chat_test

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/dlddu/pocket-aide/backend/internal/chat"
	"github.com/dlddu/pocket-aide/backend/internal/db"
)

// Joining the two halves: the platform records where it applied a mid-turn
// request, and this server stores the request there.
//
// The transcript bytes these tests feed are the ones session-platform writes —
// the same marker grammar its own real-path tests assert
// (data-plane/cmd/agent/codex_steer_marker_test.go), including the `id=` field
// that names one applied request. Nothing here infers a boundary from arrival
// order, line breaks or the time a request was accepted.

// markerLine is session-platform's marker grammar.
func markerLine(kind string, seq int, extra string) string {
	return fmt.Sprintf("\x1esession-platform %s seq=%d%s\n", kind, seq, extra)
}

// placingPlatform is a platform whose running turn takes mid-turn messages and
// records each applied one in the turn's output, as the real one does.
type placingPlatform struct {
	mu         sync.Mutex
	transcript string
	nextSteer  int
	// applies is whether the running turn takes the next message.
	applies bool
	// withID is false for a platform too old to name an applied message.
	withID bool
	// onApply appends to the transcript when a message is applied.
	onApply func(p *placingPlatform, id string)
	// onWrite appends to the transcript when a prompt is written, so a turn the
	// queue drained has a turn of its own to be answered by.
	onWrite func(p *placingPlatform, prompt string)
	steered []string
}

func (p *placingPlatform) appendLocked(s string) { p.transcript += s }

// add appends from outside Do, so a test can decide when a turn ends.
func (p *placingPlatform) add(s string) {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.transcript += s
}

func (p *placingPlatform) Do(_ context.Context, method, path string, body []byte) (int, []byte, error) {
	p.mu.Lock()
	defer p.mu.Unlock()
	switch {
	case method == http.MethodPost && path == "/sessions":
		return http.StatusCreated, []byte(`{"id":"cx1"}`), nil
	case method == http.MethodGet && path == "/sessions":
		return http.StatusOK, []byte(`{"sessions":[]}`), nil
	case strings.HasSuffix(path, "/write"):
		if p.onWrite != nil {
			var req map[string]string
			_ = json.Unmarshal(body, &req)
			p.onWrite(p, req["payload"])
		}
		return http.StatusAccepted, []byte(`{}`), nil
	case strings.HasSuffix(path, "/read"):
		var req struct{ Offset int64 }
		_ = json.Unmarshal(body, &req)
		tail := ""
		if int(req.Offset) <= len(p.transcript) {
			tail = p.transcript[req.Offset:]
		}
		out, _ := json.Marshal(map[string]any{"payload": tail, "nextOffset": len(p.transcript)})
		return http.StatusOK, out, nil
	case strings.HasSuffix(path, "/steer"):
		var req map[string]string
		_ = json.Unmarshal(body, &req)
		p.steered = append(p.steered, req["text"])
		if !p.applies {
			return http.StatusConflict, []byte(`{"status":"rejected","reason":"no turn"}`), nil
		}
		p.nextSteer++
		id := fmt.Sprintf("steer-%d", p.nextSteer)
		if p.onApply != nil {
			p.onApply(p, id)
		}
		if !p.withID {
			return http.StatusOK, []byte(`{"status":"applied","turnId":"t1"}`), nil
		}
		out, _ := json.Marshal(map[string]string{"status": "applied", "id": id, "turnId": "t1"})
		return http.StatusOK, out, nil
	}
	return http.StatusNotFound, nil, nil
}

func newPlacingEngine(t *testing.T, p *placingPlatform) (*chat.Store, *chat.Engine) {
	t.Helper()
	conn, err := db.Open(filepath.Join(t.TempDir(), "chat.db"))
	if err != nil {
		t.Fatalf("db open: %v", err)
	}
	t.Cleanup(func() { _ = conn.Close() })
	if _, err := conn.Exec(`INSERT INTO users (id, oidc_sub) VALUES (1, 'u1')`); err != nil {
		t.Fatalf("seed user: %v", err)
	}
	store := chat.New(conn)
	engine := chat.NewEngine(store, p, nil).WithPoll(5 * time.Millisecond)
	t.Cleanup(engine.Wait)
	return store, engine
}

func history(t *testing.T, store *chat.Store) string {
	t.Helper()
	conv, err := store.Conversation(context.Background(), 1)
	if err != nil {
		t.Fatal(err)
	}
	msgs, err := store.Messages(context.Background(), 1, conv.ID, 0)
	if err != nil {
		t.Fatal(err)
	}
	var b strings.Builder
	last := int64(0)
	for _, m := range msgs {
		if m.ID <= last {
			t.Fatalf("ids out of order: %d after %d", m.ID, last)
		}
		last = m.ID
		b.WriteString(string(m.Role) + ":" + m.Content + "|")
	}
	return b.String()
}

// The turn is open with answer A written; applying a request appends the marker
// and answer B. The history must read A, the request, B.
func TestEngine_AnAppliedRequestIsStoredWhereThePlatformRecordedIt(t *testing.T) {
	p := &placingPlatform{applies: true, withID: true}
	p.transcript = markerLine("input", 1, " at=x") + "머지해줘\n" + markerLine("output", 1, "") + "확인했습니다. 충돌 없음.\n"
	p.onApply = func(p *placingPlatform, id string) {
		p.appendLocked(markerLine("steer", 1, " id="+id))
		p.appendLocked("승인 확인, 머지했습니다.\n")
		p.appendLocked(markerLine("end", 1, " status=ok at=x"))
	}
	store, engine := newPlacingEngine(t, p)
	ctx := context.Background()
	if _, err := engine.Send(ctx, 1, "머지해줘"); err != nil {
		t.Fatal(err)
	}
	sent, queued, err := engine.Queue(ctx, 1, "승인 완료")
	if err != nil {
		t.Fatal(err)
	}
	if queued != nil {
		t.Fatalf("queued = %+v, want the running turn to have taken it", queued)
	}
	if sent.Content != "승인 완료" {
		t.Fatalf("sent = %+v", sent)
	}
	engine.Wait()

	want := "user:머지해줘|assistant:확인했습니다. 충돌 없음.|user:승인 완료|assistant:승인 확인, 머지했습니다.|"
	if got := history(t, store); got != want {
		t.Fatalf("history = %q\nwant %q", got, want)
	}
	// Re-reading is the reconnect path: same rows, same order, ids ascending
	// (history() checks the ordering itself).
	if got := history(t, store); got != want {
		t.Fatalf("reread = %q, want %q", got, want)
	}
}

// Two requests applied in a row each land after the answer they came after.
func TestEngine_ConsecutiveAppliedRequestsEachLandInTheirOwnPlace(t *testing.T) {
	p := &placingPlatform{applies: true, withID: true}
	p.transcript = markerLine("input", 1, " at=x") + "머지해줘\n" + markerLine("output", 1, "") + "A1\n"
	p.onApply = func(p *placingPlatform, id string) {
		p.appendLocked(markerLine("steer", 1, " id="+id))
		switch id {
		case "steer-1":
			p.appendLocked("A2\n")
		default:
			p.appendLocked("A3\n")
			p.appendLocked(markerLine("end", 1, " status=ok at=x"))
		}
	}
	store, engine := newPlacingEngine(t, p)
	ctx := context.Background()
	if _, err := engine.Send(ctx, 1, "머지해줘"); err != nil {
		t.Fatal(err)
	}
	if _, _, err := engine.Queue(ctx, 1, "첫 추가"); err != nil {
		t.Fatal(err)
	}
	if _, _, err := engine.Queue(ctx, 1, "둘째 추가"); err != nil {
		t.Fatal(err)
	}
	engine.Wait()

	want := "user:머지해줘|assistant:A1|user:첫 추가|assistant:A2|user:둘째 추가|assistant:A3|"
	if got := history(t, store); got != want {
		t.Fatalf("history = %q\nwant %q", got, want)
	}
}

// Reading the same marker again stores nothing more: one request is attached
// once however many times the record carrying it is read.
func TestEngine_ARepeatedMarkerAttachesTheRequestOnlyOnce(t *testing.T) {
	p := &placingPlatform{applies: true, withID: true}
	p.transcript = markerLine("input", 1, " at=x") + "머지해줘\n" + markerLine("output", 1, "") + "A\n"
	p.onApply = func(p *placingPlatform, id string) {
		p.appendLocked(markerLine("steer", 1, " id="+id))
		p.appendLocked("B\n")
		// The same marker a second time — a replayed reply line upstream.
		p.appendLocked(markerLine("steer", 1, " id="+id))
		p.appendLocked(markerLine("end", 1, " status=ok at=x"))
	}
	store, engine := newPlacingEngine(t, p)
	ctx := context.Background()
	if _, err := engine.Send(ctx, 1, "머지해줘"); err != nil {
		t.Fatal(err)
	}
	if _, _, err := engine.Queue(ctx, 1, "승인 완료"); err != nil {
		t.Fatal(err)
	}
	engine.Wait()

	got := history(t, store)
	if n := strings.Count(got, "user:승인 완료"); n != 1 {
		t.Fatalf("the request appears %d times in %q, want once", n, got)
	}
	if got != "user:머지해줘|assistant:A|user:승인 완료|assistant:B|" {
		t.Fatalf("history = %q", got)
	}
}

// A platform that applies a message without naming it keeps the behaviour that
// predates the marker: the request is stored as sent, above the turn's answer.
// Nothing waits and nothing is lost.
func TestEngine_AnUnnamedAppliedRequestKeepsTheOlderOrder(t *testing.T) {
	p := &placingPlatform{applies: true, withID: false}
	p.transcript = markerLine("input", 1, " at=x") + "머지해줘\n" + markerLine("output", 1, "") + "A\n"
	p.onApply = func(p *placingPlatform, _ string) {
		p.appendLocked("B\n")
		p.appendLocked(markerLine("end", 1, " status=ok at=x"))
	}
	store, engine := newPlacingEngine(t, p)
	ctx := context.Background()
	if _, err := engine.Send(ctx, 1, "머지해줘"); err != nil {
		t.Fatal(err)
	}
	sent, queued, err := engine.Queue(ctx, 1, "승인 완료")
	if err != nil {
		t.Fatal(err)
	}
	if queued != nil || sent.Content != "승인 완료" {
		t.Fatalf("sent=%+v queued=%+v, want it stored as sent", sent, queued)
	}
	engine.Wait()
	if got := history(t, store); got != "user:머지해줘|user:승인 완료|assistant:A\nB|" {
		t.Fatalf("history = %q", got)
	}
}

// A refused mid-turn delivery is still the waiting message, and cancelling it
// while the turn is still running takes it back before it is ever sent. The
// turn is ended only after the cancel, so the drain never races the assertion
// and the follow has a real end marker to finish on.
func TestEngine_ARefusedRequestWaitsAndCancelTakesItBack(t *testing.T) {
	p := &placingPlatform{applies: false, withID: true}
	p.transcript = markerLine("input", 1, " at=x") + "머지해줘\n" + markerLine("output", 1, "") + "A\n"
	store, engine := newPlacingEngine(t, p)
	ctx := context.Background()
	if _, err := engine.Send(ctx, 1, "머지해줘"); err != nil {
		t.Fatal(err)
	}
	sent, queued, err := engine.Queue(ctx, 1, "승인 완료")
	if err != nil {
		t.Fatal(err)
	}
	if queued == nil {
		t.Fatalf("queued = nil (sent=%+v), want the refused request waiting", sent)
	}
	if sent.ID != 0 || queued.Content != "승인 완료" {
		t.Fatalf("sent=%+v queued=%+v", sent, queued)
	}
	// Cancelled while the turn still runs: nothing has drained it yet.
	if err := engine.CancelQueued(ctx, 1, queued.ID); err != nil {
		t.Fatalf("cancel: %v", err)
	}
	// Only now does the turn end, so the follow finishes and no drain happens.
	p.add(markerLine("end", 1, " status=ok at=x"))
	engine.Wait()

	got := history(t, store)
	if got != "user:머지해줘|assistant:A|" {
		t.Fatalf("history = %q, want the cancelled request absent", got)
	}
	if strings.Contains(got, "승인 완료") {
		t.Fatalf("a cancelled request reached the history: %q", got)
	}
}

// A refused request that is not cancelled goes out as its own turn once the
// running one ends — its request and answer are their own rows, which is the
// behaviour this change must leave alone.
func TestEngine_ARefusedRequestIsSentOnTheNextTurn(t *testing.T) {
	p := &placingPlatform{applies: false, withID: true}
	p.transcript = markerLine("input", 1, " at=x") + "머지해줘\n" + markerLine("output", 1, "") + "A\n"
	p.onWrite = func(p *placingPlatform, prompt string) {
		if prompt == "승인 완료" {
			p.appendLocked(markerLine("input", 2, " at=x") + prompt + "\n" +
				markerLine("output", 2, "") + "B\n" + markerLine("end", 2, " status=ok at=x"))
		}
	}
	store, engine := newPlacingEngine(t, p)
	ctx := context.Background()
	if _, err := engine.Send(ctx, 1, "머지해줘"); err != nil {
		t.Fatal(err)
	}
	if _, queued, err := engine.Queue(ctx, 1, "승인 완료"); err != nil || queued == nil {
		t.Fatalf("queued=%v err=%v, want it waiting", queued, err)
	}
	p.add(markerLine("end", 1, " status=ok at=x"))
	engine.Wait()

	want := "user:머지해줘|assistant:A|user:승인 완료|assistant:B|"
	if got := history(t, store); got != want {
		t.Fatalf("history = %q\nwant %q", got, want)
	}
}
