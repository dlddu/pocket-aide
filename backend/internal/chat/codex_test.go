package chat_test

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/dlddu/pocket-aide/backend/internal/chat"
	"github.com/dlddu/pocket-aide/backend/internal/db"
)

// fakePlatform is session-platform as the engine sees it: codex sessions
// whose transcript frames each turn with the platform's marker lines.
type fakePlatform struct {
	mu        sync.Mutex
	sessions  map[string]*fakeSession
	created   int
	hold      chan struct{} // when set, replies wait for it
	refreshed int
	refresh   int // status for plugin refresh; 0 = 200
	// createFails makes a create answer 504 after making the session, as a
	// gateway timing out on a slow create does.
	createFails bool
	// onCreate runs once a create has made its session and before it answers.
	onCreate    func()
	writeStatus int // forced status for writes; 0 = normal
	// uploaded is every attachment this platform stored, by digest, so a test
	// can compare byte counts and hashes with what it sent.
	uploaded     map[string][]byte
	uploadPaths  []string
	uploadStatus int // forced status for uploads; 0 = 200
	// writeAttachments is the attachments list of each write, in order, so a
	// test can check the digests a message named.
	writeAttachments [][]string
	// steerApplies makes /sessions/{id}/steer take the message into the
	// running turn. Off by default: a platform that refuses is the case the
	// queue tests exercise.
	steerApplies bool
	// steerStatus is the refusal status; 0 = 409.
	steerStatus int
	// steered is every mid-turn message the platform was handed, in order.
	steered []string
	// endStatus is the status= field of a turn's end marker. The platform
	// writes ok · timeout · canceled · error there (session-platform
	// claudeTurnStatus); newFakePlatform starts at ok.
	endStatus string
	// noEndStatus writes the end marker with no status= at all, as a platform
	// older than the field did — and as old stored history was framed.
	noEndStatus bool
	// silentReply makes a turn end without having written any output.
	silentReply bool
	// receipts makes a write answer with the receipt and turn number the
	// platform gives (session-platform AC-N11). Off, it answers as a platform
	// that predates them.
	receipts bool
	// keys is the turns written under a turnKey, as the platform keeps them
	// (session-platform AC-C3). noKeys is an image that predates them.
	keys   map[string]*fakeKey
	noKeys bool
	// loseWrites is how many of the next writes lose their answer: after the
	// platform took them, or with dropWrites before it did.
	loseWrites, dropWrites int
	// writes counts the turns writes made; asks the reads that named a key.
	writes, asks int
	// failAsks is how many of the next reads naming a key answer 500.
	// skipAsks is how many are answered before that.
	failAsks, skipAsks int
	// epoch is the agent's run.
	epoch string
	// beforeWrite runs with the lock held before a write opens its turn.
	beforeWrite func(s *fakeSession)
	// tasks, when set, are the work records a session lists.
	tasks []string
	// answer, when set, is what a turn replies to its prompt.
	answer func(prompt string) string
	// readsOK, when > 0, is how many reads answer 200 before every later one
	// answers 500 — a follow that loses the transcript part way through.
	readsOK int
	reads   int
	// failReads, when > 0, is how many of the next reads answer 500 before
	// reads succeed again — a platform that is briefly unreadable.
	failReads int
	// boundedReads counts the transcript reads whose context carried a
	// deadline, and firstBound is how far out the first of them was. This is
	// where an overall limit on receiving a reply shows up: the follow does
	// nothing but read, so a limit on the follow is a deadline on its reads.
	boundedReads int
	firstBound   time.Duration
	// snapshotStatus is the status an archive request answers; 0 = 200. Its
	// body is snapshotBody, which the 503 cases need — the platform tells
	// "archiving is off" and "no login slots left" apart by body alone.
	snapshotStatus int
	snapshotBody   string
	// snapshots is every session the engine asked to archive, in order, so a
	// test can show whose session an archive reached.
	snapshots []string
	// snapshotHold, when set, makes an archive wait for it before answering.
	snapshotHold chan struct{}
	// getStatus is the status a session record read answers; 0 = 200. gets is
	// every session whose record was read.
	getStatus int
	gets      []string
	// stateReads counts GET /sessions/{id}, the passive look at a session.
	stateReads int
}

type fakeSession struct {
	name, workload string
	// listed is the type name the platform lists the session under when that
	// is not the one its create named; empty = workload.
	listed     string
	plugins    []string
	createdAt  string
	transcript []byte
	turns      int
	prompts    []string
	// state is what GET /sessions/{id} reports; empty reads as active.
	state string
	// archived is the platform's own state after a snapshot. There is no
	// in-between: the record reads snapshot or it does not.
	archived bool
}

func newFakePlatform() *fakePlatform {
	return &fakePlatform{sessions: map[string]*fakeSession{}, endStatus: "ok"}
}

// endMarker is how this platform closes a turn: with the status it was told to
// report, or — for noEndStatus — the way a platform with no status field did.
func (f *fakePlatform) endMarker(seq int) string {
	if f.noEndStatus {
		return marker("end", seq, " at=x")
	}
	return marker("end", seq, " status="+f.endStatus+" at=x")
}

type fakeKey struct {
	seq           int
	state, digest string
}

func marker(kind string, seq int, extra string) string {
	return fmt.Sprintf("\x1esession-platform %s seq=%d%s\n", kind, seq, extra)
}

// Upload is the platform's attachment endpoint (session-platform AC-J5): it
// stores what it is given and answers with the digest of those bytes, so a test
// can check the backend uploaded the photo it meant to and nothing else.
func (f *fakePlatform) Upload(ctx context.Context, path string, body io.Reader) (int, []byte, error) {
	raw, err := io.ReadAll(body)
	if err != nil {
		return 0, nil, err
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.uploadStatus != 0 {
		return f.uploadStatus, []byte(`{"error":"refused"}`), nil
	}
	sum := sha256.Sum256(raw)
	digest := hex.EncodeToString(sum[:])
	if f.uploaded == nil {
		f.uploaded = map[string][]byte{}
	}
	// Content-addressed, as the real pod is: the same bytes twice is one file.
	f.uploaded[digest] = raw
	f.uploadPaths = append(f.uploadPaths, path)
	return 200, []byte(fmt.Sprintf(`{"attachment":{"digest":%q,"bytes":%d,"kind":"png","stored":true}}`, digest, len(raw))), nil
}

func (f *fakePlatform) Do(ctx context.Context, method, path string, body []byte) (int, []byte, error) {
	if err := ctx.Err(); err != nil {
		return 0, nil, err
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	parts := strings.Split(strings.TrimPrefix(path, "/sessions"), "/")
	switch {
	case method == http.MethodPost && path == "/sessions":
		var req struct {
			Name         string   `json:"name"`
			WorkloadType string   `json:"workloadType"`
			Plugins      []string `json:"plugins"`
		}
		_ = json.Unmarshal(body, &req)
		f.created++
		id := fmt.Sprintf("cx%d", f.created)
		f.sessions[id] = &fakeSession{name: req.Name, workload: req.WorkloadType, listed: "codex-manager", plugins: req.Plugins, createdAt: fmt.Sprintf("2026-11-06T00:00:%02dZ", f.created)}
		if f.onCreate != nil {
			f.onCreate()
			if err := ctx.Err(); err != nil {
				return 0, nil, err
			}
		}
		if f.createFails {
			return http.StatusGatewayTimeout, nil, nil
		}
		raw, _ := json.Marshal(map[string]string{"id": id})
		return http.StatusCreated, raw, nil
	case method == http.MethodGet && path == "/sessions":
		var list []map[string]string
		for id, s := range f.sessions {
			workload := s.workload
			if s.listed != "" {
				workload = s.listed
			}
			list = append(list, map[string]string{"id": id, "name": s.name, "workloadType": workload, "createdAt": s.createdAt})
		}
		raw, _ := json.Marshal(map[string]any{"sessions": list})
		return http.StatusOK, raw, nil
	case method == http.MethodGet && len(parts) == 2 && parts[1] != "":
		s, ok := f.sessions[parts[1]]
		if !ok {
			return http.StatusNotFound, nil, nil
		}
		f.stateReads++
		f.gets = append(f.gets, parts[1])
		if f.getStatus != 0 {
			return f.getStatus, nil, nil
		}
		state := s.state
		if state == "" {
			state = "active"
		}
		out := map[string]any{
			"id": parts[1], "name": s.name, "workloadType": s.workload,
			"createdAt": s.createdAt, "state": state,
		}
		// An archive taken through this fake is what the record reports, and it
		// carries the checkpoint the chat tab shows (PRD-11 AC5).
		if s.archived {
			out["state"] = "snapshot"
			out["checkpoint"] = map[string]any{"createdAt": "2026-11-28T06:00:00Z", "sizeBytes": 2048}
		}
		raw, _ := json.Marshal(out)
		return http.StatusOK, raw, nil
	case len(parts) == 3 && parts[2] == "steer":
		if _, ok := f.sessions[parts[1]]; !ok {
			return http.StatusNotFound, nil, nil
		}
		var req map[string]string
		_ = json.Unmarshal(body, &req)
		f.steered = append(f.steered, req["text"])
		if f.steerApplies {
			return http.StatusOK, []byte(`{"status":"applied","turnId":"t1"}`), nil
		}
		status := f.steerStatus
		if status == 0 {
			status = http.StatusConflict
		}
		return status, []byte(`{"status":"rejected","reason":"expectedTurnId does not match the active turn"}`), nil
	case len(parts) == 3 && parts[2] == "write":
		s, ok := f.sessions[parts[1]]
		if !ok {
			return http.StatusNotFound, nil, nil
		}
		if f.writeStatus != 0 {
			return f.writeStatus, nil, nil
		}
		var req map[string]string
		_ = json.Unmarshal(body, &req)
		// The attachments key is a list, so it is read separately from the
		// string map the payload comes out of.
		var withAttachments struct {
			Attachments []string `json:"attachments"`
		}
		_ = json.Unmarshal(body, &withAttachments)
		if f.dropWrites > 0 {
			f.dropWrites--
			return 0, nil, errors.New("connection reset")
		}
		key := ""
		var keyed struct {
			TurnKey     string   `json:"turnKey"`
			Attachments []string `json:"attachments"`
		}
		_ = json.Unmarshal(body, &keyed)
		if !f.noKeys {
			key = keyed.TurnKey
		}
		digest := req["payload"] + strings.Join(keyed.Attachments, "|")
		if k := f.keys[key]; k != nil && k.state != "not_started" {
			if k.digest != digest {
				return http.StatusBadRequest, []byte(`{"error":"this turnKey already names a turn with a different prompt"}`), nil
			}
			return http.StatusOK, []byte(fmt.Sprintf(`{"ticket":"run-%d","accepted_seq":%d,"turn_key":%q,"replayed":true}`, k.seq, k.seq, key)), nil
		}
		if f.beforeWrite != nil {
			f.beforeWrite(s)
		}
		s.turns++
		seq := s.turns
		s.prompts = append(s.prompts, req["payload"])
		f.writes++
		if key != "" {
			if f.keys == nil {
				f.keys = map[string]*fakeKey{}
			}
			f.keys[key] = &fakeKey{seq: seq, state: "running", digest: digest}
		}
		f.writeAttachments = append(f.writeAttachments, withAttachments.Attachments)
		s.transcript = append(s.transcript, marker("input", seq, " at=x")+req["payload"]+"\n"+marker("output", seq, "")...)
		reply := func() {
			f.mu.Lock()
			defer f.mu.Unlock()
			out := "re: " + req["payload"] + "\n"
			if f.answer != nil {
				out = f.answer(req["payload"])
			}
			if f.silentReply {
				out = ""
			}
			s.transcript = append(s.transcript, out+f.endMarker(seq)...)
		}
		if f.hold != nil {
			hold := f.hold
			go func() { <-hold; reply() }()
		} else {
			go reply()
		}
		if f.loseWrites > 0 {
			f.loseWrites--
			return 0, nil, errors.New("connection reset")
		}
		if f.receipts {
			return http.StatusOK, []byte(fmt.Sprintf(`{"ticket":"run-%d","accepted_seq":%d}`, seq, seq)), nil
		}
		return http.StatusOK, []byte(`{}`), nil
	case len(parts) == 3 && parts[2] == "read":
		s, ok := f.sessions[parts[1]]
		if !ok {
			return http.StatusNotFound, nil, nil
		}
		f.reads++
		if deadline, ok := ctx.Deadline(); ok {
			if f.boundedReads == 0 {
				f.firstBound = time.Until(deadline)
			}
			f.boundedReads++
		}
		if f.readsOK > 0 && f.reads > f.readsOK {
			return http.StatusInternalServerError, nil, nil
		}
		if f.failReads > 0 {
			f.failReads--
			return http.StatusInternalServerError, nil, nil
		}
		var req struct {
			Offset  int64  `json:"offset"`
			TurnKey string `json:"turnKey"`
		}
		_ = json.Unmarshal(body, &req)
		if req.Offset > int64(len(s.transcript)) {
			req.Offset = int64(len(s.transcript))
		}
		raw, _ := json.Marshal(map[string]any{"payload": string(s.transcript[req.Offset:]), "nextOffset": len(s.transcript)})
		if req.TurnKey != "" {
			f.asks++
			if f.skipAsks > 0 {
				f.skipAsks--
			} else if f.failAsks > 0 {
				f.failAsks--
				return http.StatusInternalServerError, nil, nil
			}
			if !f.noKeys {
				turn := map[string]any{"turn_key": req.TurnKey, "state": "absent", "ticket": "", "seq": 0, "epoch": "e1" + f.epoch}
				if k := f.keys[req.TurnKey]; k != nil {
					turn["state"], turn["ticket"], turn["seq"] = k.state, fmt.Sprintf("run-%d", k.seq), k.seq
				}
				raw, _ = json.Marshal(map[string]any{"payload": "", "nextOffset": len(s.transcript), "turn": turn})
			}
		}
		return http.StatusOK, raw, nil
	case method == http.MethodPost && len(parts) == 3 && parts[2] == "snapshot":
		s, ok := f.sessions[parts[1]]
		if !ok {
			return http.StatusNotFound, nil, nil
		}
		f.snapshots = append(f.snapshots, parts[1])
		// Held with the lock dropped, so a test can look at the engine while
		// the archive is still in flight — which is the only moment the hold
		// it took is observable.
		if f.snapshotHold != nil {
			hold := f.snapshotHold
			f.mu.Unlock()
			<-hold
			f.mu.Lock()
		}
		if f.snapshotStatus != 0 {
			return f.snapshotStatus, []byte(f.snapshotBody), nil
		}
		s.archived = true
		return http.StatusOK, []byte(`{}`), nil
	case len(parts) == 4 && parts[2] == "work" && strings.HasPrefix(parts[3], "tasks") && f.tasks != nil:
		rows := []map[string]any{}
		for _, id := range f.tasks {
			rows = append(rows, map[string]any{"task": map[string]any{"id": id, "title": id, "status": "running"}})
		}
		raw, _ := json.Marshal(map[string]any{"tasks": rows})
		return http.StatusOK, raw, nil
	case len(parts) == 4 && parts[2] == "plugins" && parts[3] == "refresh":
		if _, ok := f.sessions[parts[1]]; !ok {
			return http.StatusNotFound, nil, nil
		}
		f.refreshed++
		if f.refresh != 0 {
			return f.refresh, nil, nil
		}
		return http.StatusOK, []byte(`{"state":"ready","revision":"abc","added":["p--new"],"updated":[],"removed":[]}`), nil
	}
	return http.StatusTeapot, nil, nil
}

func (f *fakePlatform) session(id string) *fakeSession {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.sessions[id]
}

// archiveCalls is the sessions asked to archive so far, copied under the lock
// so a test can watch it while an archive is in flight.
func (f *fakePlatform) archiveCalls() []string {
	f.mu.Lock()
	defer f.mu.Unlock()
	return append([]string(nil), f.snapshots...)
}

// readCount is how many transcript reads happened. An archive must add none:
// the platform's read restores a session that was just archived (PRD-11
// 「출력 전송 방식」).
func (f *fakePlatform) readCount() int {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.reads
}

func newEngine(t *testing.T) (*chat.Store, *chat.Engine, *fakePlatform) {
	t.Helper()
	conn, err := db.Open(filepath.Join(t.TempDir(), "chat.db"))
	if err != nil {
		t.Fatalf("db open: %v", err)
	}
	t.Cleanup(func() { _ = conn.Close() })
	if _, err := conn.Exec(`INSERT INTO users (id, oidc_sub) VALUES (1, 'u1'), (2, 'u2')`); err != nil {
		t.Fatalf("seed users: %v", err)
	}
	store := chat.New(conn)
	platform := newFakePlatform()
	// A follow rides out an unreadable platform for ten minutes in production;
	// the tests that make the platform fail for good want it to give up fast.
	engine := chat.NewEngine(store, platform, nil).WithPoll(5 * time.Millisecond).WithFollowOutage(50 * time.Millisecond)
	t.Cleanup(engine.Wait)
	return store, engine, platform
}

func messages(t *testing.T, store *chat.Store, userID int64) []chat.Message {
	t.Helper()
	conv, err := store.Conversation(context.Background(), userID)
	if err != nil {
		t.Fatal(err)
	}
	page, err := store.LatestMessages(context.Background(), userID, conv.ID, 0)
	if err != nil {
		t.Fatal(err)
	}
	return page.Messages
}

func transcriptOf(msgs []chat.Message) string {
	var b strings.Builder
	for _, m := range msgs {
		b.WriteString(string(m.Role) + ":" + m.Content + "|")
	}
	return b.String()
}

// PRD-1 AC1·AC4: the first message opens the user's codex session; every
// reply is read out of that one session's transcript, turn by turn.
func TestEngine_OneCodexSessionPerUser(t *testing.T) {
	store, engine, platform := newEngine(t)
	ctx := context.Background()

	if _, err := engine.Send(ctx, 1, "hello"); err != nil {
		t.Fatal(err)
	}
	engine.Wait()
	if _, err := engine.Send(ctx, 1, "again"); err != nil {
		t.Fatal(err)
	}
	engine.Wait()

	if got, want := transcriptOf(messages(t, store, 1)), "user:hello|assistant:re: hello|user:again|assistant:re: again|"; got != want {
		t.Fatalf("history = %q, want %q", got, want)
	}
	s := platform.session("cx1")
	if platform.created != 1 || s.workload != "codex-chat" || s.name != "pocket-aide-chat-1" || len(s.prompts) != 2 {
		t.Fatalf("platform = created %d, session %+v", platform.created, s)
	}
	// The platform installs only the plugins the create names (session-platform
	// AC-A5): the chat's skills come from naming codex-session here.
	if len(s.plugins) != 1 || s.plugins[0] != "codex-session" {
		t.Fatalf("create plugins = %v, want [codex-session]", s.plugins)
	}
	if engine.Pending(1) != nil {
		t.Error("nothing should be pending after the turns ended")
	}

	// Another user gets a session of their own.
	if _, err := engine.Send(ctx, 2, "hi"); err != nil {
		t.Fatal(err)
	}
	engine.Wait()
	if platform.created != 2 || len(messages(t, store, 1)) != 4 {
		t.Fatalf("users must not share a session: created %d", platform.created)
	}
}

func TestEngine_OneTurnAtATimeAndPendingReply(t *testing.T) {
	store, engine, platform := newEngine(t)
	platform.hold = make(chan struct{})
	ctx := context.Background()
	if _, err := engine.Send(ctx, 1, "slow"); err != nil {
		t.Fatal(err)
	}
	if engine.Pending(1) == nil {
		t.Fatal("a sent message must leave a pending reply")
	}
	if _, err := engine.Send(ctx, 1, "second"); !errors.Is(err, chat.ErrBusy) {
		t.Fatalf("second send = %v, want ErrBusy", err)
	}
	if _, err := engine.RefreshPlugins(ctx, 1); !errors.Is(err, chat.ErrBusy) {
		t.Fatalf("refresh during a reply = %v, want ErrBusy", err)
	}
	close(platform.hold)
	engine.Wait()
	if got := transcriptOf(messages(t, store, 1)); got != "user:slow|assistant:re: slow|" {
		t.Fatalf("history = %q", got)
	}
}

// PRD-1 AC1 (2026-11-09 개정): a message that arrives while a reply is in
// progress waits instead of failing, and is sent right after that reply
// ends. Only one waits at a time.
func TestEngine_QueuesAMessageSentWhileBusyAndDrainsItAfter(t *testing.T) {
	store, engine, platform := newEngine(t)
	platform.hold = make(chan struct{})
	ctx := context.Background()
	if _, err := engine.Send(ctx, 1, "slow"); err != nil {
		t.Fatal(err)
	}

	msg, queued, err := engine.Queue(ctx, 1, "second")
	if err != nil || queued == nil || queued.Content != "second" || msg.ID != 0 {
		t.Fatalf("queue while busy = msg %+v, queued %+v, err %v", msg, queued, err)
	}
	if _, _, err := engine.Queue(ctx, 1, "third"); !errors.Is(err, chat.ErrQueueFull) {
		t.Fatalf("queue behind an already-queued message = %v, want ErrQueueFull", err)
	}

	close(platform.hold)
	engine.Wait()

	want := "user:slow|assistant:re: slow|user:second|assistant:re: second|"
	if got := transcriptOf(messages(t, store, 1)); got != want {
		t.Fatalf("history = %q, want %q", got, want)
	}
	s := platform.session("cx1")
	if len(s.prompts) != 2 || s.prompts[1] != "second" {
		t.Fatalf("prompts = %v, want the dequeued message sent after the first turn", s.prompts)
	}
	if engine.Pending(1) != nil {
		t.Error("nothing should be pending once the dequeued turn also ended")
	}
}

// A queued message cancelled before its turn starts is never sent.
func TestEngine_CancelsAQueuedMessage(t *testing.T) {
	store, engine, platform := newEngine(t)
	platform.hold = make(chan struct{})
	ctx := context.Background()
	if _, err := engine.Send(ctx, 1, "slow"); err != nil {
		t.Fatal(err)
	}
	_, queued, err := engine.Queue(ctx, 1, "second")
	if err != nil {
		t.Fatal(err)
	}

	if err := engine.CancelQueued(ctx, 1, queued.ID); err != nil {
		t.Fatalf("cancel a queued message = %v", err)
	}
	if err := engine.CancelQueued(ctx, 1, queued.ID); !errors.Is(err, chat.ErrNoQueuedMessage) {
		t.Fatalf("cancel again = %v, want ErrNoQueuedMessage", err)
	}

	close(platform.hold)
	engine.Wait()

	if got := transcriptOf(messages(t, store, 1)); got != "user:slow|assistant:re: slow|" {
		t.Fatalf("a cancelled message must never be sent: history = %q", got)
	}
}

func TestEngine_CancelQueuedWithNothingQueued(t *testing.T) {
	_, engine, _ := newEngine(t)
	ctx := context.Background()
	if err := engine.CancelQueued(ctx, 1, "whatever"); !errors.Is(err, chat.ErrNoQueuedMessage) {
		t.Fatalf("cancel with nothing queued = %v, want ErrNoQueuedMessage", err)
	}
}

// A platform session that disappeared is replaced by a new one.
func TestEngine_RecreatesAMissingSession(t *testing.T) {
	store, engine, platform := newEngine(t)
	ctx := context.Background()
	if _, err := engine.Send(ctx, 1, "one"); err != nil {
		t.Fatal(err)
	}
	engine.Wait()
	platform.mu.Lock()
	delete(platform.sessions, "cx1")
	platform.mu.Unlock()
	if _, err := engine.Send(ctx, 1, "two"); err != nil {
		t.Fatal(err)
	}
	engine.Wait()
	if platform.created != 2 {
		t.Fatalf("created = %d, want a new session", platform.created)
	}
	if got := transcriptOf(messages(t, store, 1)); !strings.HasSuffix(got, "user:two|assistant:re: two|") {
		t.Fatalf("history = %q", got)
	}
}

// After a restart mid-reply the engine no longer follows that turn. The next
// send saves the finished reply first; if the turn is still running it is
// picked up again and the new message waits.
func TestEngine_CatchesUpATurnItLostTrackOf(t *testing.T) {
	store, engine, platform := newEngine(t)
	ctx := context.Background()
	if _, err := engine.Send(ctx, 1, "first"); err != nil {
		t.Fatal(err)
	}
	engine.Wait()

	// A prompt the engine never followed: as if the server restarted.
	platform.hold = make(chan struct{})
	if status, _, _ := platform.Do(ctx, http.MethodPost, "/sessions/cx1/write", []byte(`{"payload":"lost"}`)); status != http.StatusOK {
		t.Fatal(status)
	}
	restarted := chat.NewEngine(store, platform, nil).WithPoll(5 * time.Millisecond)
	if _, err := restarted.Send(ctx, 1, "next"); !errors.Is(err, chat.ErrBusy) {
		t.Fatalf("send while the lost turn runs = %v, want ErrBusy", err)
	}
	close(platform.hold)
	restarted.Wait()
	platform.hold = nil
	if _, err := restarted.Send(ctx, 1, "next"); err != nil {
		t.Fatal(err)
	}
	restarted.Wait()
	want := "user:first|assistant:re: first|assistant:re: lost|user:next|assistant:re: next|"
	if got := transcriptOf(messages(t, store, 1)); got != want {
		t.Fatalf("history = %q, want %q", got, want)
	}
}

func TestEngine_RefreshPlugins(t *testing.T) {
	_, engine, platform := newEngine(t)
	ctx := context.Background()
	if _, err := engine.RefreshPlugins(ctx, 1); !errors.Is(err, chat.ErrNoConversation) {
		t.Fatalf("refresh before any message = %v", err)
	}
	if _, err := engine.Send(ctx, 1, "hello"); err != nil {
		t.Fatal(err)
	}
	engine.Wait()
	got, err := engine.RefreshPlugins(ctx, 1)
	if err != nil || got.State != "ready" || got.Added[0] != "p--new" {
		t.Fatalf("refresh = %+v, %v", got, err)
	}
	platform.refresh = http.StatusConflict
	if _, err := engine.RefreshPlugins(ctx, 1); !errors.Is(err, chat.ErrBusy) {
		t.Fatalf("refresh the platform refused = %v", err)
	}
	platform.refresh = http.StatusBadGateway
	var pe *chat.PlatformError
	if _, err := engine.RefreshPlugins(ctx, 1); !errors.As(err, &pe) || pe.Status != http.StatusBadGateway {
		t.Fatalf("failed refresh = %v", err)
	}
}

// A create the gateway cut off still made the session; the engine adopts it
// instead of creating another, and a send the platform refused stores nothing.
func TestEngine_AdoptsASessionWhoseCreateTimedOut(t *testing.T) {
	store, engine, platform := newEngine(t)
	ctx := context.Background()
	platform.createFails = true
	if _, err := engine.Send(ctx, 1, "hello"); err != nil {
		t.Fatalf("send with a timed-out create = %v", err)
	}
	engine.Wait()
	if platform.created != 1 {
		t.Fatalf("created = %d, want the timed-out session adopted", platform.created)
	}
	if got := transcriptOf(messages(t, store, 1)); got != "user:hello|assistant:re: hello|" {
		t.Fatalf("history = %q", got)
	}

	platform.writeStatus = http.StatusInternalServerError
	if _, err := engine.Send(ctx, 1, "refused"); err == nil {
		t.Fatal("a refused write must fail the send")
	}
	if got := len(messages(t, store, 1)); got != 2 {
		t.Fatalf("a refused send left %d messages, want 2", got)
	}
}

// A user who leaves the screen during a slow create cancels the request, and
// the platform makes the session all the same. It has to be the conversation's
// from then on: unrecorded, it holds the one login slot and every later send
// is refused for want of one.
func TestEngine_KeepsTheSessionOfACreateTheUserLeft(t *testing.T) {
	store, engine, platform := newEngine(t)
	ctx, leave := context.WithCancel(context.Background())
	defer leave()
	platform.onCreate = leave
	if _, err := engine.Send(ctx, 1, "left"); !errors.Is(err, context.Canceled) {
		t.Fatalf("send the user left = %v, want context.Canceled", err)
	}
	platform.onCreate = nil
	if _, err := engine.Send(context.Background(), 1, "back"); err != nil {
		t.Fatal(err)
	}
	engine.Wait()
	if platform.created != 1 {
		t.Fatalf("created = %d, want the first session used", platform.created)
	}
	if got := transcriptOf(messages(t, store, 1)); got != "user:back|assistant:re: back|" {
		t.Fatalf("history = %q", got)
	}
}

// An orphan from an earlier failed create is adopted read from its end, so
// nothing already in it is taken for the new reply. The platform lists it as
// codex-manager, or under one of the type's two earlier names.
func TestEngine_AdoptsAnOrphanFromItsEnd(t *testing.T) {
	for _, workload := range []string{"codex-manager", "codex-chat", "codex"} {
		t.Run(workload, func(t *testing.T) {
			store, engine, platform := newEngine(t)
			ctx := context.Background()
			platform.mu.Lock()
			platform.sessions["old"] = &fakeSession{
				name: "pocket-aide-chat-1", workload: workload, createdAt: "2026-11-01T00:00:00Z",
				transcript: []byte(marker("input", 1, "") + "stale\n" + marker("output", 1, "") + "stale reply\n" + marker("end", 1, " status=ok")),
				turns:      1,
			}
			platform.mu.Unlock()
			if _, err := engine.Send(ctx, 1, "fresh"); err != nil {
				t.Fatal(err)
			}
			engine.Wait()
			if platform.created != 0 {
				t.Fatalf("created = %d, want the orphan adopted", platform.created)
			}
			if got := transcriptOf(messages(t, store, 1)); got != "user:fresh|assistant:re: fresh|" {
				t.Fatalf("history = %q", got)
			}
		})
	}
}

// convID is the user's one conversation, as the store knows it.
func convID(t *testing.T, store *chat.Store, userID int64) int64 {
	t.Helper()
	conv, err := store.Conversation(context.Background(), userID)
	if err != nil {
		t.Fatal(err)
	}
	return conv.ID
}

// restart is the engine a restarted server builds: the same store, none of
// the in-memory turn state.
func restart(t *testing.T, store *chat.Store, platform *fakePlatform) *chat.Engine {
	t.Helper()
	engine := chat.NewEngine(store, platform, nil).WithPoll(5 * time.Millisecond)
	t.Cleanup(engine.Wait)
	return engine
}

// A restart kills the turn that would have sent a waiting message, so the row
// is all that is left. The apps' poll resumes it, once (PRD-1 AC1 개정).
func TestEngine_ResumesAQueuedMessageAfterARestart(t *testing.T) {
	store, engine, platform := newEngine(t)
	ctx := context.Background()
	if _, err := engine.Send(ctx, 1, "first"); err != nil {
		t.Fatal(err)
	}
	engine.Wait()
	id := convID(t, store, 1)
	if _, err := store.SetQueued(ctx, 1, id, "q-1", "left over", 5); err != nil {
		t.Fatal(err)
	}

	resumed := restart(t, store, platform)
	resumed.ResumeQueued(ctx, 1, id)
	resumed.ResumeQueued(ctx, 1, id) // a second poll must not send it twice
	resumed.Wait()

	if got, want := transcriptOf(messages(t, store, 1)), "user:first|assistant:re: first|user:left over|assistant:re: left over|"; got != want {
		t.Fatalf("history = %q, want %q", got, want)
	}
	sent := 0
	for _, p := range platform.session("cx1").prompts {
		if p == "left over" {
			sent++
		}
	}
	if sent != 1 {
		t.Fatalf("the resumed message went out %d times, want exactly 1", sent)
	}
	queued, err := store.GetQueued(ctx, 1, id)
	if err != nil || queued != nil {
		t.Fatalf("queued after the resume = %v, %v, want none", queued, err)
	}
}

// Cancel names the message it means: one that arrives after its message went
// out is a 404, and the message that took its place stays queued.
func TestEngine_CancelWithAStaleIDLeavesTheNewerMessage(t *testing.T) {
	store, engine, platform := newEngine(t)
	platform.hold = make(chan struct{})
	ctx := context.Background()
	if _, err := engine.Send(ctx, 1, "slow"); err != nil {
		t.Fatal(err)
	}
	_, stale, err := engine.Queue(ctx, 1, "first queued")
	if err != nil {
		t.Fatal(err)
	}
	id := convID(t, store, 1)
	// The turn ended and took it, and the user queued another behind the next.
	if _, err := store.ClearQueued(ctx, 1, id, "q-old"); err != nil {
		t.Fatal(err)
	}
	if _, err := store.SetQueued(ctx, 1, id, "q-new", "second queued", 9); err != nil {
		t.Fatal(err)
	}

	if err := engine.CancelQueued(ctx, 1, stale.ID); !errors.Is(err, chat.ErrNoQueuedMessage) {
		t.Fatalf("cancel with a stale id = %v, want ErrNoQueuedMessage", err)
	}
	queued, err := store.GetQueued(ctx, 1, id)
	if err != nil {
		t.Fatal(err)
	}
	if queued == nil || queued.Content != "second queued" {
		t.Fatalf("queued = %v, want the newer message untouched", queued)
	}

	close(platform.hold)
}

// A dispatch the platform refuses must not swallow the message: it goes back
// to waiting, and the retry hold keeps a refusing platform from being polled
// once per second.
func TestEngine_KeepsAQueuedMessageWhenTheDispatchFails(t *testing.T) {
	store, engine, platform := newEngine(t)
	ctx := context.Background()
	if _, err := engine.Send(ctx, 1, "first"); err != nil {
		t.Fatal(err)
	}
	engine.Wait()
	id := convID(t, store, 1)
	if _, err := store.SetQueued(ctx, 1, id, "q-2", "refused", 7); err != nil {
		t.Fatal(err)
	}
	platform.mu.Lock()
	platform.writeStatus = http.StatusInternalServerError
	platform.mu.Unlock()

	resumed := restart(t, store, platform)
	resumed.ResumeQueued(ctx, 1, id)
	resumed.Wait()

	queued, err := store.GetQueued(ctx, 1, id)
	if err != nil {
		t.Fatal(err)
	}
	if queued == nil || queued.Content != "refused" || queued.ID != "q-2" || queued.QueuedAt != 7 {
		t.Fatalf("queued after a refused dispatch = %v, want it still waiting as itself", queued)
	}
	if got := transcriptOf(messages(t, store, 1)); got != "user:first|assistant:re: first|" {
		t.Fatalf("a message that never reached the session must not be in the history: %q", got)
	}
	before := len(platform.session("cx1").prompts)
	resumed.ResumeQueued(ctx, 1, id) // inside the retry hold
	resumed.Wait()
	if got := len(platform.session("cx1").prompts); got != before {
		t.Fatalf("writes = %d, want no retry inside the hold (%d)", got, before)
	}
}

// One user's queue is not another's: a cancel or a resume for user 2 never
// touches user 1's waiting message.
func TestEngine_QueuedMessagesAreIsolatedPerUser(t *testing.T) {
	store, engine, platform := newEngine(t)
	ctx := context.Background()
	if _, err := engine.Send(ctx, 1, "one"); err != nil {
		t.Fatal(err)
	}
	if _, err := engine.Send(ctx, 2, "two"); err != nil {
		t.Fatal(err)
	}
	engine.Wait()
	one, two := convID(t, store, 1), convID(t, store, 2)
	if _, err := store.SetQueued(ctx, 1, one, "q-3", "mine", 11); err != nil {
		t.Fatal(err)
	}

	if err := engine.CancelQueued(ctx, 2, "q-3"); !errors.Is(err, chat.ErrNoQueuedMessage) {
		t.Fatalf("user 2 cancelling user 1's id = %v, want ErrNoQueuedMessage", err)
	}
	engine.ResumeQueued(ctx, 2, two)
	engine.Wait()

	queued, err := store.GetQueued(ctx, 1, one)
	if err != nil {
		t.Fatal(err)
	}
	if queued == nil || queued.Content != "mine" {
		t.Fatalf("user 1's queued message = %v, want it untouched", queued)
	}
	if got := transcriptOf(messages(t, store, 2)); got != "user:two|assistant:re: two|" {
		t.Fatalf("user 2's history = %q, want no trace of user 1's message", got)
	}
	_ = platform
}

// PRD-1 AC1 · session-platform AC-J9: a message sent while a reply is in
// progress goes into that reply when the platform takes it — it reads as a
// sent message, not as one still waiting.
func TestEngine_SteersIntoTheRunningTurn(t *testing.T) {
	store, engine, platform := newEngine(t)
	platform.hold = make(chan struct{})
	platform.steerApplies = true
	// A test that fails before the reply is released would otherwise deadlock
	// in the engine.Wait() cleanup.
	defer func() {
		if platform.hold != nil {
			close(platform.hold)
		}
	}()
	ctx := context.Background()
	if _, err := engine.Send(ctx, 1, "slow"); err != nil {
		t.Fatal(err)
	}

	msg, queued, err := engine.Queue(ctx, 1, "actually, the newer paper")
	if err != nil {
		t.Fatal(err)
	}
	if queued != nil {
		t.Fatalf("queued = %+v, want the running turn to have taken it", queued)
	}
	if msg.Content != "actually, the newer paper" {
		t.Fatalf("message = %+v, want the steered message", msg)
	}
	platform.mu.Lock()
	steered := append([]string(nil), platform.steered...)
	platform.mu.Unlock()
	if len(steered) != 1 || steered[0] != "actually, the newer paper" {
		t.Fatalf("platform was handed %q, want the message once", steered)
	}
	// Steering is not a write: the turn still ran the one prompt it started with.
	if s := platform.session("cx1"); len(s.prompts) != 1 || s.prompts[0] != "slow" {
		t.Fatalf("prompts = %v, want only the original prompt", s.prompts)
	}
	if queuedRow, err := store.GetQueued(ctx, 1, convID(t, store, 1)); err != nil || queuedRow != nil {
		t.Fatalf("queued row = %v, %v, want none", queuedRow, err)
	}

	close(platform.hold)
	platform.hold = nil
	engine.Wait()
	if got := transcriptOf(messages(t, store, 1)); got != "user:slow|user:actually, the newer paper|assistant:re: slow|" {
		t.Fatalf("history = %q, want the steered message in the turn it joined", got)
	}
}

// The turn may end between the busy check and the steer; the platform says so
// and the message falls back to the queue rather than being lost.
func TestEngine_FallsBackToTheQueueWhenSteeringIsRefused(t *testing.T) {
	store, engine, platform := newEngine(t)
	platform.hold = make(chan struct{})
	ctx := context.Background()
	if _, err := engine.Send(ctx, 1, "slow"); err != nil {
		t.Fatal(err)
	}

	msg, queued, err := engine.Queue(ctx, 1, "second")
	if err != nil {
		t.Fatal(err)
	}
	if queued == nil || queued.Content != "second" || queued.ID == "" {
		t.Fatalf("queued = %+v, want the refused message waiting with an id", queued)
	}
	if msg.Content != "" {
		t.Fatalf("message = %+v, want nothing sent", msg)
	}

	close(platform.hold)
	engine.Wait()
	// It went out as its own turn once the first one ended.
	if got := transcriptOf(messages(t, store, 1)); got != "user:slow|assistant:re: slow|user:second|assistant:re: second|" {
		t.Fatalf("history = %q", got)
	}
}

// A platform with no mid-turn path at all (an older control plane answering
// 404/422) must not swallow the message either.
func TestEngine_QueuesWhenThePlatformHasNoSteerPath(t *testing.T) {
	store, engine, platform := newEngine(t)
	platform.hold = make(chan struct{})
	platform.steerStatus = http.StatusUnprocessableEntity
	ctx := context.Background()
	if _, err := engine.Send(ctx, 1, "slow"); err != nil {
		t.Fatal(err)
	}
	_, queued, err := engine.Queue(ctx, 1, "second")
	if err != nil || queued == nil {
		t.Fatalf("queue = %+v, %v, want the message waiting", queued, err)
	}
	close(platform.hold)
	engine.Wait()
	if got := transcriptOf(messages(t, store, 1)); got != "user:slow|assistant:re: slow|user:second|assistant:re: second|" {
		t.Fatalf("history = %q", got)
	}
	_ = store
}

// The texts the engine stores for a turn that produced nothing. Repeated here
// rather than exported: a change to either one is a change to what the user
// reads, and this is the test that says so.
const (
	emptyReplyText  = "(응답이 비어 있습니다)"
	brokenReplyText = "응답을 끝까지 받지 못했습니다. 잠시 뒤 다시 시도해 주세요."
	// The paragraph an interrupted partial answer ends with, and how it joins
	// the text the turn did produce.
	interruptedNoteText = "중단됨"
	interruptedJoin     = "\n\n" + interruptedNoteText
)

// seedCodexSession gives user 1 a conversation already bound to a platform
// session whose transcript holds exactly transcript, unread from offset 0 —
// the state a reconnecting or restarted server finds. Its turn counter starts
// past the seeded seqs so a later prompt cannot reuse one of them.
func seedCodexSession(t *testing.T, store *chat.Store, platform *fakePlatform, transcript string) string {
	t.Helper()
	ctx := context.Background()
	conv, err := store.Conversation(ctx, 1)
	if err != nil {
		t.Fatal(err)
	}
	platform.mu.Lock()
	platform.created++
	id := fmt.Sprintf("cx%d", platform.created)
	platform.sessions[id] = &fakeSession{
		name:       "pocket-aide-chat-1",
		workload:   "codex-chat",
		createdAt:  "2026-11-06T00:00:01Z",
		transcript: []byte(transcript),
		turns:      9,
	}
	platform.mu.Unlock()
	if err := store.SetPlatform(ctx, 1, conv.ID, id, 0); err != nil {
		t.Fatal(err)
	}
	return id
}

func (f *fakePlatform) setReadsOK(n int) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.readsOK = n
}

func (f *fakePlatform) appendTranscript(id, text string) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.sessions[id].transcript = append(f.sessions[id].transcript, text...)
}

// readBound is how many transcript reads were given a deadline, and how far
// out the first one was — counted since the last forgetReads.
func (f *fakePlatform) readBound() (int, time.Duration) {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.boundedReads, f.firstBound
}

// forgetReads starts the read counters over, so a test that follows a second
// turn measures that turn and not the one before it. The counters belong to
// the fake, not to a turn: an earlier turn's reads would otherwise satisfy
// awaitReads on their own and readBound would answer for a turn that has not
// read anything yet.
func (f *fakePlatform) forgetReads() {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.reads, f.boundedReads, f.firstBound = 0, 0, 0
}

func lastReply(t *testing.T, msgs []chat.Message) chat.Message {
	t.Helper()
	for i := len(msgs) - 1; i >= 0; i-- {
		if msgs[i].Role == chat.RoleAssistant {
			return msgs[i]
		}
	}
	t.Fatal("no reply stored")
	return chat.Message{}
}

func countReplies(msgs []chat.Message, content string) int {
	n := 0
	for _, m := range msgs {
		if m.Role == chat.RoleAssistant && m.Content == content {
			n++
		}
	}
	return n
}

// A turn session-platform ends with a status other than ok is not an answer.
// Every byte it did produce is kept, and the note is appended as its own
// paragraph: the apps that predate Message.Interrupted draw content alone, so
// the user would otherwise read a cut-off turn as a whole answer.
func TestEngine_InterruptedTurnKeepsItsPartialAnswerAndSaysSo(t *testing.T) {
	for _, status := range []string{"error", "timeout", "canceled", "something-new"} {
		t.Run(status, func(t *testing.T) {
			store, engine, platform := newEngine(t)
			platform.endStatus = status
			if _, err := engine.Send(context.Background(), 1, "hi"); err != nil {
				t.Fatal(err)
			}
			engine.Wait()
			got := lastReply(t, messages(t, store, 1))
			if got.Content != "re: hi"+interruptedJoin {
				t.Fatalf("reply = %q, want the partial answer then the note", got.Content)
			}
			if !got.Interrupted {
				t.Fatalf("reply for a %q turn is not marked interrupted", status)
			}
		})
	}
}

// The mark is a paragraph of its own, and only a paragraph of its own counts
// as one already there. An answer whose prose happens to end in the word is
// ordinary text and still gets its own mark; a body already carrying the
// paragraph keeps exactly one.
func TestEngine_InterruptedNoteIsItsOwnLastParagraph(t *testing.T) {
	cases := []struct {
		name string
		body string // what the turn produced, before the engine judges it
		want string // the content stored for it
	}{{
		name: "prose ending in the word still gets its own paragraph",
		body: "다운로드가 중단됨",
		want: "다운로드가 중단됨" + interruptedJoin,
	}, {
		name: "the paragraph is not stacked a second time",
		body: "받은 만큼" + interruptedJoin,
		want: "받은 만큼" + interruptedJoin,
	}, {
		name: "a body that is only the paragraph stays one paragraph",
		body: interruptedNoteText,
		want: interruptedNoteText,
	}, {
		name: "a line break alone does not make it a paragraph",
		body: "받은 만큼\n" + interruptedNoteText,
		want: "받은 만큼\n" + interruptedNoteText + interruptedJoin,
	}}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			store, engine, platform := newEngine(t)
			seedCodexSession(t, store, platform,
				marker("input", 1, " at=x")+"one\n"+
					marker("output", 1, "")+tc.body+"\n"+
					marker("end", 1, " status=error at=x"))
			if _, err := engine.Send(context.Background(), 1, "next"); err != nil {
				t.Fatal(err)
			}
			engine.Wait()
			msgs := messages(t, store, 1)
			if n := countReplies(msgs, tc.want); n != 1 {
				t.Fatalf("stored %d replies equal to %q: %v", n, tc.want, transcriptOf(msgs))
			}
		})
	}
}

// An interrupted turn that wrote nothing must not borrow the text of a turn
// that finished empty — that text claims the session answered.
func TestEngine_EmptyFailedTurnIsNotPresentedAsAnAnswer(t *testing.T) {
	store, engine, platform := newEngine(t)
	platform.endStatus = "error"
	platform.silentReply = true
	if _, err := engine.Send(context.Background(), 1, "hi"); err != nil {
		t.Fatal(err)
	}
	engine.Wait()
	got := lastReply(t, messages(t, store, 1))
	if got.Content != brokenReplyText || !got.Interrupted {
		t.Fatalf("empty failed turn = %q interrupted=%v, want %q interrupted", got.Content, got.Interrupted, brokenReplyText)
	}
}

// A turn that ran to its end with no output is still a finished turn: it says
// the answer was empty and is not marked interrupted.
func TestEngine_EmptyFinishedTurnStaysAnEmptyAnswer(t *testing.T) {
	store, engine, platform := newEngine(t)
	platform.silentReply = true
	if _, err := engine.Send(context.Background(), 1, "hi"); err != nil {
		t.Fatal(err)
	}
	engine.Wait()
	got := lastReply(t, messages(t, store, 1))
	if got.Content != emptyReplyText || got.Interrupted {
		t.Fatalf("empty finished turn = %q interrupted=%v, want %q not interrupted", got.Content, got.Interrupted, emptyReplyText)
	}
}

// Turns framed by a platform that wrote no status= — and the history it left
// behind — ran to their end. Reading a missing status as an interruption would
// mark every one of those replies as broken.
func TestEngine_EndMarkerWithoutStatusIsAFinishedTurn(t *testing.T) {
	store, engine, platform := newEngine(t)
	platform.noEndStatus = true
	if _, err := engine.Send(context.Background(), 1, "hi"); err != nil {
		t.Fatal(err)
	}
	engine.Wait()
	got := lastReply(t, messages(t, store, 1))
	if got.Content != "re: hi" || got.Interrupted {
		t.Fatalf("legacy-marker turn = %q interrupted=%v", got.Content, got.Interrupted)
	}
}

// Turns read out of the transcript after the fact get the same judgement as
// the ones followed live: the status on each turn's own end marker decides.
func TestEngine_CatchUpJudgesEachTurnByItsOwnStatus(t *testing.T) {
	store, engine, platform := newEngine(t)
	seedCodexSession(t, store, platform,
		marker("input", 1, " at=x")+"one\n"+marker("output", 1, "")+"one answer\n"+
			marker("end", 1, " status=ok at=x")+
			marker("input", 2, " at=x")+"two\n"+marker("output", 2, "")+"two answer\n"+
			marker("end", 2, " status=timeout at=x"))
	if _, err := engine.Send(context.Background(), 1, "next"); err != nil {
		t.Fatal(err)
	}
	engine.Wait()
	msgs := messages(t, store, 1)
	var caught []chat.Message
	for _, m := range msgs {
		// Turn 2 timed out, so its text carries the note; turn 1's does not.
		if m.Role == chat.RoleAssistant && (m.Content == "one answer" || m.Content == "two answer"+interruptedJoin) {
			caught = append(caught, m)
		}
	}
	if len(caught) != 2 {
		t.Fatalf("caught-up replies = %v", transcriptOf(msgs))
	}
	if caught[0].Interrupted {
		t.Fatal("the ok turn was marked interrupted")
	}
	if !caught[1].Interrupted {
		t.Fatal("the timeout turn was not marked interrupted")
	}
}

// The status that decides a turn is the one on the end marker carrying the seq
// that turn's input marker opened. An end marker for another seq — a parent
// turn's, or one from a turn this follower never saw open — says nothing about
// this turn: it must neither close it early nor lend it its status.
func TestEngine_AnotherTurnsEndMarkerDoesNotCloseThisTurn(t *testing.T) {
	store, engine, platform := newEngine(t)
	seedCodexSession(t, store, platform,
		marker("input", 1, " at=x")+"one\n"+marker("output", 1, "")+"one "+
			marker("end", 9, " status=timeout at=x")+"answer\n"+
			marker("end", 1, " status=ok at=x"))
	if _, err := engine.Send(context.Background(), 1, "next"); err != nil {
		t.Fatal(err)
	}
	engine.Wait()
	msgs := messages(t, store, 1)
	var caught *chat.Message
	for i := range msgs {
		if msgs[i].Role == chat.RoleAssistant && msgs[i].Content != "re: next" {
			caught = &msgs[i]
			break
		}
	}
	if caught == nil {
		t.Fatalf("the seeded turn was not caught up: %v", transcriptOf(msgs))
	}
	// "one" alone would mean the foreign marker ended the turn where it sat.
	if caught.Content != "one answer" {
		t.Fatalf("reply = %q, want %q — a foreign end marker closed the turn early", caught.Content, "one answer")
	}
	if caught.Interrupted {
		t.Fatal("the turn took another turn's timeout status")
	}
}

// A catch-up that finds finished turns ahead of a still-running one has to
// consume them before handing that turn off. Otherwise the hand-off's own
// failure leaves the offset where it was, and the next catch-up stores every
// one of those finished turns a second time.
func TestEngine_CatchUpStoresAFinishedTurnOnceWhenTheHandOffFails(t *testing.T) {
	store, engine, platform := newEngine(t)
	running := marker("input", 2, " at=x") + "two\n" + marker("output", 2, "") + "partial\n"
	id := seedCodexSession(t, store, platform,
		marker("input", 1, " at=x")+"one\n"+marker("output", 1, "")+"one answer\n"+
			marker("end", 1, " status=ok at=x")+running)
	// Only the catch-up's own read succeeds; the handed-off follow loses the
	// transcript on its first one.
	platform.setReadsOK(1)
	ctx := context.Background()
	if _, err := engine.Send(ctx, 1, "next"); !errors.Is(err, chat.ErrBusy) {
		t.Fatalf("send while an earlier turn runs = %v, want ErrBusy", err)
	}
	engine.Wait()

	platform.setReadsOK(0)
	if _, err := engine.Send(ctx, 1, "next"); !errors.Is(err, chat.ErrBusy) {
		t.Fatalf("second send = %v, want ErrBusy — turn 2 is still running", err)
	}
	// Let the second hand-off finish so nothing is left polling.
	platform.appendTranscript(id, marker("end", 2, " status=error at=x"))
	engine.Wait()

	msgs := messages(t, store, 1)
	if n := countReplies(msgs, "one answer"); n != 1 {
		t.Fatalf("the finished turn was stored %d times: %v", n, transcriptOf(msgs))
	}
	if got := lastReply(t, msgs); got.Content != "partial"+interruptedJoin || !got.Interrupted {
		t.Fatalf("turn 2 = %q interrupted=%v, want the partial marked interrupted", got.Content, got.Interrupted)
	}
}

// A turn this server gave up on is consumed up to where it stopped reading.
// Reconnecting then does not attribute those same bytes a second time, and the
// offset is still a turn boundary for everything after it.
func TestEngine_AbandonedTurnIsNotStoredAgainAfterReconnect(t *testing.T) {
	store, engine, platform := newEngine(t)
	id := seedCodexSession(t, store, platform,
		marker("input", 1, " at=x")+"hi\n"+marker("output", 1, "")+"partial answer\n")
	// The catch-up read and the follow's first read land; every later one
	// fails until the follow gives up holding a partial answer.
	platform.setReadsOK(2)
	ctx := context.Background()
	if _, err := engine.Send(ctx, 1, "next"); !errors.Is(err, chat.ErrBusy) {
		t.Fatalf("send while the lost turn runs = %v, want ErrBusy", err)
	}
	engine.Wait()
	if got := lastReply(t, messages(t, store, 1)); got.Content != "partial answer"+interruptedJoin || !got.Interrupted {
		t.Fatalf("abandoned turn = %q interrupted=%v", got.Content, got.Interrupted)
	}

	// The platform was only unreadable: the turn went on and then ended.
	platform.setReadsOK(0)
	platform.appendTranscript(id, "rest of it\n"+marker("end", 1, " status=ok at=x"))
	if _, err := engine.Send(ctx, 1, "after"); err != nil {
		t.Fatalf("send after the abandoned turn = %v, want the new turn to go out", err)
	}
	engine.Wait()
	msgs := messages(t, store, 1)
	if n := countReplies(msgs, "partial answer"+interruptedJoin); n != 1 {
		t.Fatalf("the abandoned turn was stored %d times: %v", n, transcriptOf(msgs))
	}
	// What the turn wrote after the follow gave up is not lost, and is not
	// stored together with what the user already has.
	if n := countReplies(msgs, "rest of it"); n != 1 {
		t.Fatalf("the rest of the abandoned turn was stored %d times: %v", n, transcriptOf(msgs))
	}
	if got := lastReply(t, msgs); got.Content != "re: after" || got.Interrupted {
		t.Fatalf("the new turn = %q interrupted=%v", got.Content, got.Interrupted)
	}
}

// PRD-1 AC1 (2026-12-01 개정): a read that fails is not the end of a turn.
// One 500 from the platform used to end the follow, store what had arrived as
// an interrupted answer, and leave the turn — still running for hours — off
// the screen. The follow now reads again until the platform answers.
func TestEngine_FollowRidesOutABrieflyUnreadablePlatform(t *testing.T) {
	store, engine, platform := newEngine(t)
	engine.WithFollowOutage(time.Minute)
	release := holdReplies(t, platform)
	ctx := context.Background()
	if _, err := engine.Send(ctx, 1, "hi"); err != nil {
		t.Fatal(err)
	}
	awaitReads(t, platform, 2)
	platform.mu.Lock()
	platform.failReads = 4
	platform.mu.Unlock()
	awaitFailuresSpent(t, platform)
	if engine.Pending(1) == nil {
		t.Fatal("the reply stopped being in progress while the platform was unreadable")
	}

	release()
	engine.Wait()
	msgs := messages(t, store, 1)
	if got := lastReply(t, msgs); got.Content != "re: hi" || got.Interrupted {
		t.Fatalf("reply after an unreadable spell = %q interrupted=%v, want the whole answer", got.Content, got.Interrupted)
	}
	if n := countReplies(msgs, "re: hi"); n != 1 {
		t.Fatalf("the answer was stored %d times: %v", n, transcriptOf(msgs))
	}
}

// A session that is gone will not come back by asking again: the follow does
// not sit out the outage window on a 404.
func TestEngine_FollowStopsAtOnceWhenTheSessionIsGone(t *testing.T) {
	store, engine, platform := newEngine(t)
	engine.WithFollowOutage(time.Hour)
	holdReplies(t, platform)
	ctx := context.Background()
	if _, err := engine.Send(ctx, 1, "hi"); err != nil {
		t.Fatal(err)
	}
	awaitReads(t, platform, 2)
	platform.mu.Lock()
	for id := range platform.sessions {
		delete(platform.sessions, id)
	}
	platform.mu.Unlock()
	done := make(chan struct{})
	go func() { engine.Wait(); close(done) }()
	select {
	case <-done:
	case <-time.After(2 * time.Second):
		t.Fatal("the follow kept retrying a session that no longer exists")
	}
	if got := lastReply(t, messages(t, store, 1)); !got.Interrupted {
		t.Fatalf("reply of a vanished session = %q, want it marked as cut short", got.Content)
	}
}

// PRD-1 AC1 (2026-12-01 개정): when a follow did give up on a turn that is
// still running, the next message the user sends does not queue a new turn
// behind it with nothing on screen. It goes into that turn (or waits for it),
// and the turn is followed again — showing only what the user has not had.
func TestEngine_PicksUpAGivenUpTurnThatIsStillRunning(t *testing.T) {
	store, engine, platform := newEngine(t)
	id := seedCodexSession(t, store, platform,
		marker("input", 1, " at=x")+"hi\n"+marker("output", 1, "")+"partial answer\n")
	platform.setReadsOK(2)
	ctx := context.Background()
	if _, err := engine.Send(ctx, 1, "next"); !errors.Is(err, chat.ErrBusy) {
		t.Fatalf("send while the lost turn runs = %v, want ErrBusy", err)
	}
	engine.Wait()
	if engine.Pending(1) != nil {
		t.Fatal("a given-up turn still shows as in progress")
	}

	// The platform is readable again and the turn is still writing.
	platform.setReadsOK(0)
	platform.appendTranscript(id, "more\n")
	platform.steerApplies = true
	answer := endsTheTurn(t, func() {
		platform.appendTranscript(id, "done\n"+marker("end", 1, " status=ok at=x"))
	})
	sent, queued, err := engine.Queue(ctx, 1, "status?")
	if err != nil || queued != nil {
		t.Fatalf("queue into the running turn = sent %+v queued %+v err %v", sent, queued, err)
	}
	if got := platform.session(id).prompts; len(got) != 0 {
		t.Fatalf("a new turn was written behind the running one: %q", got)
	}
	if got := platform.steered; len(got) != 1 || got[0] != "status?" {
		t.Fatalf("mid-turn messages = %q, want the one sent", got)
	}
	awaitPending(t, engine, "more")
	if p := engine.Pending(1); strings.Contains(p.Content, "partial answer") {
		t.Fatalf("the picked-up turn repeats what was already stored: %q", p.Content)
	}

	answer()
	engine.Wait()
	msgs := messages(t, store, 1)
	if n := countReplies(msgs, "partial answer"+interruptedJoin); n != 1 {
		t.Fatalf("the given-up part was stored %d times: %v", n, transcriptOf(msgs))
	}
	if got := lastReply(t, msgs); got.Content != "more\ndone" || got.Interrupted {
		t.Fatalf("the rest of the turn = %q interrupted=%v", got.Content, got.Interrupted)
	}
}

// A message already waiting when a follow gave up stays behind the turn that
// is still running: the queue is drained by that turn's end, not sent on top.
func TestEngine_QueuedMessageWaitsForAGivenUpTurn(t *testing.T) {
	store, engine, platform := newEngine(t)
	id := seedCodexSession(t, store, platform,
		marker("input", 1, " at=x")+"hi\n"+marker("output", 1, "")+"partial answer\n")
	platform.setReadsOK(2)
	ctx := context.Background()
	if _, err := engine.Send(ctx, 1, "next"); !errors.Is(err, chat.ErrBusy) {
		t.Fatalf("send while the lost turn runs = %v, want ErrBusy", err)
	}
	engine.Wait()
	conv := convID(t, store, 1)
	if _, err := store.SetQueued(ctx, 1, conv, "q-1", "waiting", 5); err != nil {
		t.Fatal(err)
	}

	platform.setReadsOK(0)
	answer := endsTheTurn(t, func() {
		platform.appendTranscript(id, "rest\n"+marker("end", 1, " status=ok at=x"))
	})
	engine.ResumeQueued(ctx, 1, conv)
	awaitReads(t, platform, 3)
	if got := platform.session(id).prompts; len(got) != 0 {
		t.Fatalf("the queued message was sent on top of the running turn: %q", got)
	}

	answer()
	engine.Wait()
	msgs := messages(t, store, 1)
	if got := platform.session(id).prompts; len(got) != 1 || got[0] != "waiting" {
		t.Fatalf("prompts after the turn ended = %q, want the queued message", got)
	}
	if n := countReplies(msgs, "rest"); n != 1 {
		t.Fatalf("the rest of the given-up turn was stored %d times: %v", n, transcriptOf(msgs))
	}
	if got := lastReply(t, msgs); got.Content != "re: waiting" {
		t.Fatalf("the queued message's reply = %q", got.Content)
	}
}

// A turn picked back up that loses the platform again before writing anything
// new stores nothing — and what the user already has is not stored again when
// the turn is finally read to its end.
func TestEngine_PickedUpTurnThatFailsAgainStoresNothingTwice(t *testing.T) {
	store, engine, platform := newEngine(t)
	prefix := marker("input", 1, " at=x") + "hi\n" + marker("output", 1, "") + "partial answer\n"
	id := seedCodexSession(t, store, platform, prefix)
	ctx := context.Background()
	// What a follow that gave this turn up leaves: its marker, and everything
	// up to here delivered as an interrupted answer.
	if err := store.SetAbandoned(ctx, 1, convID(t, store, 1), id, 0, int64(len(prefix))); err != nil {
		t.Fatal(err)
	}
	// The catch-up read lands; the follow picking the turn up does not.
	platform.setReadsOK(1)
	if _, err := engine.Send(ctx, 1, "next"); !errors.Is(err, chat.ErrBusy) {
		t.Fatalf("send while the given-up turn runs = %v, want ErrBusy", err)
	}
	engine.Wait()
	if msgs := messages(t, store, 1); len(msgs) != 0 {
		t.Fatalf("a pick-up that failed before anything new stored %v", transcriptOf(msgs))
	}

	platform.setReadsOK(0)
	platform.appendTranscript(id, "rest\n"+marker("end", 1, " status=ok at=x"))
	if _, err := engine.Send(ctx, 1, "after"); err != nil {
		t.Fatalf("send after the turn ended = %v", err)
	}
	engine.Wait()
	msgs := messages(t, store, 1)
	if strings.Contains(transcriptOf(msgs), "partial answer") {
		t.Fatalf("the delivered part was stored again: %v", transcriptOf(msgs))
	}
	if n := countReplies(msgs, "rest"); n != 1 {
		t.Fatalf("the rest was stored %d times: %v", n, transcriptOf(msgs))
	}
	if got := lastReply(t, msgs); got.Content != "re: after" {
		t.Fatalf("the new turn = %q", got.Content)
	}
}

// awaitFailuresSpent waits until the platform has answered every read it was
// told to fail.
func awaitFailuresSpent(t *testing.T, platform *fakePlatform) {
	t.Helper()
	for deadline := time.Now().Add(5 * time.Second); time.Now().Before(deadline); {
		platform.mu.Lock()
		left := platform.failReads
		platform.mu.Unlock()
		if left == 0 {
			return
		}
		time.Sleep(time.Millisecond)
	}
	t.Fatal("the follow stopped reading while the platform was unreadable")
}

// awaitPending waits for the reply in progress to show text.
func awaitPending(t *testing.T, engine *chat.Engine, text string) {
	t.Helper()
	for deadline := time.Now().Add(2 * time.Second); time.Now().Before(deadline); {
		if p := engine.Pending(1); p != nil && strings.Contains(p.Content, text) {
			return
		}
		time.Sleep(time.Millisecond)
	}
	t.Fatalf("the reply in progress never showed %q", text)
}

// endsTheTurn hands back fn and registers it as a cleanup, so a test that
// leaves a turn running on purpose ends it at the point it means to — and ends
// it anyway if an assertion fails first. A follow has no limit of its own now,
// so a turn left running is a test that never returns. Register these after
// the engine, whose own cleanup waits for the follow: cleanups run last-first.
func endsTheTurn(t *testing.T, fn func()) func() {
	t.Helper()
	var once sync.Once
	run := func() { once.Do(fn) }
	t.Cleanup(run)
	return run
}

// holdReplies keeps every turn the platform takes in progress until the
// returned release is called.
func holdReplies(t *testing.T, platform *fakePlatform) func() {
	t.Helper()
	hold := make(chan struct{})
	platform.hold = hold
	return endsTheTurn(t, func() { close(hold) })
}

// awaitReads waits for the follow in progress to have polled the transcript n
// times, so the turn is observed while it is genuinely still running. The wait
// is the short boundary that stands in for a long turn: a follow under an
// overall limit carries that limit on its very first read, whatever it is.
func awaitReads(t *testing.T, platform *fakePlatform, n int) {
	t.Helper()
	for deadline := time.Now().Add(2 * time.Second); time.Now().Before(deadline); {
		platform.mu.Lock()
		reads := platform.reads
		platform.mu.Unlock()
		if reads >= n {
			return
		}
		time.Sleep(time.Millisecond)
	}
	t.Fatalf("the transcript was not read %d times while the turn ran", n)
}

// Receiving a reply has no overall limit (2026-11-27 결정). Following a turn
// was capped at 40 minutes, and reaching the cap stored whatever had arrived
// as an interrupted answer — so a session still working past it had its answer
// replaced by a cut-off one, and the real answer, arriving later, was dropped
// on an abandoned turn. A turn now runs as long as the platform takes.
//
// The three places a follow starts each get this check: a new send, a turn
// picked up again on reconnect, and a queued message resumed by a poll.
func TestEngine_FollowingANewTurnHasNoOverallLimit(t *testing.T) {
	store, engine, platform := newEngine(t)
	release := holdReplies(t, platform)
	ctx := context.Background()
	if _, err := engine.Send(ctx, 1, "hi"); err != nil {
		t.Fatal(err)
	}
	awaitReads(t, platform, 3)
	if n, within := platform.readBound(); n > 0 {
		t.Fatalf("%d reads of a running turn were given a deadline (the first %s out), want a follow with no limit of its own", n, within)
	}

	// The answer the platform finally writes is the one the user gets, once.
	release()
	engine.Wait()
	msgs := messages(t, store, 1)
	if got := lastReply(t, msgs); got.Content != "re: hi" || got.Interrupted {
		t.Fatalf("the long turn = %q interrupted=%v, want its normal answer", got.Content, got.Interrupted)
	}
	if n := countReplies(msgs, "re: hi"); n != 1 {
		t.Fatalf("the answer was stored %d times: %v", n, transcriptOf(msgs))
	}
}

func TestEngine_FollowingAReconnectedTurnHasNoOverallLimit(t *testing.T) {
	store, engine, platform := newEngine(t)
	// A turn still running when this server lost track of it: the next send
	// hands it to a background follow and the caller is told it is busy.
	id := seedCodexSession(t, store, platform,
		marker("input", 1, " at=x")+"hi\n"+marker("output", 1, "")+"partial")
	answer := endsTheTurn(t, func() {
		platform.appendTranscript(id, " answer\n"+marker("end", 1, " status=ok at=x"))
	})
	ctx := context.Background()
	if _, err := engine.Send(ctx, 1, "next"); !errors.Is(err, chat.ErrBusy) {
		t.Fatalf("send while the reconnected turn runs = %v, want ErrBusy", err)
	}
	awaitReads(t, platform, 3)
	if n, within := platform.readBound(); n > 0 {
		t.Fatalf("%d reads of a reconnected turn were given a deadline (the first %s out), want a follow with no limit of its own", n, within)
	}

	answer()
	engine.Wait()
	msgs := messages(t, store, 1)
	if got := lastReply(t, msgs); got.Content != "partial answer" || got.Interrupted {
		t.Fatalf("the reconnected turn = %q interrupted=%v, want its whole answer", got.Content, got.Interrupted)
	}
	if n := countReplies(msgs, "partial answer"); n != 1 {
		t.Fatalf("the answer was stored %d times: %v", n, transcriptOf(msgs))
	}
}

func TestEngine_FollowingAResumedQueuedTurnHasNoOverallLimit(t *testing.T) {
	store, engine, platform := newEngine(t)
	ctx := context.Background()
	if _, err := engine.Send(ctx, 1, "first"); err != nil {
		t.Fatal(err)
	}
	engine.Wait()
	// What a restart mid-reply leaves: a waiting message with no turn behind
	// it. The apps' poll resumes it, and that turn is followed the same way.
	id := convID(t, store, 1)
	if _, err := store.SetQueued(ctx, 1, id, "q-1", "left over", 5); err != nil {
		t.Fatal(err)
	}
	resumed := restart(t, store, platform)
	release := holdReplies(t, platform)
	// Only the resumed turn is under test, and the first send above already
	// read the transcript: without this the reads waited for and the deadlines
	// checked could be that send's, and a limit put back on this turn alone
	// would go unseen.
	platform.forgetReads()
	resumed.ResumeQueued(ctx, 1, id)
	awaitReads(t, platform, 3)
	if n, within := platform.readBound(); n > 0 {
		t.Fatalf("%d reads of a resumed turn were given a deadline (the first %s out), want a follow with no limit of its own", n, within)
	}

	release()
	resumed.Wait()
	msgs := messages(t, store, 1)
	if got := lastReply(t, msgs); got.Content != "re: left over" || got.Interrupted {
		t.Fatalf("the resumed turn = %q interrupted=%v, want its normal answer", got.Content, got.Interrupted)
	}
	if n := countReplies(msgs, "re: left over"); n != 1 {
		t.Fatalf("the answer was stored %d times: %v", n, transcriptOf(msgs))
	}
}

// uploadedBytes is what the platform stored for one digest, or nil.
func (f *fakePlatform) uploadedBytes(digest string) []byte {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.uploaded[digest]
}

func (f *fakePlatform) uploadCount() int {
	f.mu.Lock()
	defer f.mu.Unlock()
	return len(f.uploadPaths)
}

// lastWriteAttachments is the digests the most recent write named, or nil when
// it named none — which is what a text-only message must look like.
func (f *fakePlatform) lastWriteAttachments() []string {
	f.mu.Lock()
	defer f.mu.Unlock()
	if len(f.writeAttachments) == 0 {
		return nil
	}
	return f.writeAttachments[len(f.writeAttachments)-1]
}

// lastWritePayload is the text of the most recent write, so an attachment-only
// message can be checked to carry no words.
func (f *fakePlatform) lastWritePayload() string {
	f.mu.Lock()
	defer f.mu.Unlock()
	for _, s := range f.sessions {
		if len(s.prompts) > 0 {
			return s.prompts[len(s.prompts)-1]
		}
	}
	return ""
}

// refuseUploads makes the attachment endpoint answer status, or go back to
// storing when status is 0.
func (f *fakePlatform) refuseUploads(status int) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.uploadStatus = status
}
