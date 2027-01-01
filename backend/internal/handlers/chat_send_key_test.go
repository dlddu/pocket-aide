package handlers_test

import (
	"database/sql"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/go-chi/chi/v5"

	"github.com/dlddu/pocket-aide/backend/internal/chat"
	"github.com/dlddu/pocket-aide/backend/internal/db"
	"github.com/dlddu/pocket-aide/backend/internal/handlers"
	"github.com/dlddu/pocket-aide/backend/internal/sessions"
)

// sendPlatform keeps to the two session-platform contracts a send rests on:
// a write's turnKey runs once (AC-C3), and a mid-turn message has no key
// (AC-J9). A turn stays up while held is set.
type sendPlatform struct {
	mu         sync.Mutex
	transcript string
	keys       map[string]int // turnKey → turn number
	prompts    []string       // every turn that ran
	steered    []string       // every message a running turn took
	applied    map[string]bool
	// steeredInto is the turn each of them reached.
	steeredInto []int
	running     int // the turn that is up; 0 is none
	held        bool

	loseWrites int // the next writes run but are not answered
	dropWrites int // the next writes neither run nor are answered
	failAsks   int // the next reads naming a key are not answered
	// afterLoss is failAsks from the next lost or dropped write on.
	afterLoss int
	// steer is how a mid-turn message goes: "apply", "lose" (taken, not
	// answered), "gone" (taken, and the runner ended before it said so), or
	// empty for a refusal.
	steer string
	late  chan struct{} // when set, a mid-turn message is answered after it
	// onSteer runs when a mid-turn message arrives, before the turn it meets
	// is looked at, without the lock.
	onSteer func()
	tasks   string // the work records, as the platform lists them
	// reply, when set, is a turn's answer to its prompt.
	reply func(prompt string) string
	calls []string // every call that is not a read
	epoch string
}

func (p *sendPlatform) end(seq int) {
	reply := "re: " + p.prompts[seq-1]
	if p.reply != nil {
		reply = p.reply(p.prompts[seq-1])
	}
	p.transcript += fmt.Sprintf("\x1esession-platform output seq=%d\n%s\n\x1esession-platform end seq=%d status=ok\n", seq, reply, seq)
	p.running = 0
}

func (p *sendPlatform) start(prompt string) int {
	p.prompts = append(p.prompts, prompt)
	p.running = len(p.prompts)
	p.transcript += fmt.Sprintf("\x1esession-platform input seq=%d\n%s\n", p.running, prompt)
	return p.running
}

// finish ends the turn that is up and lets later ones end by themselves.
func (p *sendPlatform) finish() {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.held = false
	if p.running != 0 {
		p.end(p.running)
	}
}

func (p *sendPlatform) set(fn func()) {
	p.mu.Lock()
	defer p.mu.Unlock()
	fn()
}

func (p *sendPlatform) ran() (prompts, steered []string) {
	p.mu.Lock()
	defer p.mu.Unlock()
	return append([]string(nil), p.prompts...), append([]string(nil), p.steered...)
}

func (p *sendPlatform) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	raw, _ := io.ReadAll(r.Body)
	p.mu.Lock()
	defer p.mu.Unlock()
	path := strings.TrimPrefix(r.URL.Path, "/api/v1")
	if r.Method != http.MethodGet && !strings.HasSuffix(path, "/read") {
		p.calls = append(p.calls, r.Method+" "+path)
	}
	answer := func(status int, v any) {
		w.WriteHeader(status)
		_ = json.NewEncoder(w).Encode(v)
	}
	if strings.HasSuffix(path, "/attachments") {
		answer(200, map[string]any{"attachment": map[string]any{"digest": fmt.Sprintf("%064x", len(raw)), "bytes": len(raw), "kind": "png", "stored": true}})
		return
	}
	var body struct {
		Payload string `json:"payload"`
		TurnKey string `json:"turnKey"`
		Offset  int    `json:"offset"`
		Text    string `json:"text"`
		Ticket  string `json:"ticket"`
	}
	_ = json.Unmarshal(raw, &body)
	switch {
	case path == "/sessions" && r.Method == http.MethodGet:
		answer(200, map[string]any{"sessions": []any{}})
	case path == "/sessions":
		answer(201, map[string]string{"id": "cx1"})
	case strings.HasSuffix(path, "/write"):
		if p.dropWrites > 0 {
			p.dropWrites--
			p.failAsks = p.afterLoss
			answer(504, map[string]any{})
			return
		}
		seq, replayed := p.keys[body.TurnKey]
		if !replayed {
			seq = p.start(body.Payload)
			p.keys[body.TurnKey] = seq
			if !p.held {
				p.end(seq)
			}
		}
		if p.loseWrites > 0 {
			p.loseWrites--
			p.failAsks = p.afterLoss
			answer(504, map[string]any{})
			return
		}
		answer(200, map[string]any{"ticket": fmt.Sprintf("r-%d", seq), "accepted_seq": seq, "replayed": replayed})
	case strings.HasSuffix(path, "/read"):
		page := map[string]any{"payload": p.transcript[min(body.Offset, len(p.transcript)):], "nextOffset": len(p.transcript)}
		if body.TurnKey != "" {
			if p.failAsks > 0 {
				p.failAsks--
				answer(500, map[string]any{})
				return
			}
			turn := map[string]any{"turn_key": body.TurnKey, "state": "absent", "epoch": p.epoch}
			if seq := p.keys[body.TurnKey]; seq != 0 {
				turn["ticket"], turn["seq"], turn["state"] = fmt.Sprintf("r-%d", seq), seq, "done"
				if seq == p.running {
					turn["state"] = "running"
				}
			}
			page["turn"] = turn
		}
		answer(200, page)
	case strings.HasSuffix(path, "/steer"):
		if p.onSteer != nil {
			p.mu.Unlock()
			p.onSteer()
			p.mu.Lock()
		}
		if p.running == 0 || p.steer == "" || (body.Ticket != "" && body.Ticket != fmt.Sprintf("r-%d", p.running)) {
			answer(409, map[string]string{"status": "rejected", "reason": "no turn is running"})
			return
		}
		if body.Ticket != "" && p.applied[body.Ticket+body.Text] {
			answer(200, map[string]any{"status": "applied", "replayed": true})
			return
		}
		p.steered = append(p.steered, body.Text)
		p.steeredInto = append(p.steeredInto, p.running)
		if p.applied == nil {
			p.applied = map[string]bool{}
		}
		p.applied[body.Ticket+body.Text] = true
		if p.late != nil {
			p.mu.Unlock()
			<-p.late
			p.mu.Lock()
		}
		switch p.steer {
		case "lose":
			answer(504, map[string]any{})
		case "gone":
			answer(409, map[string]string{"status": "rejected", "reason": "the runner stopped before it answered"})
		default:
			answer(200, map[string]string{"status": "applied"})
		}
	case strings.HasSuffix(path, "/work/tasks"):
		if p.tasks == "" {
			answer(409, map[string]string{"error": "no pod"})
			return
		}
		_, _ = w.Write([]byte(p.tasks))
	case r.Method == http.MethodGet:
		answer(200, map[string]any{"id": "cx1", "state": "active"})
	default:
		w.WriteHeader(http.StatusTeapot)
	}
}

// sendServer is one server process over a database that outlives it.
type sendServer struct {
	http.Handler
	conn   *sql.DB
	engine *chat.Engine
}

func newSendServer(t *testing.T, path string, p *sendPlatform) sendServer {
	t.Helper()
	conn, err := db.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = conn.Close() })
	if _, err := conn.Exec(`INSERT OR IGNORE INTO users (id, oidc_sub) VALUES (1, 'u1'), (2, 'u2')`); err != nil {
		t.Fatal(err)
	}
	srv := httptest.NewServer(p)
	t.Cleanup(srv.Close)
	store := chat.New(conn)
	engine := chat.NewEngine(store, sessions.NewClient(srv.URL), nil).WithPoll(2 * time.Millisecond).
		WithCatchUpEvery(0).WithAttachments(chat.NewAttachments(conn, path))
	t.Cleanup(func() { p.finish(); engine.Wait() })
	r := chi.NewRouter()
	r.Get("/api/chat", handlers.GetChat(store, engine, chat.NewPresence()))
	r.Post("/api/chat/messages", handlers.SendChatMessage(store, engine))
	r.Delete("/api/chat/queue", handlers.CancelQueuedChatMessage(engine))
	r.Post("/api/chat/attachments", handlers.PostChatAttachment(store, engine))
	handlers.ChatTopicRoutes(r, store, engine)
	return sendServer{Handler: r, conn: conn, engine: engine}
}

func newSendTest(t *testing.T) (sendServer, *sendPlatform, string) {
	t.Helper()
	p := &sendPlatform{keys: map[string]int{}, epoch: "e1"}
	path := filepath.Join(t.TempDir(), "chat.db")
	return newSendServer(t, path, p), p, path
}

type sendView struct {
	Code    string `json:"code"`
	Message *struct {
		ID          int64             `json:"id"`
		Content     string            `json:"content"`
		TopicID     int64             `json:"topic_id"`
		Attachments []json.RawMessage `json:"attachments"`
	} `json:"message"`
	Queued *struct {
		ID    string `json:"id"`
		State string `json:"state"`
	} `json:"queued"`
	Send *struct {
		ClientKey string `json:"client_key"`
		State     string `json:"state"`
		Replayed  bool   `json:"replayed"`
	} `json:"send"`
}

func (v sendView) state() string {
	if v.Send == nil {
		return ""
	}
	return v.Send.State
}

func (s sendServer) send(t *testing.T, userID int64, want int, body map[string]any) sendView {
	t.Helper()
	rec := chatDo(t, s, http.MethodPost, "/api/chat/messages", body, userID)
	if rec.Code != want {
		t.Fatalf("send %v = %d %s, want %d", body, rec.Code, rec.Body, want)
	}
	var v sendView
	_ = json.Unmarshal(rec.Body.Bytes(), &v)
	return v
}

func (s sendServer) history(t *testing.T, userID int64) string {
	t.Helper()
	out := ""
	for _, m := range getChat(t, s, userID).Messages {
		out += m.Role + ":" + m.Content + "|"
	}
	return out
}

func (p *sendPlatform) wantRan(t *testing.T, prompts, steered int) {
	t.Helper()
	gotPrompts, gotSteered := p.ran()
	if len(gotPrompts) != prompts || len(gotSteered) != steered {
		t.Fatalf("the platform ran %q and took %q, want %d and %d", gotPrompts, gotSteered, prompts, steered)
	}
}

func say(key, content string) map[string]any {
	return map[string]any{"client_key": key, "content": content}
}

func TestChatSendKey_RepeatIsAnsweredNotSent(t *testing.T) {
	s, p, path := newSendTest(t)
	first := s.send(t, 1, 202, say("k1", "hello"))
	if first.Message == nil || first.state() != chat.SendSent || first.Send.Replayed {
		t.Fatalf("first = %+v", first)
	}
	s.engine.Wait()
	for _, server := range []sendServer{s, newSendServer(t, path, p)} {
		again := server.send(t, 1, 202, say("k1", "hello"))
		if again.Message == nil || again.Message.ID != first.Message.ID || !again.Send.Replayed {
			t.Fatalf("again = %+v, want message %d", again, first.Message.ID)
		}
	}
	p.wantRan(t, 1, 0)
	// The same words under a new key are meant, and a key is its user's own.
	if v := s.send(t, 1, 202, say("k2", "hello")); v.Message == nil || v.Message.ID == first.Message.ID {
		t.Fatalf("new key = %+v", v)
	}
	s.engine.Wait()
	p.wantRan(t, 2, 0)
	if v := s.send(t, 2, 202, say("k1", "something else")); v.Send.Replayed || v.Message.Content != "something else" {
		t.Fatalf("other user = %+v", v)
	}
	s.engine.Wait()
	p.wantRan(t, 3, 0)
	var kept string
	if err := s.conn.QueryRow(`SELECT group_concat(digest || send_id || client_key) FROM chat_send_keys`).Scan(&kept); err != nil || strings.Contains(kept, "hello") {
		t.Fatalf("kept = %q, %v", kept, err)
	}
}

func TestChatSendKey_ConcurrentTriesSendOnce(t *testing.T) {
	s, p, _ := newSendTest(t)
	p.held, p.steer = true, "apply" // a second send would be steered or queued
	codes := make([]string, 8)
	var wg sync.WaitGroup
	for i := range codes {
		wg.Add(1)
		go func() {
			defer wg.Done()
			rec := httptest.NewRecorder()
			s.ServeHTTP(rec, authedRequest(http.MethodPost, "/api/chat/messages", []byte(`{"client_key":"k1","content":"hello"}`), 1))
			var v sendView
			_ = json.Unmarshal(rec.Body.Bytes(), &v)
			codes[i] = fmt.Sprint(rec.Code, " ", strings.TrimSpace(rec.Body.String()))
			if v.Message != nil {
				codes[i] = fmt.Sprint(rec.Code, v.Message.ID, v.state())
			}
		}()
	}
	wg.Wait()
	for _, c := range codes {
		if !strings.HasPrefix(c, "202") || strings.Contains(c, "{") || c != codes[0] {
			t.Fatalf("answers = %q, want the same message", codes)
		}
	}
	p.wantRan(t, 1, 0)
}

func TestChatSendKey_OtherContentIsRefused(t *testing.T) {
	s, p, _ := newSendTest(t)
	a, b := uploadedID(t, upload(t, s, "a.png", photoPNG(64), 1)), uploadedID(t, upload(t, s, "b.png", photoPNG(65), 1))
	rec := chatDo(t, s, http.MethodPost, "/api/chat/topics", map[string]any{"title": "t", "client_key": "t1"}, 1)
	var topic struct {
		ID int64 `json:"id"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &topic); err != nil || topic.ID == 0 {
		t.Fatalf("topic = %d %s", rec.Code, rec.Body)
	}
	with := func(content string, topicID int64, ids ...string) map[string]any {
		return map[string]any{"client_key": "k1", "content": content, "topic_id": topicID, "attachment_ids": ids}
	}
	first := s.send(t, 1, 202, with("look", 0, a))
	s.engine.Wait()
	if first.Message == nil || len(first.Message.Attachments) != 1 {
		t.Fatalf("first = %+v", first)
	}
	for name, body := range map[string]map[string]any{
		"content": with("look!", 0, a), "attachment": with("look", 0, b), "no attachment": with("look", 0),
		"more": with("look", 0, a, b), "topic": with("look", topic.ID, a),
	} {
		if v := s.send(t, 1, 409, body); v.Code != "client_key_reused" {
			t.Errorf("%s: code = %q", name, v.Code)
		}
	}
	// The files are swept a day later; the answer does not need them.
	if _, err := s.conn.Exec(`DELETE FROM chat_attachments`); err != nil {
		t.Fatal(err)
	}
	if v := s.send(t, 1, 202, with("look", 0, a)); v.Message == nil || v.Message.ID != first.Message.ID || len(v.Message.Attachments) != 1 {
		t.Fatalf("repeat = %+v", v)
	}
	p.wantRan(t, 1, 0)
	for _, key := range []string{"has space", strings.Repeat("k", 129), "한글"} {
		s.send(t, 1, 400, say(key, "x"))
	}
}

// A repeat after the topic stopped being the active one still answers.
func TestChatSendKey_RepeatAfterTheTopicMovedOn(t *testing.T) {
	s, p, _ := newSendTest(t)
	rec := chatDo(t, s, http.MethodPost, "/api/chat/topics", map[string]any{"title": "t", "client_key": "t1"}, 1)
	var topic struct {
		ID int64 `json:"id"`
	}
	_ = json.Unmarshal(rec.Body.Bytes(), &topic)
	body := map[string]any{"client_key": "k1", "content": "in it", "topic_id": topic.ID}
	if v := s.send(t, 1, 409, body); v.Code != "topic_not_active" {
		t.Fatalf("waiting topic = %+v", v)
	}
	if _, err := s.conn.Exec(`UPDATE chat_topics SET state = 'active'`); err != nil {
		t.Fatal(err)
	}
	first := s.send(t, 1, 202, body)
	s.engine.Wait()
	if _, err := s.conn.Exec(`UPDATE chat_topics SET state = 'waiting'`); err != nil {
		t.Fatal(err)
	}
	if v := s.send(t, 1, 202, body); v.Message == nil || v.Message.ID != first.Message.ID || v.Message.TopicID != topic.ID {
		t.Fatalf("repeat = %+v", v)
	}
	p.wantRan(t, 1, 0)
}

// The write ran and its answer was lost. Whether or not the platform can be
// asked at once, and whether or not the turn is over, it ran once.
func TestChatSendKey_LostWriteRunsOnce(t *testing.T) {
	for _, held := range []bool{false, true} {
		for _, unasked := range []int{0, 1} {
			t.Run(fmt.Sprintf("held=%v unasked=%d", held, unasked), func(t *testing.T) {
				s, p, path := newSendTest(t)
				s.send(t, 1, 202, say("k0", "first"))
				s.engine.Wait()
				p.set(func() { p.loseWrites, p.afterLoss, p.held, p.steer = 1, unasked, held, "apply" })
				want := chat.SendSent
				if unasked > 0 {
					want = chat.SendUnconfirmed
				}
				if v := s.send(t, 1, 202, say("k1", "second")); v.state() != want || (v.Message != nil) != (unasked == 0) {
					t.Fatalf("lost = %+v, want %s", v, want)
				}
				if !held {
					s.engine.Wait()
				}
				next := newSendServer(t, path, p)
				if v := next.send(t, 1, 202, say("k1", "second")); v.Message == nil || v.state() != chat.SendSent || !v.Send.Replayed {
					t.Fatalf("repeat = %+v", v)
				}
				p.wantRan(t, 2, 0)
			})
		}
	}
}

// The write never arrived. It goes out again only on proof of that, which a
// platform put back to an older state cannot give.
func TestChatSendKey_DroppedWrite(t *testing.T) {
	for _, tc := range []struct {
		epoch string
		ran   int
		state string
	}{{"e1", 2, chat.SendSent}, {"e2", 1, chat.SendUnconfirmed}} {
		t.Run(tc.epoch, func(t *testing.T) {
			s, p, _ := newSendTest(t)
			s.send(t, 1, 202, say("k0", "first"))
			s.engine.Wait()
			p.set(func() { p.dropWrites = 1 })
			if v := s.send(t, 1, 202, say("k1", "second")); v.state() != chat.SendUnconfirmed {
				t.Fatalf("dropped = %+v", v)
			}
			p.set(func() { p.epoch = tc.epoch })
			for range 2 {
				if v := s.send(t, 1, 202, say("k1", "second")); v.state() != tc.state {
					t.Fatalf("repeat = %+v, want %s", v, tc.state)
				}
				s.engine.Wait()
			}
			p.wantRan(t, tc.ran, 0)
		})
	}
}

// A mid-turn message the turn may have taken is neither queued to run again
// nor offered again, by itself, by a repeat or by a restart.
func TestChatSteer_LostAnswerIsHeld(t *testing.T) {
	for _, how := range []string{"lose", "gone"} {
		for _, key := range []string{"k1", ""} {
			t.Run(how+" key="+key, func(t *testing.T) {
				s, p, path := newSendTest(t)
				p.held, p.steer = true, how
				s.send(t, 1, 202, say("k0", "first"))
				body := map[string]any{"content": "second"}
				if key != "" {
					body = say(key, "second")
				}
				v := s.send(t, 1, 202, body)
				if v.Queued == nil || v.Queued.State != chat.QueuedUnconfirmed || (key == "") != (v.Send == nil) {
					t.Fatalf("lost = %+v", v)
				}
				id := v.Queued.ID
				if key != "" {
					if v := s.send(t, 1, 202, body); v.Queued == nil || v.Queued.ID != id || v.state() != chat.SendUnconfirmed || !v.Send.Replayed {
						t.Fatalf("repeat = %+v", v)
					}
				}
				// Nothing else is put past it into the turn.
				if v := s.send(t, 1, 409, say("k2", "third")); v.Code != "queue_full" {
					t.Fatalf("next = %+v", v)
				}
				p.finish()
				s.engine.Wait()
				next := newSendServer(t, path, p)
				for range 3 {
					if q := getChat(t, next, 1).Queued; q == nil || q.ID != id {
						t.Fatalf("queued = %+v, want %s", q, id)
					}
					next.engine.Wait()
				}
				p.wantRan(t, 1, 1)
				// It does not stop the conversation.
				if v := next.send(t, 1, 202, say("k2", "third")); v.Message == nil {
					t.Fatalf("after the turn = %+v", v)
				}
				next.engine.Wait()
				if rec := chatDo(t, next, http.MethodDelete, "/api/chat/queue?id="+id, nil, 1); rec.Code != http.StatusNoContent {
					t.Fatalf("cancel = %d %s", rec.Code, rec.Body)
				}
				if key != "" {
					if v := next.send(t, 1, 202, body); v.state() != chat.SendCanceled || v.Queued != nil || v.Message != nil {
						t.Fatalf("after cancel = %+v", v)
					}
				}
				if got := next.history(t, 1); got != "user:first|assistant:re: first|user:third|assistant:re: third|" {
					t.Fatalf("history = %q", got)
				}
				p.wantRan(t, 2, 1)
			})
		}
	}
}

// A held message waits for the person, and the topics' own work goes on.
func TestChatSteer_HeldMessageLetsAnInvestigationRun(t *testing.T) {
	s, p, _ := newSendTest(t)
	p.held, p.steer = true, "lose"
	s.send(t, 1, 202, say("k0", "first"))
	s.send(t, 1, 202, say("k1", "second"))
	chatDo(t, s, http.MethodPost, "/api/chat/topics", map[string]any{"title": "t", "client_key": "t1"}, 1)
	if rec := chatDo(t, s, http.MethodPost, "/api/chat/topics/1/investigate", map[string]any{"question": "why"}, 1); rec.Code/100 != 2 {
		t.Fatalf("investigate = %d %s", rec.Code, rec.Body)
	}
	p.finish()
	s.engine.Wait()
	if prompts, _ := p.ran(); len(prompts) != 2 || !strings.Contains(prompts[1], "why") {
		t.Fatalf("turns = %q, want the investigation", prompts)
	}
	if q := getChat(t, s, 1).Queued; q == nil || q.Content != "second" {
		t.Fatalf("queued = %+v", q)
	}
}

func TestChatSteer_AppliedOnce(t *testing.T) {
	s, p, _ := newSendTest(t)
	p.held, p.steer = true, "apply"
	s.send(t, 1, 202, say("k0", "first"))
	first := s.send(t, 1, 202, say("k1", "second"))
	if first.Message == nil || first.state() != chat.SendSent {
		t.Fatalf("steered = %+v", first)
	}
	if v := s.send(t, 1, 202, say("k1", "second")); v.Message == nil || v.Message.ID != first.Message.ID {
		t.Fatalf("repeat = %+v", v)
	}
	p.wantRan(t, 1, 1)
	// The same words meant twice are not lost to the platform's own replay:
	// they wait and go out as a turn of their own.
	if v := s.send(t, 1, 202, say("k2", "second")); v.Queued == nil {
		t.Fatalf("meant again = %+v", v)
	}
	p.finish()
	s.engine.Wait()
	p.wantRan(t, 2, 1)
	if prompts, _ := p.ran(); prompts[1] != "second" {
		t.Fatalf("turns = %q", prompts)
	}
}

// An acceptance that arrives after the reply was stored is stored after it: the
// history is in the order things became known. While it is open the message
// shows as unconfirmed, and canceling it then does not undo the acceptance.
func TestChatSteer_LateAcceptance(t *testing.T) {
	for _, cancel := range []bool{false, true} {
		t.Run(fmt.Sprintf("cancel=%v", cancel), func(t *testing.T) {
			s, p, _ := newSendTest(t)
			p.held, p.steer, p.late = true, "apply", make(chan struct{})
			s.send(t, 1, 202, say("k0", "first"))
			done := make(chan *httptest.ResponseRecorder)
			go func() {
				rec := httptest.NewRecorder()
				s.ServeHTTP(rec, authedRequest(http.MethodPost, "/api/chat/messages", []byte(`{"client_key":"k1","content":"second"}`), 1))
				done <- rec
			}()
			for _, steered := p.ran(); len(steered) == 0; _, steered = p.ran() {
				time.Sleep(time.Millisecond)
			}
			p.finish()
			s.engine.Wait()
			q := getChat(t, s, 1).Queued
			if q == nil || q.Content != "second" {
				t.Fatalf("open = %+v", q)
			}
			if cancel {
				if rec := chatDo(t, s, http.MethodDelete, "/api/chat/queue?id="+q.ID, nil, 1); rec.Code != http.StatusNoContent {
					t.Fatalf("cancel = %d", rec.Code)
				}
			}
			close(p.late)
			if rec := <-done; !strings.Contains(rec.Body.String(), `"state":"sent"`) {
				t.Fatalf("answer = %d %s", rec.Code, rec.Body)
			}
			if got := s.history(t, 1); got != "user:first|assistant:re: first|user:second|" {
				t.Fatalf("history = %q", got)
			}
			if q := getChat(t, s, 1).Queued; q != nil {
				t.Fatalf("still waiting: %+v", q)
			}
			s.engine.Wait()
			p.wantRan(t, 1, 1)
		})
	}
}

// A refusal is certain, so the message waits and runs once after the turn.
func TestChatSteer_RefusalIsQueuedOnce(t *testing.T) {
	s, p, _ := newSendTest(t)
	p.held = true
	s.send(t, 1, 202, say("k0", "first"))
	v := s.send(t, 1, 202, say("k1", "second"))
	if v.Queued == nil || v.Queued.State != "" || v.state() != chat.SendQueued {
		t.Fatalf("refused = %+v", v)
	}
	if again := s.send(t, 1, 202, say("k1", "second")); again.Queued == nil || again.Queued.ID != v.Queued.ID {
		t.Fatalf("repeat = %+v", again)
	}
	s.send(t, 1, 409, say("k2", "third"))
	p.finish()
	s.engine.Wait()
	if v := s.send(t, 1, 202, say("k1", "second")); v.Message == nil || v.state() != chat.SendSent {
		t.Fatalf("after it ran = %+v", v)
	}
	// The one turned away for the full queue was never sent.
	if v := s.send(t, 1, 202, say("k2", "third")); v.Message == nil {
		t.Fatalf("third = %+v", v)
	}
	s.engine.Wait()
	p.wantRan(t, 3, 0)
	if got := s.history(t, 1); got != "user:first|assistant:re: first|user:second|assistant:re: second|user:third|assistant:re: third|" {
		t.Fatalf("history = %q", got)
	}
}

func TestChatSendKey_CanceledIsNotSentAgain(t *testing.T) {
	s, p, _ := newSendTest(t)
	p.held = true
	s.send(t, 1, 202, say("k0", "first"))
	v := s.send(t, 1, 202, say("k1", "second"))
	for _, tc := range []struct {
		user int64
		want int
	}{{2, 404}, {1, 204}, {1, 404}} {
		if rec := chatDo(t, s, http.MethodDelete, "/api/chat/queue?id="+v.Queued.ID, nil, tc.user); rec.Code != tc.want {
			t.Fatalf("cancel by %d = %d, want %d", tc.user, rec.Code, tc.want)
		}
	}
	p.finish()
	s.engine.Wait()
	if v := s.send(t, 1, 202, say("k1", "second")); v.state() != chat.SendCanceled {
		t.Fatalf("repeat = %+v", v)
	}
	p.wantRan(t, 1, 0)
}

// An app that sends no key gets the answers it always got.
func TestChatSend_WithoutAKey(t *testing.T) {
	s, p, _ := newSendTest(t)
	p.held = true
	for i, field := range []string{"message", "queued"} {
		rec := chatDo(t, s, http.MethodPost, "/api/chat/messages", map[string]any{"content": "same"}, 1)
		var got map[string]json.RawMessage
		if err := json.Unmarshal(rec.Body.Bytes(), &got); err != nil || rec.Code != 202 || len(got) != 1 || got[field] == nil {
			t.Fatalf("send %d = %d %s", i, rec.Code, rec.Body)
		}
	}
	p.finish()
	s.engine.Wait()
	p.wantRan(t, 2, 0)
	var n int
	if err := s.conn.QueryRow(`SELECT COUNT(*) FROM chat_send_keys`).Scan(&n); err != nil || n != 0 {
		t.Fatalf("keys = %d, %v", n, err)
	}
}
