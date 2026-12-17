package chat_test

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/dlddu/pocket-aide/backend/internal/chat"
	"github.com/dlddu/pocket-aide/backend/internal/db"
)

// The consuming half of the cross-repo connection check.
//
// The bytes this feeds are not written here. They are the artifact
// session-platform's own test produced by running its real output pipeline —
// projector, UTF-8 normaliser, output sink, scrollback — over an
// A / applied-request / B / applied-request / C script
// (data-plane/cmd/agent/codex_steer_handoff_test.go). This test serves those
// exact bytes as the platform's read answer and lets this server's own receive
// and store path do the rest, so the ordering claim rests on one side's real
// output meeting the other side's real reader.
//
// STEER_HANDOFF_DIR names the artifact directory. Without it the test is
// skipped rather than silently weakened: a handoff nobody produced is not a
// handoff that passed.

// handoffPlatform replays one produced transcript as the session's output and
// answers a steer with the id the producer recorded, in the order it recorded
// them. It reveals the transcript a prefix at a time so the turn is genuinely
// open while a request is applied, as it is in a live session.
type handoffPlatform struct {
	mu       sync.Mutex
	full     []byte
	revealed int
	// cuts are the byte offsets to reveal up to, one per applied request, with
	// the whole transcript last.
	cuts    []int
	ids     []string
	applied int
	reads   []readTrace
}

type readTrace struct {
	Offset     int    `json:"offset"`
	Bytes      int    `json:"bytes"`
	NextOffset int    `json:"next_offset"`
	Note       string `json:"note,omitempty"`
}

func (h *handoffPlatform) Do(_ context.Context, method, path string, body []byte) (int, []byte, error) {
	h.mu.Lock()
	defer h.mu.Unlock()
	switch {
	case method == http.MethodPost && path == "/sessions":
		return http.StatusCreated, []byte(`{"id":"cx1"}`), nil
	case method == http.MethodGet && path == "/sessions":
		return http.StatusOK, []byte(`{"sessions":[]}`), nil
	case strings.HasSuffix(path, "/write"):
		return http.StatusAccepted, []byte(`{}`), nil
	case strings.HasSuffix(path, "/read"):
		var req struct{ Offset int }
		_ = json.Unmarshal(body, &req)
		tail := []byte{}
		if req.Offset <= h.revealed {
			tail = h.full[req.Offset:h.revealed]
		}
		h.reads = append(h.reads, readTrace{Offset: req.Offset, Bytes: len(tail), NextOffset: h.revealed})
		out, _ := json.Marshal(map[string]any{"payload": string(tail), "nextOffset": h.revealed})
		return http.StatusOK, out, nil
	case strings.HasSuffix(path, "/steer"):
		if h.applied >= len(h.ids) {
			return http.StatusConflict, []byte(`{"status":"rejected","reason":"no turn"}`), nil
		}
		id := h.ids[h.applied]
		// Applying reveals the produced bytes up to and past that request's
		// marker — the platform writes the marker before it answers applied.
		h.revealed = h.cuts[h.applied]
		h.applied++
		out, _ := json.Marshal(map[string]string{"status": "applied", "id": id, "turnId": "t1"})
		return http.StatusOK, out, nil
	}
	return http.StatusNotFound, nil, nil
}

func (h *handoffPlatform) trace() []readTrace {
	h.mu.Lock()
	defer h.mu.Unlock()
	return append([]readTrace(nil), h.reads...)
}

// TestEngine_RealPlatformOutputIsStoredInOrder is the connection check.
func TestEngine_RealPlatformOutputIsStoredInOrder(t *testing.T) {
	dir := os.Getenv("STEER_HANDOFF_DIR")
	if dir == "" {
		t.Skip("set STEER_HANDOFF_DIR to the artifact session-platform's producer test wrote")
	}
	produced, err := os.ReadFile(filepath.Join(dir, "transcript.bin"))
	if err != nil {
		t.Fatalf("read the produced transcript: %v", err)
	}
	var meta struct {
		AppliedIDs []string `json:"applied_ids"`
		Bytes      int      `json:"bytes"`
		SHA256     string   `json:"sha256"`
	}
	raw, err := os.ReadFile(filepath.Join(dir, "meta.json"))
	if err != nil {
		t.Fatalf("read the handoff meta: %v", err)
	}
	if err := json.Unmarshal(raw, &meta); err != nil {
		t.Fatalf("decode the handoff meta: %v", err)
	}
	// The bytes are the producer's, unchanged on the way over.
	sum := sha256.Sum256(produced)
	if got := hex.EncodeToString(sum[:]); got != meta.SHA256 {
		t.Fatalf("transcript sha256 = %s, want the produced %s", got, meta.SHA256)
	}
	if len(produced) != meta.Bytes {
		t.Fatalf("transcript = %d bytes, want the produced %d", len(produced), meta.Bytes)
	}
	t.Logf("handoff in: %d bytes, sha256 %s, applied ids %v", len(produced), meta.SHA256, meta.AppliedIDs)

	// Reveal up to just past each applied request's marker, then everything.
	cuts := make([]int, 0, len(meta.AppliedIDs))
	for _, id := range meta.AppliedIDs {
		marker := "\x1esession-platform steer seq=1 id=" + id + "\n"
		i := strings.Index(string(produced), marker)
		if i < 0 {
			t.Fatalf("the produced transcript has no marker for %s", id)
		}
		cuts = append(cuts, i+len(marker))
	}
	cuts[len(cuts)-1] = len(produced)

	h := &handoffPlatform{full: produced, ids: meta.AppliedIDs, cuts: cuts}
	// Open the turn with its prompt and answer A, up to the first marker's start.
	h.revealed = cuts[0] - len("\x1esession-platform steer seq=1 id="+meta.AppliedIDs[0]+"\n")

	store, engine := newPlacingEngineFor(t, h)
	ctx := context.Background()
	if _, err := engine.Send(ctx, 1, "머지해줘"); err != nil {
		t.Fatalf("send: %v", err)
	}
	for i, id := range meta.AppliedIDs {
		sent, queued, err := engine.Queue(ctx, 1, requestFor(i))
		if err != nil {
			t.Fatalf("queue %s: %v", id, err)
		}
		if queued != nil {
			t.Fatalf("request %s was queued (%+v), want the running turn to take it", id, queued)
		}
		if sent.Content != requestFor(i) {
			t.Fatalf("request %s stored as %+v", id, sent)
		}
		t.Logf("boundary: applied id=%s -> stored row id=%d content=%q", id, sent.ID, sent.Content)
	}
	engine.Wait()

	got := history(t, store)
	want := "user:머지해줘|" +
		"assistant:확인했습니다. 충돌 없음.|" +
		"user:첫 추가 요청|" +
		"assistant:승인 확인, 머지했습니다.|" +
		"user:둘째 추가 요청|" +
		"assistant:배포까지 끝났습니다.|"
	if got != want {
		t.Fatalf("stored order =\n%q\nwant\n%q", got, want)
	}
	t.Logf("stored order: %s", got)

	// Reconnect: the same read again, from a fresh reader of the same rows.
	if again := history(t, store); again != want {
		t.Fatalf("after reconnect =\n%q\nwant\n%q", again, want)
	}
	// Nothing is duplicated or missing: each request once, each answer once.
	for _, once := range []string{"user:첫 추가 요청", "user:둘째 추가 요청",
		"assistant:확인했습니다. 충돌 없음.", "assistant:승인 확인, 머지했습니다.", "assistant:배포까지 끝났습니다."} {
		if n := strings.Count(got, once); n != 1 {
			t.Fatalf("%q appears %d times, want once: %q", once, n, got)
		}
	}
	for _, trace := range h.trace() {
		t.Logf("read: offset=%d bytes=%d next=%d", trace.Offset, trace.Bytes, trace.NextOffset)
	}
}

func requestFor(i int) string {
	if i == 0 {
		return "첫 추가 요청"
	}
	return "둘째 추가 요청"
}

// newPlacingEngineFor builds the engine over any platform implementation.
func newPlacingEngineFor(t *testing.T, p chat.Platform) (*chat.Store, *chat.Engine) {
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

// newPlacingEngineWithDB is newPlacingEngineFor with the connection exposed, so
// a test can read the persisted cursor directly.
func newPlacingEngineWithDB(t *testing.T, p chat.Platform) (*chat.Store, *chat.Engine, *sql.DB) {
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
	// A short outage so a test can drop the connection and see the follow give
	// the turn up without waiting out the production window.
	engine := chat.NewEngine(store, p, nil).WithPoll(5 * time.Millisecond).
		WithFollowOutage(50 * time.Millisecond)
	t.Cleanup(engine.Wait)
	return store, engine, conn
}
