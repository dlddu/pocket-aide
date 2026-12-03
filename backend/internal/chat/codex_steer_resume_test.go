package chat_test

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"net/http"
	"strings"
	"sync"
	"testing"
)

// Picking a turn back up across a dropped connection, with an applied request
// already placed inside it.
//
// The turn is the one the platform's own output records: answer A, the marker
// naming an applied request, answer B. The read fails after A and the request
// have been stored, so the follow gives up mid-turn and the conversation keeps
// the turn's start as its cursor and how much of it the user already has as its
// delivered position. A second follow then resumes from exactly those two
// numbers and must neither store A or the request again nor lose B.

// droppingPlatform serves one transcript and can fail reads on demand.
type droppingPlatform struct {
	mu        sync.Mutex
	full      string
	revealed  int
	failReads bool
	ids       []string
	applied   int
	steerSeen int
	// seeded is the prompt whose turn the transcript already carries, and turns
	// is the seq that turn used — so a later write gets the next one.
	seeded string
	turns  int
	// answers maps a prompt to the answer its turn gives.
	answers map[string]string
}

func (d *droppingPlatform) answerFor(prompt string) string {
	if a, ok := d.answers[prompt]; ok {
		return a
	}
	return "알겠습니다."
}

func (d *droppingPlatform) setFail(v bool) {
	d.mu.Lock()
	d.failReads = v
	d.mu.Unlock()
}

func (d *droppingPlatform) reveal(n int) {
	d.mu.Lock()
	d.revealed = n
	d.mu.Unlock()
}

func (d *droppingPlatform) Do(_ context.Context, method, path string, body []byte) (int, []byte, error) {
	d.mu.Lock()
	defer d.mu.Unlock()
	switch {
	case method == http.MethodPost && path == "/sessions":
		return http.StatusCreated, []byte(`{"id":"cx1"}`), nil
	case method == http.MethodGet && path == "/sessions":
		return http.StatusOK, []byte(`{"sessions":[]}`), nil
	case strings.HasSuffix(path, "/write"):
		// One write is one turn (PRD-13 AC6): the prompt is queued and the
		// session answers it as the next seq, framing it with its own
		// input/output/end markers. A fake that only answered 202 left the
		// follow of that turn polling for a turn block that never came.
		var req map[string]string
		_ = json.Unmarshal(body, &req)
		prompt := req["payload"]
		if prompt == d.seeded {
			// The turn already in the transcript; do not frame it twice.
			return http.StatusAccepted, []byte(`{}`), nil
		}
		d.turns++
		seq := d.turns
		d.full += markerLine("input", seq, " at=x") + prompt + "\n" +
			markerLine("output", seq, "") + d.answerFor(prompt) + "\n" +
			markerLine("end", seq, " status=ok at=x")
		d.revealed = len(d.full)
		return http.StatusAccepted, []byte(`{}`), nil
	case strings.HasSuffix(path, "/read"):
		if d.failReads {
			// The connection is gone, not the session.
			return 0, nil, errors.New("read: connection dropped")
		}
		var req struct{ Offset int }
		_ = json.Unmarshal(body, &req)
		tail := ""
		if req.Offset <= d.revealed {
			tail = d.full[req.Offset:d.revealed]
		}
		out, _ := json.Marshal(map[string]any{"payload": tail, "nextOffset": d.revealed})
		return http.StatusOK, out, nil
	case strings.HasSuffix(path, "/steer"):
		d.steerSeen++
		if d.applied >= len(d.ids) {
			return http.StatusConflict, []byte(`{"status":"rejected","reason":"no turn"}`), nil
		}
		id := d.ids[d.applied]
		d.applied++
		out, _ := json.Marshal(map[string]string{"status": "applied", "id": id, "turnId": "t1"})
		return http.StatusOK, out, nil
	}
	return http.StatusNotFound, nil, nil
}

func TestEngine_AResumedFollowKeepsTheOrderAndStoresEachPartOnce(t *testing.T) {
	const (
		answerA = "확인했습니다. 충돌 없음."
		answerB = "승인 확인, 머지했습니다."
		request = "승인 완료"
	)
	head := markerLine("input", 1, " at=x") + "머지해줘\n" + markerLine("output", 1, "") + answerA + "\n"
	marker := markerLine("steer", 1, " id=steer-1")
	tailBytes := answerB + "\n" + markerLine("end", 1, " status=ok at=x")
	full := head + marker + tailBytes

	d := &droppingPlatform{
		full:    full,
		ids:     []string{"steer-1"},
		seeded:  "머지해줘",
		turns:   1,
		answers: map[string]string{"그리고 배포도": "배포 끝."},
	}
	d.revealed = len(head) // the turn is open with A written

	store, engine, conn := newPlacingEngineWithDB(t, d)
	ctx := context.Background()
	if _, err := engine.Send(ctx, 1, "머지해줘"); err != nil {
		t.Fatalf("send: %v", err)
	}
	// The marker is in the output before the platform answers applied.
	d.reveal(len(head) + len(marker))
	sent, queued, err := engine.Queue(ctx, 1, request)
	if err != nil {
		t.Fatalf("queue: %v", err)
	}
	if queued != nil {
		t.Fatalf("queued = %+v, want the running turn to take it", queued)
	}
	t.Logf("before the drop: applied id=steer-1 -> stored row id=%d", sent.ID)

	// Drop the connection while the turn is still running.
	d.setFail(true)
	engine.Wait()

	afterDrop := history(t, store)
	t.Logf("after the drop: %s", afterDrop)
	// A and the request are stored; B has not arrived, so the turn's remainder
	// is whatever this server could say about being cut off.
	for _, once := range []string{"assistant:" + answerA, "user:" + request} {
		if n := strings.Count(afterDrop, once); n != 1 {
			t.Fatalf("%q appears %d times after the drop, want once: %q", once, n, afterDrop)
		}
	}
	if strings.Contains(afterDrop, answerB) {
		t.Fatalf("B was stored before it arrived: %q", afterDrop)
	}
	offset, delivered := cursorOf(t, conn)
	t.Logf("stored cursor: offset=%d delivered=%d (turn starts at 0, drop at %d)",
		offset, delivered, len(head)+len(marker))
	if delivered <= 0 {
		t.Fatalf("delivered = %d, want the part already stored to be recorded", delivered)
	}

	// The connection is back and the rest of the turn is there. A second follow
	// resumes from the stored cursor and delivered position.
	d.setFail(false)
	d.reveal(len(full))
	if _, _, err := engine.Queue(ctx, 1, "그리고 배포도"); err != nil {
		t.Fatalf("resume via a new send: %v", err)
	}
	engine.Wait()

	got := history(t, store)
	t.Logf("after the resume: %s", got)
	// Each part of the first turn is stored exactly once, in the order the
	// platform recorded: A, the request, then B.
	for _, once := range []string{"assistant:" + answerA, "user:" + request, answerB} {
		if n := strings.Count(got, once); n != 1 {
			t.Fatalf("%q appears %d times after the resume, want once: %q", once, n, got)
		}
	}
	ia := strings.Index(got, "assistant:"+answerA)
	ir := strings.Index(got, "user:"+request)
	ib := strings.Index(got, answerB)
	if !(ia < ir && ir < ib) {
		t.Fatalf("order across the boundary is A=%d request=%d B=%d, want A < request < B: %q", ia, ir, ib, got)
	}
	// Exactly one mid-turn offer was ever made, and the resume made none.
	//
	// The first send's turn was running, so the request was offered and applied
	// — that is the one call. The resuming send found no turn running (the one
	// that was given up released its claim), so it went out as its own turn
	// without offering anything. What matters here is the second half: picking
	// a turn back up must not re-offer a request the platform already applied,
	// or the session would be told the same thing twice.
	d.mu.Lock()
	steers := d.steerSeen
	d.mu.Unlock()
	if steers != 1 {
		t.Fatalf("steer calls = %d, want only the first send's offer and no re-offer on resume", steers)
	}
}

// cursorOf reads the conversation's stored cursor and delivered position
// straight from the row, so the test asserts on what was persisted rather than
// on anything the engine kept in memory.
func cursorOf(t *testing.T, conn *sql.DB) (int64, int64) {
	t.Helper()
	var offset, delivered int64
	if err := conn.QueryRow(
		`SELECT transcript_offset, transcript_delivered FROM chat_sessions WHERE user_id = 1`,
	).Scan(&offset, &delivered); err != nil {
		t.Fatalf("read the stored cursor: %v", err)
	}
	return offset, delivered
}
