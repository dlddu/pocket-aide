package chat

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/dlddu/pocket-aide/backend/internal/db"
)

// stubPlatform answers the keyed reads and writes the hand-over makes. turns is
// what it took, by key.
type stubPlatform struct {
	mu      sync.Mutex
	epoch   string
	turns   map[string]int
	writes  []string
	onWrite func(key string) (status int, take bool, err error)
	askErr  error
	log     string // what a plain read returns
}

func (p *stubPlatform) Upload(context.Context, string, io.Reader) (int, []byte, error) {
	return 501, nil, nil
}

func (p *stubPlatform) Do(_ context.Context, _, path string, body []byte) (int, []byte, error) {
	p.mu.Lock()
	defer p.mu.Unlock()
	var req struct {
		TurnKey string `json:"turnKey"`
		Payload string `json:"payload"`
		Offset  int64  `json:"offset"`
	}
	_ = json.Unmarshal(body, &req)
	switch {
	case strings.HasSuffix(path, "/write"):
		p.writes = append(p.writes, req.TurnKey+"="+req.Payload)
		status, take, err := p.onWrite(req.TurnKey)
		if take && p.turns[req.TurnKey] == 0 {
			p.turns[req.TurnKey] = len(p.turns) + 1
		}
		return status, []byte(`{}`), err
	case strings.HasSuffix(path, "/read") && req.TurnKey != "":
		if p.askErr != nil {
			return 0, nil, p.askErr
		}
		turn := map[string]any{"turn_key": req.TurnKey, "state": "absent", "epoch": p.epoch}
		if seq := p.turns[req.TurnKey]; seq != 0 {
			turn["state"], turn["ticket"], turn["seq"] = "running", p.epoch+"-"+string(rune('0'+seq)), seq
		}
		raw, _ := json.Marshal(map[string]any{"turn": turn})
		return 200, raw, nil
	case strings.HasSuffix(path, "/read"):
		at := min(int(req.Offset), len(p.log))
		raw, _ := json.Marshal(map[string]any{"payload": p.log[at:], "nextOffset": len(p.log)})
		return 200, raw, nil
	}
	return 200, []byte(`{"state":"active"}`), nil
}

func handoverEngine(t *testing.T) (*Store, *Engine, *stubPlatform, int64) {
	t.Helper()
	conn, err := db.Open(filepath.Join(t.TempDir(), "chat.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = conn.Close() })
	if _, err := conn.Exec(`INSERT INTO users (id, oidc_sub) VALUES (1, 'u1'), (2, 'u2')`); err != nil {
		t.Fatal(err)
	}
	store := New(conn)
	conv, err := store.Conversation(context.Background(), 1)
	if err != nil {
		t.Fatal(err)
	}
	if err := store.SetPlatform(context.Background(), 1, conv.ID, "s1", 0); err != nil {
		t.Fatal(err)
	}
	platform := &stubPlatform{epoch: "e1", turns: map[string]int{}}
	return store, newHandoverEngine(store, platform), platform, conv.ID
}

func newHandoverEngine(store *Store, platform *stubPlatform) *Engine {
	return NewEngine(store, platform, nil).WithPoll(time.Millisecond).WithFollowOutage(time.Millisecond)
}

func waitingTopicMessage(t *testing.T, store *Store, convID int64, id string) QueuedMessage {
	t.Helper()
	ctx := context.Background()
	topic, err := store.CreateTopic(ctx, 1, convID, NewTopic{Title: "주제 " + id})
	if err != nil {
		t.Fatal(err)
	}
	q := QueuedMessage{ID: id, Content: "말 " + id, QueuedAt: 7, TopicID: topic.ID}
	if ok, err := store.queueMessage(ctx, 1, convID, q); err != nil || !ok {
		t.Fatalf("queue = %v, %v", ok, err)
	}
	return q
}

func wantWaiting(t *testing.T, store *Store, convID int64, want *QueuedMessage) {
	t.Helper()
	got, err := store.GetQueued(context.Background(), 1, convID)
	if err != nil {
		t.Fatal(err)
	}
	a, _ := json.Marshal(got)
	b, _ := json.Marshal(want)
	if string(a) != string(b) {
		t.Fatalf("waiting = %s, want %s", a, b)
	}
}

// A process that dies anywhere between taking the message and hearing back
// loses nothing: the next one finds it waiting, or sent.
func TestHandover_CrashLosesNothing(t *testing.T) {
	for _, tc := range []struct {
		name          string
		taken         bool
		epoch         string // the agent's run when the next process asks
		state         string // as it waits after the crash
		writes, turns int
	}{
		{name: "before the write", epoch: "e1", state: QueuedUnconfirmed, writes: 1, turns: 1},
		{name: "after the platform took it", taken: true, epoch: "e1", turns: 1},
		{name: "before the write, and the session was restored", epoch: "e2", state: QueuedUnconfirmed},
	} {
		t.Run(tc.name, func(t *testing.T) {
			store, engine, platform, conv := handoverEngine(t)
			ctx := context.Background()
			q := waitingTopicMessage(t, store, conv, "q1")
			c, _ := store.GetSession(ctx, 1, conv)
			o, again, err := engine.queuedSend(ctx, 1, conv, c, &q)
			if err != nil || again {
				t.Fatalf("queuedSend = %v, %v", again, err)
			}
			o.epoch = "e1"
			// What is on disk when the process dies inside post.
			if err := store.saveSend(ctx, 1, conv, o, true); err != nil {
				t.Fatal(err)
			}
			wantWaiting(t, store, conv, nil)
			if ok, _ := store.queueMessage(ctx, 1, conv, QueuedMessage{ID: "q2", Content: "뒤"}); ok {
				t.Fatal("another message took the place of one that may have to come back")
			}
			if tc.taken {
				platform.turns[o.key] = 1
			}
			platform.epoch = tc.epoch
			platform.onWrite = func(string) (int, bool, error) { return 0, true, errors.New("reset") }

			next := newHandoverEngine(store, platform)
			if _, err := next.settleSends(ctx, 1, conv); err != nil {
				t.Fatal(err)
			}
			if tc.state == "" {
				wantWaiting(t, store, conv, nil)
			} else {
				q.State = tc.state
				wantWaiting(t, store, conv, &q)
				// Only the dispatch: the turn has no transcript to follow here.
				platform.log = marker("input", 1) + o.req.Text + marker("output", 1) + "답" + marker("end", 1)
				next.claim(1)
				next.drainQueued(ctx, 1, conv)
				next.release(1)
			}
			if len(platform.writes) != tc.writes || len(platform.turns) != tc.turns {
				t.Fatalf("writes %q, turns %v", platform.writes, platform.turns)
			}
			if tc.writes == 1 && platform.writes[0] != "chat-q1="+o.req.Text {
				t.Fatalf("written again as %q", platform.writes[0])
			}
			sent, _ := store.RequestsWithReceipt(ctx, 1, conv, 9)
			if len(sent) != tc.turns || (tc.turns == 1 && (sent[0].TopicID != q.TopicID || sent[0].Content != q.Content)) {
				t.Fatalf("messages = %+v", sent)
			}
			if tc.turns == 0 {
				wantWaiting(t, store, conv, &q)
			}
		})
	}
}

func marker(kind string, seq int) string {
	out := "\x1e" + turnLead + kind + " seq=" + string(rune('0'+seq))
	if kind == "end" {
		out += " status=ok"
	}
	return out + "\n"
}

// A cancel and any number of takers settle on one of them, and a canceled
// message does not come back.
func TestHandover_OneTakerWins(t *testing.T) {
	store, engine, platform, conv := handoverEngine(t)
	ctx := context.Background()
	for i := range 12 {
		q := waitingTopicMessage(t, store, conv, "q"+string(rune('a'+i)))
		c, _ := store.GetSession(ctx, 1, conv)
		o, _, err := engine.queuedSend(ctx, 1, conv, c, &q)
		if err != nil {
			t.Fatal(err)
		}
		var wg sync.WaitGroup
		results := make([]bool, 4)
		for n := range results {
			wg.Add(1)
			go func() {
				defer wg.Done()
				if n == 0 {
					results[n], _ = store.ClearQueued(ctx, 1, conv, q.ID)
					return
				}
				results[n] = store.saveSend(ctx, 1, conv, o, true) == nil
			}()
		}
		wg.Wait()
		won := 0
		for _, ok := range results {
			if ok {
				won++
			}
		}
		if won != 1 {
			t.Fatalf("%d of them took the message: %v", won, results)
		}
		if err := store.requeueSend(ctx, 1, conv, q); err != nil {
			t.Fatal(err)
		}
		if results[0] {
			wantWaiting(t, store, conv, nil)
			continue
		}
		q.State = QueuedUnconfirmed
		wantWaiting(t, store, conv, &q)
		if ok, _ := store.ClearQueued(ctx, 2, conv, q.ID); ok {
			t.Fatal("another user canceled it")
		}
		if ok, _ := store.ClearQueued(ctx, 1, conv, q.ID); !ok {
			t.Fatal("an unconfirmed message could not be canceled")
		}
		if err := store.requeueSend(ctx, 1, conv, q); err != nil {
			t.Fatal(err)
		}
		wantWaiting(t, store, conv, nil)
		if err := store.dropSend(ctx, o.key); err != nil {
			t.Fatal(err)
		}
	}
	if len(platform.writes) != 0 {
		t.Fatalf("writes = %q", platform.writes)
	}
}

// Canceled while it is being prepared, the message does not go out. A session
// that cannot be read keeps it waiting, unsent. One the platform keeps turning
// down is tried a bounded number of times, always as the same request.
func TestHandover_SendsOnlyWhatStillWaits(t *testing.T) {
	store, engine, platform, conv := handoverEngine(t)
	ctx := context.Background()
	q := waitingTopicMessage(t, store, conv, "q1")
	drain := func() {
		engine.claim(1)
		engine.drainQueued(ctx, 1, conv)
		engine.release(1)
	}
	platform.askErr = errors.New("down")
	drain()
	wantWaiting(t, store, conv, &q)
	platform.askErr = nil

	c, _ := store.GetSession(ctx, 1, conv)
	o, _, _ := engine.queuedSend(ctx, 1, conv, c, &q)
	if ok, err := store.ClearQueued(ctx, 1, conv, q.ID); !ok || err != nil {
		t.Fatal(err)
	}
	if _, _, err := engine.post(ctx, 1, conv, o, true); !errors.Is(err, errNotWaiting) {
		t.Fatalf("post after the cancel = %v", err)
	}
	if len(platform.writes) != 0 {
		t.Fatalf("writes = %q", platform.writes)
	}

	q = waitingTopicMessage(t, store, conv, "q2")
	platform.onWrite = func(string) (int, bool, error) { return 422, false, nil }
	for i := range maxSendAttempts + 5 {
		if i == 1 {
			wantWaiting(t, store, conv, &q)
		}
		drain()
	}
	if len(platform.writes) != maxSendAttempts {
		t.Fatalf("written %d times", len(platform.writes))
	}
	for _, w := range platform.writes {
		if w != platform.writes[0] {
			t.Fatalf("a retry changed the request: %q", w)
		}
	}
	q.State = QueuedRefused
	wantWaiting(t, store, conv, &q)
	if ok, err := store.ClearQueued(ctx, 1, conv, q.ID); !ok || err != nil {
		t.Fatal(err)
	}
	if open, _ := store.openSends(ctx, 1, conv); len(open) != 0 {
		t.Fatalf("open sends = %+v", open)
	}
}

// A reply stored before its send could be confirmed joins the send's topic and
// run later, and only that send's. Until then it changes nothing.
func TestHandover_HeldReplyIsAttachedLater(t *testing.T) {
	store, engine, platform, conv := handoverEngine(t)
	ctx := context.Background()
	topic, err := store.CreateTopic(ctx, 1, conv, NewTopic{Title: "조사", Investigate: true})
	if err != nil {
		t.Fatal(err)
	}
	_, run, err := store.takeInvestigation(ctx, 1, time.Now().Unix())
	if err != nil {
		t.Fatal(err)
	}
	send := func(key string, req sendRequest) {
		t.Helper()
		o := openSend{key: key, sessionID: "s1", req: req, createdAt: time.Now().Unix()}
		if err := store.saveSend(ctx, 1, conv, o, false); err != nil {
			t.Fatal(err)
		}
	}
	reply := func(seq int, text string) {
		t.Helper()
		f := &turnFollower{}
		f.feed([]byte(marker("input", seq)+"질문\n"+marker("output", seq)+text+marker("end", seq)), nil)
		if err := engine.saveReply(ctx, 1, conv, "s1", f, nil); err != nil {
			t.Fatal(err)
		}
	}
	topicsOf := func() (out []int64) {
		t.Helper()
		page, err := store.LatestMessages(ctx, 1, conv, 50)
		if err != nil {
			t.Fatal(err)
		}
		for _, m := range page.Messages {
			if m.Role == RoleAssistant {
				out = append(out, m.TopicID)
			}
		}
		return out
	}
	send("k1", sendRequest{Content: "조사", Text: "조사", TopicID: topic.ID, Kind: topicKindInvestigation, Run: run})
	platform.turns["k1"] = 2
	platform.askErr = errors.New("down")
	reply(1, "남의 답")
	reply(2, "결과"+topicReportOpen+` {"topic_id":1,"investigation":"done"} `+topicReportClose)
	if got := topicsOf(); got[0] != 0 || got[1] != 0 {
		t.Fatalf("replies went to %v before anything was known", got)
	}
	if got, _ := store.Topic(ctx, 1, topic.ID); got.Investigation.State != InvestigationRunning {
		t.Fatalf("investigation = %+v", got.Investigation)
	}

	// A long outage gives nothing up.
	late := newHandoverEngine(store, platform)
	late.now = func() time.Time { return time.Now().Add(3 * openSendLimit) }
	if _, err := late.settleSends(ctx, 1, conv); err != nil {
		t.Fatal(err)
	}
	platform.askErr = nil
	for range 2 {
		if sure, err := late.settleSends(ctx, 1, conv); err != nil || !sure {
			t.Fatalf("settle = %v, %v", sure, err)
		}
	}
	if got := topicsOf(); got[0] != 0 || got[1] != topic.ID {
		t.Fatalf("replies went to %v", got)
	}
	got, _ := store.Topic(ctx, 1, topic.ID)
	if got.Investigation.State != InvestigationDone || got.Investigation.Result != "결과" {
		t.Fatalf("investigation = %+v", got.Investigation)
	}
	if held, _ := store.heldReplies(ctx, conv); len(held) != 0 {
		t.Fatalf("still held: %+v", held)
	}

	// Two finished turns under one number: neither is claimed.
	send("k2", sendRequest{Content: "말", Text: "말", TopicID: topic.ID})
	platform.turns["k2"] = 5
	platform.askErr = errors.New("down")
	reply(5, "하나")
	reply(5, "둘")
	platform.askErr = nil
	if _, err := late.settleSends(ctx, 1, conv); err != nil {
		t.Fatal(err)
	}
	if got := topicsOf(); got[2] != 0 || got[3] != 0 {
		t.Fatalf("an ambiguous reply was claimed: %v", got)
	}
}
