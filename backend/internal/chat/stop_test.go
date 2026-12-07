package chat_test

import (
	"context"
	"encoding/json"
	"errors"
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

// stopPlatform is session-platform's receipt book as the engine sees it
// (session-platform AC-N11·AC-J9): every write answers a receipt naming the run
// and the turn it became, a read resolves one receipt, and a steer that names a
// receipt is resolved against that book **before** anything is written.
//
// It is its own fake rather than a flag on fakePlatform because what these
// tests are about is the book: which receipt a turn got, what the run says
// about it later, and that an intent naming one receipt never lands in another
// turn. Those facts need a platform that keeps turns apart, which the transcript
// fake deliberately does not.
type stopPlatform struct {
	mu sync.Mutex
	// run is which run of the session's conversation this is. Changing it is a
	// restart: the receipts the old run issued become unknown_run, which is a
	// different answer from a receipt it never issued.
	run      string
	sessions map[string]bool
	// transcript is the one session's output, framed by the platform's own
	// markers. It is here because the engine's follow needs a turn to actually
	// end — a receipt book alone would leave every send being followed forever.
	transcript []byte
	// hold, when set, keeps every turn the platform takes in progress until it
	// is closed, which is how a test gets a genuinely running turn to name.
	hold chan struct{}
	// state is what GET /sessions/{id} reports; empty reads as active.
	state string
	// turns is the run's book, receipt -> turn. A receipt missing from it is
	// absent; one listed in dropped is expired.
	turns   map[string]*stopTurn
	dropped map[string]bool
	seq     int
	// steered is every intent the platform took into a turn, by receipt, in
	// order. This is the whole point of the targeting: a test asserts not only
	// that the words arrived but *which* turn they arrived in.
	steered []stopDelivery
	// replayed marks a receipt whose identical intent the run already took.
	replayed map[string]string
	// steerBodies is every steer body exactly as it went out, so a test can
	// show the untargeted path still sends the bytes it always did.
	steerBodies [][]byte
	// steerStatus, when set, is answered for every steer instead of resolving.
	steerStatus int
	// plainSteerStatus, when set, refuses only the **untargeted** steer — codex's
	// expectedTurnId precondition turning down a message that arrived at a turn
	// boundary. It is what makes an ordinary send fall through to the queue, so
	// a test can show a stop intent leaves that queued message alone.
	plainSteerStatus int
	// readTurnless answers reads without a `turn` field at all, as a pod too old
	// to resolve receipts on that path does.
	readTurnless bool
}

type stopTurn struct {
	seq       int
	state     string // running · queued · done
	endStatus string
}

type stopDelivery struct {
	ticket, text string
	seq          int
}

func newStopPlatform() *stopPlatform {
	return &stopPlatform{
		run: "r1", sessions: map[string]bool{},
		turns: map[string]*stopTurn{}, dropped: map[string]bool{}, replayed: map[string]string{},
	}
}

func (p *stopPlatform) Do(_ context.Context, method, path string, body []byte) (int, []byte, error) {
	p.mu.Lock()
	defer p.mu.Unlock()
	parts := strings.Split(strings.TrimPrefix(path, "/sessions"), "/")
	switch {
	case method == http.MethodPost && path == "/sessions":
		id := fmt.Sprintf("cx%d", len(p.sessions)+1)
		p.sessions[id] = true
		raw, _ := json.Marshal(map[string]string{"id": id})
		return http.StatusCreated, raw, nil
	case method == http.MethodGet && len(parts) == 2:
		if !p.sessions[parts[1]] {
			return http.StatusNotFound, nil, nil
		}
		state := p.state
		if state == "" {
			state = "active"
		}
		raw, _ := json.Marshal(map[string]string{"id": parts[1], "state": state})
		return http.StatusOK, raw, nil
	case len(parts) == 3 && parts[2] == "write":
		if !p.sessions[parts[1]] {
			return http.StatusNotFound, nil, nil
		}
		p.seq++
		seq := p.seq
		ticket := fmt.Sprintf("%s-%d", p.run, seq)
		p.turns[ticket] = &stopTurn{seq: seq, state: "running"}
		var req map[string]string
		_ = json.Unmarshal(body, &req)
		p.transcript = append(p.transcript, marker("input", seq, " at=x")+req["payload"]+"\n"+marker("output", seq, "")...)
		// Ending the turn also settles its receipt, which is what the run does:
		// the book's state and the transcript's end marker are the same event
		// seen from two sides, and a test that could set them apart would be
		// testing a platform that does not exist.
		reply := func() {
			p.mu.Lock()
			defer p.mu.Unlock()
			p.transcript = append(p.transcript, "re: "+req["payload"]+"\n"+marker("end", seq, " status=ok at=x")...)
			if turn, ok := p.turns[ticket]; ok && turn.state == "running" {
				turn.state, turn.endStatus = "done", "ok"
			}
		}
		if p.hold != nil {
			hold := p.hold
			go func() { <-hold; reply() }()
		} else {
			go reply()
		}
		raw, _ := json.Marshal(map[string]any{"ticket": ticket, "accepted_seq": seq})
		return http.StatusOK, raw, nil
	case len(parts) == 3 && parts[2] == "read":
		if !p.sessions[parts[1]] {
			return http.StatusNotFound, nil, nil
		}
		var req struct {
			Ticket string `json:"ticket"`
			Offset int64  `json:"offset"`
		}
		_ = json.Unmarshal(body, &req)
		if req.Offset > int64(len(p.transcript)) {
			req.Offset = int64(len(p.transcript))
		}
		page := map[string]any{
			"payload": string(p.transcript[req.Offset:]), "nextOffset": len(p.transcript),
		}
		if req.Ticket != "" && !p.readTurnless {
			page["turn"] = p.resolve(req.Ticket)
		}
		raw, _ := json.Marshal(page)
		return http.StatusOK, raw, nil
	case len(parts) == 3 && parts[2] == "steer":
		p.steerBodies = append(p.steerBodies, append([]byte(nil), body...))
		if !p.sessions[parts[1]] {
			return http.StatusNotFound, nil, nil
		}
		if p.steerStatus != 0 {
			return p.steerStatus, []byte(`{"status":"rejected","reason":"forced"}`), nil
		}
		var req struct {
			Text   string `json:"text"`
			Ticket string `json:"ticket"`
			Seq    int    `json:"seq"`
		}
		_ = json.Unmarshal(body, &req)
		if req.Ticket == "" {
			// The original shape: whichever turn is up takes it.
			if p.plainSteerStatus != 0 {
				return p.plainSteerStatus, []byte(`{"status":"rejected","reason":"expectedTurnId does not match the active turn"}`), nil
			}
			p.steered = append(p.steered, stopDelivery{text: req.Text})
			return http.StatusOK, []byte(`{"status":"applied"}`), nil
		}
		target := p.resolve(req.Ticket)
		answer := map[string]any{"ticket": req.Ticket, "target": target}
		turn, known := p.turns[req.Ticket]
		switch {
		case !known || turn.state != "running":
			// Refused **by name**, carrying the receipt's own state: the thing a
			// person acts on is where the request stands, not that it failed.
			answer["status"] = "rejected"
			answer["reason"] = "the receipt is not the running turn: " + target["state"].(string)
			raw, _ := json.Marshal(answer)
			return http.StatusConflict, raw, nil
		case req.Seq != 0 && req.Seq != turn.seq:
			answer["status"] = "rejected"
			answer["reason"] = "seq does not match the turn that receipt became"
			raw, _ := json.Marshal(answer)
			return http.StatusConflict, raw, nil
		}
		if prior, seen := p.replayed[req.Ticket]; seen && prior == req.Text {
			answer["status"], answer["replayed"] = "applied", true
			raw, _ := json.Marshal(answer)
			return http.StatusOK, raw, nil
		}
		p.replayed[req.Ticket] = req.Text
		p.steered = append(p.steered, stopDelivery{ticket: req.Ticket, text: req.Text, seq: req.Seq})
		answer["status"] = "applied"
		raw, _ := json.Marshal(answer)
		return http.StatusOK, raw, nil
	}
	return http.StatusTeapot, nil, nil
}

// resolve is the run's own answer about one receipt, in the platform's words.
func (p *stopPlatform) resolve(ticket string) map[string]any {
	out := map[string]any{"ticket": ticket, "epoch": p.run}
	if turn, ok := p.turns[ticket]; ok {
		out["seq"], out["state"] = turn.seq, turn.state
		if turn.endStatus != "" {
			out["endStatus"] = turn.endStatus
		}
		return out
	}
	switch {
	case !strings.HasPrefix(ticket, p.run+"-"):
		// A receipt from a previous run of the conversation. Its own answer,
		// because asking again is a decision only the person can make.
		out["state"] = "unknown_run"
	case p.dropped[ticket]:
		out["state"] = "expired"
	default:
		out["state"] = "absent"
	}
	return out
}

func (p *stopPlatform) setState(ticket, state string) {
	p.mu.Lock()
	defer p.mu.Unlock()
	if turn, ok := p.turns[ticket]; ok {
		turn.state = state
	}
}

func (p *stopPlatform) deliveries() []stopDelivery {
	p.mu.Lock()
	defer p.mu.Unlock()
	return append([]stopDelivery(nil), p.steered...)
}

func (p *stopPlatform) bodies() [][]byte {
	p.mu.Lock()
	defer p.mu.Unlock()
	return append([][]byte(nil), p.steerBodies...)
}

// restart is the session's pod coming back: a new run, an empty book. The
// receipts the old run issued are still stored in this server's rows.
func (p *stopPlatform) restart(run string) {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.run, p.seq, p.turns = run, 0, map[string]*stopTurn{}
}

func newStopEngine(t *testing.T) (*chat.Store, *chat.Engine, *stopPlatform) {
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
	platform := newStopPlatform()
	engine := chat.NewEngine(store, platform, nil).WithPoll(5 * time.Millisecond).WithFollowOutage(50 * time.Millisecond)
	t.Cleanup(engine.Wait)
	return store, engine, platform
}

// send puts one request of userID on the platform and answers the row it became.
// It goes through Queue so the ordinary path is what stores the receipt — a test
// that reached the store directly would prove nothing about sends.
func send(t *testing.T, engine *chat.Engine, userID int64, text string) chat.Message {
	t.Helper()
	msg, queued, err := engine.Queue(context.Background(), userID, text)
	if err != nil {
		t.Fatalf("send %q: %v", text, err)
	}
	if queued != nil {
		t.Fatalf("send %q was queued, wanted it sent", text)
	}
	return msg
}

// sendAndSettle sends and waits for that turn to be over, so the next send is a
// turn of its own rather than a message that joined this one.
func sendAndSettle(t *testing.T, engine *chat.Engine, userID int64, text string) chat.Message {
	t.Helper()
	msg := send(t, engine, userID, text)
	for deadline := time.Now().Add(5 * time.Second); time.Now().Before(deadline); {
		if engine.Pending(userID) == nil {
			return msg
		}
		time.Sleep(time.Millisecond)
	}
	t.Fatalf("the turn for %q never ended", text)
	return msg
}

// holdStopReplies keeps every turn the platform takes in progress until the
// returned function is called, which is how a test names a genuinely running
// request. The release is deferred by the caller so a failing assertion cannot
// leave the engine's follow polling a turn that never ends.
func holdStopReplies(t *testing.T, platform *stopPlatform) func() {
	t.Helper()
	hold := make(chan struct{})
	platform.mu.Lock()
	platform.hold = hold
	platform.mu.Unlock()
	var once sync.Once
	release := func() {
		once.Do(func() {
			platform.mu.Lock()
			platform.hold = nil
			platform.mu.Unlock()
			close(hold)
		})
	}
	t.Cleanup(release)
	return release
}

// requestOf is the picker's row for one message id.
func requestOf(t *testing.T, list chat.RequestList, messageID int64) chat.InFlightRequest {
	t.Helper()
	for _, r := range list.Requests {
		if r.MessageID == messageID {
			return r
		}
	}
	t.Fatalf("message %d is not in the picker: %+v", messageID, list.Requests)
	return chat.InFlightRequest{}
}

// The picker names the person's own requests and says which one is running.
func TestRequestsListsOwnRequestsWithState(t *testing.T) {
	_, engine, platform := newStopEngine(t)
	first := sendAndSettle(t, engine, 1, "첫 요청")
	defer holdStopReplies(t, platform)()
	second := send(t, engine, 1, "둘째 요청")

	list, err := engine.Requests(context.Background(), 1)
	if err != nil {
		t.Fatalf("requests: %v", err)
	}
	done := requestOf(t, list, first.ID)
	if done.State != chat.RequestDone || done.EndStatus != "ok" || done.Stoppable {
		t.Fatalf("finished request should be done·ok and not stoppable, got %+v", done)
	}
	running := requestOf(t, list, second.ID)
	if running.State != chat.RequestRunning || !running.Stoppable {
		t.Fatalf("running request should be stoppable, got %+v", running)
	}
	if running.Content != "둘째 요청" {
		t.Fatalf("the picker shows the person's own words, got %q", running.Content)
	}
	if list.Running != 1 || list.Examined != 2 || list.Bound == 0 {
		t.Fatalf("counts should be stated, got running=%d examined=%d bound=%d",
			list.Running, list.Examined, list.Bound)
	}
	// The receipt names a run of a conversation inside the pod. Nothing the app
	// can use, and a field it must never be handed.
	raw, err := json.Marshal(list)
	if err != nil {
		t.Fatal(err)
	}
	for _, leak := range []string{"r1-1", "r1-2", "ticket", "epoch"} {
		if strings.Contains(string(raw), leak) {
			t.Fatalf("the picker leaked %q: %s", leak, raw)
		}
	}
}

// One person's picker never shows another's requests.
func TestRequestsAreScopedToTheOwner(t *testing.T) {
	_, engine, _ := newStopEngine(t)
	mine := sendAndSettle(t, engine, 1, "내 요청")
	sendAndSettle(t, engine, 2, "남의 요청")

	list, err := engine.Requests(context.Background(), 1)
	if err != nil {
		t.Fatalf("requests: %v", err)
	}
	if len(list.Requests) != 1 || list.Requests[0].MessageID != mine.ID {
		t.Fatalf("user 1 should see only their own request, got %+v", list.Requests)
	}
}

// A sleeping session is running nothing, and the picker says so rather than
// restoring it to find out.
func TestRequestsDoNotWakeASleepingSession(t *testing.T) {
	_, engine, platform := newStopEngine(t)
	sendAndSettle(t, engine, 1, "요청")
	platform.mu.Lock()
	platform.state = "snapshot"
	platform.mu.Unlock()

	if _, err := engine.Requests(context.Background(), 1); !errors.Is(err, chat.ErrStopUnavailable) {
		t.Fatalf("a snapshot session should be unavailable, got %v", err)
	}
}

// The whole point of naming the request: by the time the tap arrives, the one
// the person was looking at may have ended and the next one started. The intent
// is then refused — it does **not** land in the turn that happens to be up.
func TestStopIntentNamesTheRequestNotWhicheverTurnIsUp(t *testing.T) {
	store, engine, platform := newStopEngine(t)
	stale := sendAndSettle(t, engine, 1, "먼저 보낸 요청")
	defer holdStopReplies(t, platform)()
	running := send(t, engine, 1, "그 뒤에 보낸 요청")

	out, err := engine.StopRequest(context.Background(), 1, stale.ID, "intent-1", "먼저 것만 그만")
	if err != nil {
		t.Fatalf("a refusal is an answer, not an error: %v", err)
	}
	if out.Delivery != chat.StopRefused {
		t.Fatalf("the named request had ended, so the intent is refused: %+v", out)
	}
	if out.Target == nil || out.Target.State != chat.RequestDone {
		t.Fatalf("the refusal names where that request stands, got %+v", out.Target)
	}
	if got := platform.deliveries(); len(got) != 0 {
		t.Fatalf("the running turn must not have been told anything, got %+v", got)
	}
	if list, lErr := engine.Requests(context.Background(), 1); lErr != nil {
		t.Fatalf("requests: %v", lErr)
	} else if row := requestOf(t, list, running.ID); row.State != chat.RequestRunning {
		t.Fatalf("the request nobody named should carry on, got %+v", row)
	}

	// Naming the one that *is* running delivers, and the receipt handed over is
	// that request's own.
	out, err = engine.StopRequest(context.Background(), 1, running.ID, "intent-2", "이건 그만해 주세요")
	if err != nil {
		t.Fatalf("stop: %v", err)
	}
	if out.Delivery != chat.StopDelivered || out.MessageID != running.ID {
		t.Fatalf("want a delivery naming the running request, got %+v", out)
	}
	got := platform.deliveries()
	if len(got) != 1 || got[0].ticket != "r1-2" || got[0].text != "이건 그만해 주세요" {
		t.Fatalf("the intent should have reached r1-2 only, got %+v", got)
	}
	if got[0].seq != 2 {
		t.Fatalf("the turn number the write accepted should be carried, got %d", got[0].seq)
	}
	// Delivery is not an ending: the turn was told, and whether it winds down is
	// its own business.
	if out.Ended || out.EndStatus != "" {
		t.Fatalf("a delivered intent must not report an ending, got %+v", out)
	}
	if out.Target == nil || out.Target.State != chat.RequestRunning {
		t.Fatalf("the target should still be the running turn, got %+v", out.Target)
	}
	// Delivered means it is part of that turn, so it reads as a message that
	// went out.
	msgs := messages(t, store, 1)
	last := msgs[len(msgs)-1]
	if last.Content != "이건 그만해 주세요" || last.Role != chat.RoleUser {
		t.Fatalf("a delivered intent should be stored as the person's message, got %+v", last)
	}
}

// A message waiting to be sent after the reply in progress is not a request
// anybody named, and a stop intent leaves it where it is.
func TestStopIntentLeavesAQueuedMessageAlone(t *testing.T) {
	store, engine, platform := newStopEngine(t)
	defer holdStopReplies(t, platform)()
	running := send(t, engine, 1, "진행 중인 요청")
	platform.mu.Lock()
	platform.plainSteerStatus = http.StatusConflict
	platform.mu.Unlock()
	_, queued, err := engine.Queue(context.Background(), 1, "답이 끝나면 보낼 말")
	if err != nil {
		t.Fatalf("follow-up send: %v", err)
	}
	if queued == nil {
		t.Fatal("the follow-up should be waiting behind the reply")
	}

	if _, err := engine.StopRequest(context.Background(), 1, running.ID, "intent-1", "그만"); err != nil {
		t.Fatalf("stop: %v", err)
	}
	conv, err := store.Conversation(context.Background(), 1)
	if err != nil {
		t.Fatal(err)
	}
	still, err := store.GetQueued(context.Background(), 1, conv.ID)
	if err != nil {
		t.Fatal(err)
	}
	if still == nil || still.ID != queued.ID {
		t.Fatalf("the queued message should still be waiting, got %+v", still)
	}
}

// A request that ended before the tap arrived is refused by name, and the words
// are **not** queued — they would otherwise instruct whatever runs next to stop.
func TestStopRequestRefusesAFinishedRequestWithoutQueueing(t *testing.T) {
	store, engine, platform := newStopEngine(t)
	msg := sendAndSettle(t, engine, 1, "이미 끝난 요청")
	before := len(messages(t, store, 1))

	out, err := engine.StopRequest(context.Background(), 1, msg.ID, "intent-1", "그만")
	if err != nil {
		t.Fatalf("a refusal is an answer, not an error: %v", err)
	}
	if out.Delivery != chat.StopRefused || out.Reason == "" {
		t.Fatalf("want a refusal with the platform's reason, got %+v", out)
	}
	if out.Target == nil || out.Target.State != chat.RequestDone || out.Target.EndStatus != "ok" {
		t.Fatalf("the refusal should carry where the request stands, got %+v", out.Target)
	}
	if !out.Ended {
		t.Fatalf("the target says the turn is over, so the outcome should too: %+v", out)
	}
	if len(platform.deliveries()) != 0 {
		t.Fatalf("nothing should have reached a turn, got %+v", platform.deliveries())
	}
	if got := len(messages(t, store, 1)); got != before {
		t.Fatalf("a refused intent stores nothing, history went %d → %d", before, got)
	}
	if out.Message != nil {
		t.Fatalf("a refused intent is not a message that went out, got %+v", out.Message)
	}
}

// Queued is not running: there is no execution to steer yet, and this path does
// not drop a queued request.
func TestStopRequestRefusesAQueuedRequest(t *testing.T) {
	_, engine, platform := newStopEngine(t)
	msg := sendAndSettle(t, engine, 1, "대기 중인 요청")
	// A write is asynchronous queue registration, so a request the platform put
	// behind a turn of the session's own — a scheduled loop's, say — is accepted
	// and waiting. This server does not control that ordering, which is why the
	// state is set on the book rather than produced by a second send.
	platform.setState("r1-1", "queued")

	out, err := engine.StopRequest(context.Background(), 1, msg.ID, "intent-1", "그만")
	if err != nil {
		t.Fatalf("stop: %v", err)
	}
	if out.Delivery != chat.StopRefused {
		t.Fatalf("want a refusal, got %+v", out)
	}
	if out.Target == nil || out.Target.State != chat.RequestQueued || out.Target.Stoppable {
		t.Fatalf("a queued request is not stoppable, got %+v", out.Target)
	}
	list, err := engine.Requests(context.Background(), 1)
	if err != nil {
		t.Fatalf("requests: %v", err)
	}
	if row := requestOf(t, list, msg.ID); row.State != chat.RequestQueued {
		t.Fatalf("the queued request should still be queued, got %+v", row)
	}
}

// A receipt whose run never came back is its own answer — the record is gone,
// the request is not.
func TestStopRequestSeparatesALostRunFromAFinishedTurn(t *testing.T) {
	_, engine, platform := newStopEngine(t)
	msg := sendAndSettle(t, engine, 1, "재시작 전 요청")
	platform.restart("r2")

	list, err := engine.Requests(context.Background(), 1)
	if err != nil {
		t.Fatalf("requests: %v", err)
	}
	row := requestOf(t, list, msg.ID)
	if row.State != chat.RequestLost || row.Stoppable {
		t.Fatalf("a receipt from a run that never came back is lost, got %+v", row)
	}
	if row.EndStatus != "" {
		t.Fatalf("a lost run reports no ending — nobody saw it end: %+v", row)
	}
	out, err := engine.StopRequest(context.Background(), 1, msg.ID, "intent-1", "그만")
	if err != nil {
		t.Fatalf("stop: %v", err)
	}
	if out.Delivery != chat.StopRefused || out.Target == nil || out.Target.State != chat.RequestLost {
		t.Fatalf("want a refusal naming the lost run, got %+v", out)
	}
	if out.Ended {
		t.Fatalf("a lost run is not a turn that ended, got %+v", out)
	}
}

// A request this server has no receipt for cannot be named at all, which is a
// different answer from a receipt whose run is gone.
func TestStopRequestSeparatesUnidentifiableFromLost(t *testing.T) {
	store, engine, _ := newStopEngine(t)
	sendAndSettle(t, engine, 1, "접수 번호가 있는 요청")
	conv, err := store.Conversation(context.Background(), 1)
	if err != nil {
		t.Fatal(err)
	}
	// A message that joined a turn already running: the turn's receipt belongs
	// to the request that started it, so this one has none of its own.
	joined, err := store.AppendMessage(context.Background(), 1, conv.ID, chat.RoleUser, "같은 턴에 올라탄 말")
	if err != nil {
		t.Fatal(err)
	}

	_, err = engine.StopRequest(context.Background(), 1, joined.ID, "intent-1", "그만")
	if !errors.Is(err, chat.ErrRequestUnidentified) {
		t.Fatalf("want ErrRequestUnidentified, got %v", err)
	}
	list, err := engine.Requests(context.Background(), 1)
	if err != nil {
		t.Fatalf("requests: %v", err)
	}
	for _, row := range list.Requests {
		if row.MessageID == joined.ID {
			t.Fatalf("a request that cannot be named is not shown as in flight: %+v", row)
		}
	}
}

// An id another person's message carries is not reachable: the lookup is scoped
// to the signed-in user's own conversation.
func TestStopRequestCannotNameAnotherPersonsRequest(t *testing.T) {
	_, engine, platform := newStopEngine(t)
	theirs := sendAndSettle(t, engine, 2, "남의 요청")
	sendAndSettle(t, engine, 1, "내 요청")

	_, err := engine.StopRequest(context.Background(), 1, theirs.ID, "intent-1", "그만")
	if !errors.Is(err, chat.ErrNotFound) {
		t.Fatalf("want ErrNotFound for another person's request, got %v", err)
	}
	if len(platform.deliveries()) != 0 {
		t.Fatalf("nothing should have reached any turn, got %+v", platform.deliveries())
	}
}

// The same id with the same words answers from the first delivery; with
// different words it is a conflict rather than a second intent.
func TestStopRequestIsIdempotentPerIntentID(t *testing.T) {
	_, engine, platform := newStopEngine(t)
	defer holdStopReplies(t, platform)()
	msg := send(t, engine, 1, "요청")

	if _, err := engine.StopRequest(context.Background(), 1, msg.ID, "intent-1", "그만"); err != nil {
		t.Fatalf("first stop: %v", err)
	}
	again, err := engine.StopRequest(context.Background(), 1, msg.ID, "intent-1", "그만")
	if err != nil {
		t.Fatalf("retry: %v", err)
	}
	if again.Delivery != chat.StopReplayed {
		t.Fatalf("a retry of the same words replays, got %+v", again)
	}
	if again.Message != nil {
		t.Fatalf("a replay stores nothing a second time, got %+v", again.Message)
	}
	if got := len(platform.deliveries()); got != 1 {
		t.Fatalf("the turn must not be told twice, got %d deliveries", got)
	}
	if _, err := engine.StopRequest(context.Background(), 1, msg.ID, "intent-1", "다른 말"); !errors.Is(err, chat.ErrStopConflict) {
		t.Fatalf("different words under a used id is a conflict, got %v", err)
	}
}

// A refusal is **not** remembered, so retrying it asks again and gets a refusal
// — never `replayed`, which the apps read as "the turn was told".
func TestRetryingARefusedIntentIsStillARefusal(t *testing.T) {
	_, engine, platform := newStopEngine(t)
	msg := sendAndSettle(t, engine, 1, "이미 끝난 요청")

	first, err := engine.StopRequest(context.Background(), 1, msg.ID, "intent-1", "그만")
	if err != nil {
		t.Fatalf("first stop: %v", err)
	}
	if first.Delivery != chat.StopRefused {
		t.Fatalf("want a refusal, got %+v", first)
	}
	again, err := engine.StopRequest(context.Background(), 1, msg.ID, "intent-1", "그만")
	if err != nil {
		t.Fatalf("retry: %v", err)
	}
	if again.Delivery != chat.StopRefused {
		t.Fatalf("a retry of a refusal is a refusal, got %+v", again)
	}
	if again.Target == nil || again.Target.State != chat.RequestDone {
		t.Fatalf("the retry's answer should still say where that request is, got %+v", again.Target)
	}
	if len(platform.deliveries()) != 0 {
		t.Fatalf("nothing reached a turn either time, got %+v", platform.deliveries())
	}
	// And the id is not spent: nothing was recorded under it, so the same id
	// with other words is one question rather than a clash.
	if _, err := engine.StopRequest(context.Background(), 1, msg.ID, "intent-1", "다른 말"); err != nil {
		t.Fatalf("a used-but-never-delivered id should not conflict, got %v", err)
	}
}

// The ordinary mid-turn path is byte-for-byte what it always was: an untargeted
// steer names no receipt, so an existing send cannot start refusing because this
// feature exists.
func TestOrdinarySteerBodyIsUnchanged(t *testing.T) {
	_, engine, platform := newStopEngine(t)
	defer holdStopReplies(t, platform)()
	msg := send(t, engine, 1, "요청")
	// A send while that turn is up goes down the original path.
	if _, _, err := engine.Queue(context.Background(), 1, "이어지는 말"); err != nil {
		t.Fatalf("follow-up send: %v", err)
	}
	if _, err := engine.StopRequest(context.Background(), 1, msg.ID, "intent-1", "그만"); err != nil {
		t.Fatalf("stop: %v", err)
	}
	bodies := platform.bodies()
	if len(bodies) < 2 {
		t.Fatalf("want an untargeted steer and a targeted one, got %d", len(bodies))
	}
	var sawPlain, sawTargeted bool
	for _, raw := range bodies {
		var decoded map[string]any
		if err := json.Unmarshal(raw, &decoded); err != nil {
			t.Fatalf("steer body is not json: %s", raw)
		}
		if _, named := decoded["ticket"]; named {
			sawTargeted = true
			continue
		}
		sawPlain = true
		if len(decoded) != 1 || decoded["text"] == nil {
			t.Fatalf("an untargeted steer must send {text} and nothing else, got %s", raw)
		}
	}
	if !sawPlain || !sawTargeted {
		t.Fatalf("want both shapes, plain=%v targeted=%v", sawPlain, sawTargeted)
	}
}

// A platform with no mid-turn path for this session is neither the person's
// mistake nor a refusal of their intent.
func TestStopRequestReportsAnUnsupportedPlatform(t *testing.T) {
	_, engine, platform := newStopEngine(t)
	msg := sendAndSettle(t, engine, 1, "요청")
	platform.mu.Lock()
	platform.steerStatus = http.StatusUnprocessableEntity
	platform.mu.Unlock()

	if _, err := engine.StopRequest(context.Background(), 1, msg.ID, "intent-1", "그만"); !errors.Is(err, chat.ErrStopUnsupported) {
		t.Fatalf("want ErrStopUnsupported, got %v", err)
	}
}

// A pod that answers a read without resolving the receipt cannot be asked about
// any request, and that is said once rather than reported as every row being in
// an unclear state.
func TestRequestsReportAPlatformThatResolvesNoReceipts(t *testing.T) {
	_, engine, platform := newStopEngine(t)
	sendAndSettle(t, engine, 1, "요청")
	platform.mu.Lock()
	platform.readTurnless = true
	platform.mu.Unlock()

	list, err := engine.Requests(context.Background(), 1)
	if !errors.Is(err, chat.ErrStopUnsupported) {
		t.Fatalf("want ErrStopUnsupported, got %v", err)
	}
	if len(list.Requests) != 0 {
		t.Fatalf("no row should claim a state, got %+v", list.Requests)
	}
}

// Empty words and a malformed id are refused before anything is sent.
func TestStopRequestRefusesUnusableInput(t *testing.T) {
	_, engine, platform := newStopEngine(t)
	msg := sendAndSettle(t, engine, 1, "요청")

	cases := []struct{ name, intentID, text string }{
		{"empty words", "intent-1", "   "},
		{"words too long", "intent-1", strings.Repeat("ㄱ", chat.StopIntentTextMax+1)},
		{"unusable intent id", "intent 1!", "그만"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			if _, err := engine.StopRequest(context.Background(), 1, msg.ID, c.intentID, c.text); !errors.Is(err, chat.ErrStopInvalid) {
				t.Fatalf("want ErrStopInvalid, got %v", err)
			}
		})
	}
	if len(platform.deliveries()) != 0 {
		t.Fatalf("nothing should have been sent, got %+v", platform.deliveries())
	}
}

// The picker is bounded, and what the bound left out is said rather than
// trimmed in silence — a full page must not read as "this is everything".
func TestRequestsSayWhatTheBoundLeftOut(t *testing.T) {
	_, engine, _ := newStopEngine(t)
	for i := 0; i < 9; i++ {
		sendAndSettle(t, engine, 1, fmt.Sprintf("요청 %d", i))
	}
	list, err := engine.Requests(context.Background(), 1)
	if err != nil {
		t.Fatalf("requests: %v", err)
	}
	if !list.Truncated {
		t.Fatalf("there were older requests than the bound, so say so: %+v", list)
	}
	if list.Examined != list.Bound {
		t.Fatalf("a full page should examine exactly the bound, got %d of %d", list.Examined, list.Bound)
	}
}

// The picker's target set is the parent chat's own requests, and the parent
// runs one turn at a time (Engine.claim). So at most one row can be `running`,
// and "pick between two concurrently running requests of mine" is **not**
// something this path can offer today.
//
// This is pinned as a test rather than left to a reading of claim(), because
// the AC's wording was once stronger than the code: an already-handed-over
// request runs in the separate monitor lane, concurrently, and the platform's
// steer contract carries no `lane` — so it can be read but not named. If that
// contract gains a lane, this test is the one that should fail and be rewritten.
func TestPickerOffersAtMostOneRunningRequestOfTheParentChat(t *testing.T) {
	_, engine, platform := newStopEngine(t)
	sendAndSettle(t, engine, 1, "먼저 보낸 요청")
	defer holdStopReplies(t, platform)()
	running := send(t, engine, 1, "지금 돌고 있는 요청")

	// A second send cannot become a second running turn: the parent is busy, so
	// it is steered into the running turn or queued behind it.
	msg, queued, err := engine.Queue(context.Background(), 1, "뒤이어 보낸 말")
	if err != nil {
		t.Fatalf("follow-up send: %v", err)
	}
	if queued == nil && msg.ID == 0 {
		t.Fatal("the follow-up went nowhere")
	}

	list, err := engine.Requests(context.Background(), 1)
	if err != nil {
		t.Fatalf("requests: %v", err)
	}
	if list.Running != 1 {
		t.Fatalf("the parent runs one turn at a time, so want exactly 1 running, got %d", list.Running)
	}
	var stoppable []int64
	for _, row := range list.Requests {
		if row.Stoppable {
			stoppable = append(stoppable, row.MessageID)
		}
	}
	if len(stoppable) != 1 || stoppable[0] != running.ID {
		t.Fatalf("exactly the one running request should be stoppable, got %v (running=%d)", stoppable, running.ID)
	}
}
