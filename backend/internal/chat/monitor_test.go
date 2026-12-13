package chat_test

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/url"
	"path/filepath"
	"strings"
	"testing"

	"github.com/dlddu/pocket-aide/backend/internal/chat"
	"github.com/dlddu/pocket-aide/backend/internal/db"
)

// monitorPlatform is session-platform's monitor view and lane read as this app
// sees them. Both are served on the real paths with the real shapes, so what is
// stubbed is the pod behind them and nothing about the contract.
type monitorPlatform struct {
	// view is the body answered for the monitor view, by platform session id.
	view map[string]string
	// status, when set for a session, is answered instead of a view.
	status map[string]int
	// laneRead is the body answered for a lane read, by the receipt asked for.
	laneRead map[string]string
	// laneStatus is answered instead, by receipt.
	laneStatus map[string]int
	// reads is every lane read that was made, as "<lane>/<ticket>", so a test
	// can show the panel's own read never touched the conversation.
	reads []string
	paths []string
}

func newMonitorPlatform() *monitorPlatform {
	return &monitorPlatform{
		view: map[string]string{}, status: map[string]int{},
		laneRead: map[string]string{}, laneStatus: map[string]int{},
	}
}

func (p *monitorPlatform) Do(_ context.Context, method, path string, body []byte) (int, []byte, error) {
	p.paths = append(p.paths, method+" "+path)
	switch {
	case method == http.MethodGet && strings.HasSuffix(path, "/work/monitor"):
		id, _ := url.PathUnescape(strings.TrimSuffix(strings.TrimPrefix(path, "/sessions/"), "/work/monitor"))
		if s, ok := p.status[id]; ok {
			return s, []byte(`{"error":"no"}`), nil
		}
		answer, ok := p.view[id]
		if !ok {
			return http.StatusNotFound, []byte(`{"error":"no such session"}`), nil
		}
		return http.StatusOK, []byte(answer), nil
	case method == http.MethodPost && strings.HasSuffix(path, "/read"):
		var req struct {
			Lane   string `json:"lane"`
			Ticket string `json:"ticket"`
			Offset int64  `json:"offset"`
		}
		_ = json.Unmarshal(body, &req)
		p.reads = append(p.reads, req.Lane+"/"+req.Ticket)
		if s, ok := p.laneStatus[req.Ticket]; ok {
			return s, []byte(`{"error":"no"}`), nil
		}
		answer, ok := p.laneRead[req.Ticket]
		if !ok {
			return http.StatusNotFound, []byte(`{"error":"no such receipt"}`), nil
		}
		return http.StatusOK, []byte(answer), nil
	}
	return http.StatusNotFound, nil, nil
}

func monitorEngine(t *testing.T) (*chat.Store, *chat.Engine, *monitorPlatform) {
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
	platform := newMonitorPlatform()
	engine := chat.NewEngine(store, platform, nil)
	t.Cleanup(engine.Wait)
	return store, engine, platform
}

// A paired monitor with one of each kind of handed-over request, plus one
// finished turn in its recent activity.
const monitorPairedView = `{
  "paired": true,
  "lane": {"observed": true, "epoch": "e7", "working": true, "finished": 12},
  "queue": {
    "durable": true,
    "notices": [
      {"turn_id": 41, "task_id": "t-a", "source_id": "req-1", "state": "delivered",
       "outcome": "lost_with_lane_restart", "attempts": 2, "recorded_at": "2026-12-03T00:00:00Z"},
      {"turn_id": 42, "task_id": "t-a", "source_id": "req-2", "state": "pending",
       "outcome": "waiting", "attempts": 1},
      {"turn_id": 43, "task_id": "t-b", "source_id": "req-3", "state": "delivered",
       "outcome": "unobserved", "attempts": 1},
      {"turn_id": 44, "task_id": "t-b", "source_id": "req-4", "state": "delivered",
       "outcome": "running", "seq": 9, "attempts": 1}
    ],
    "waiting": 1, "in_flight": 1, "lost": 1, "total": 4, "truncated": true
  },
  "activity": {
    "scope": "this_lane_run", "observed": true,
    "turns": [
      {"ticket": "e7-9", "state": "running", "seq": 9, "queued_at": "2026-12-03T00:01:00Z",
       "started_at": "2026-12-03T00:02:00Z"},
      {"ticket": "e7-8", "state": "done", "seq": 8, "status": "error",
       "queued_at": "2026-12-03T00:00:00Z", "ended_at": "2026-12-03T00:00:30Z"}
    ],
    "kept": 4, "truncated": false
  }
}`

func monitorRequest(t *testing.T, view chat.MonitorView, requestID string) chat.MonitorRequest {
	t.Helper()
	for _, row := range view.Requests {
		if row.RequestID == requestID {
			return row
		}
	}
	t.Fatalf("request %q is not in %+v", requestID, view.Requests)
	return chat.MonitorRequest{}
}

// A conversation whose session runs one lane has no separate monitor. The app
// is told that, rather than being handed an empty queue — which would read as a
// monitor that has caught up, and there is no monitor at all.
func TestMonitor_ASingleLaneSessionIsNotACaughtUpMonitor(t *testing.T) {
	store, engine, platform := monitorEngine(t)
	bindSession(t, store, 1, "s-single")
	platform.view["s-single"] = `{"paired": false}`

	view, err := engine.Monitor(context.Background(), 1)
	if err != nil {
		t.Fatal(err)
	}
	if view.Paired {
		t.Fatal("a single-lane session was reported as running a monitor")
	}
	if view.Lane != nil || view.Counts != nil || view.Activity != nil || view.Requests != nil {
		t.Fatalf("a conversation with no monitor answered about one: %+v", view)
	}
	if view.SessionID != "s-single" {
		t.Errorf("the answer names session %q, wanted the conversation's own", view.SessionID)
	}
}

// A conversation with no platform session yet is the same answer, and not an
// error: there is no monitor because there is no session.
func TestMonitor_NoSessionYetIsNotAnError(t *testing.T) {
	_, engine, _ := monitorEngine(t)

	view, err := engine.Monitor(context.Background(), 1)
	if err != nil {
		t.Fatal(err)
	}
	if view.Paired || view.SessionID != "" {
		t.Fatalf("a conversation with no session: %+v", view)
	}
}

// The three readings of one handed-over request stay three readings, and the
// two the app must never draw as progress are flagged here once rather than
// re-derived by every screen.
func TestMonitor_EachHandedOverRequestKeepsItsOwnReading(t *testing.T) {
	store, engine, platform := monitorEngine(t)
	bindSession(t, store, 1, "s-pair")
	platform.view["s-pair"] = monitorPairedView

	view, err := engine.Monitor(context.Background(), 1)
	if err != nil {
		t.Fatal(err)
	}
	if !view.Paired {
		t.Fatal("a paired session was reported as unpaired")
	}
	lost := monitorRequest(t, view, "req-1")
	if !lost.Lost || lost.Unobserved {
		t.Errorf("the prompt that went with a previous run: %+v", lost)
	}
	if lost.Attempts != 2 {
		t.Errorf("attempts = %d, want the second try to be visible as one", lost.Attempts)
	}
	waiting := monitorRequest(t, view, "req-2")
	if waiting.Lost || waiting.Unobserved || waiting.Outcome != chat.MonitorOutcomeWaiting {
		t.Errorf("the request nothing has taken: %+v", waiting)
	}
	unobserved := monitorRequest(t, view, "req-3")
	if !unobserved.Unobserved || unobserved.Lost {
		t.Errorf("the request the platform could not ask about: %+v", unobserved)
	}
	running := monitorRequest(t, view, "req-4")
	if running.Lost || running.Unobserved {
		t.Errorf("a request the monitor is running was flagged as lost or unknown: %+v", running)
	}
	if running.Turn != 9 {
		t.Errorf("the turn it became = %d, want 9 — that is how a request lines up with the log",
			running.Turn)
	}
	if view.Counts == nil {
		t.Fatal("the answer carried no counts for the summary line")
	}
	if *view.Counts != (chat.MonitorCounts{Waiting: 1, Running: 1, Lost: 1, Unknown: 1, Total: 4}) {
		t.Errorf("counts = %+v, want one of each and four in total", *view.Counts)
	}
	if !view.Truncated {
		t.Error("a queue the platform showed as a window lost that fact")
	}
}

// An unreachable monitor is not a resting one. Every part of the answer that
// depends on it says it was not observed, and the reason travels so a person is
// not told a stalled monitor is idle.
func TestMonitor_AnUnreachableMonitorIsNotARestingOne(t *testing.T) {
	store, engine, platform := monitorEngine(t)
	bindSession(t, store, 1, "s-quiet")
	platform.view["s-quiet"] = `{
	  "paired": true,
	  "lane": {"observed": false, "unobserved": "the monitor lane answered 503: nope"},
	  "queue": {"durable": true, "notices": [
	    {"turn_id": 7, "task_id": "t-a", "source_id": "req-1", "state": "delivered",
	     "outcome": "unobserved", "attempts": 1}
	  ], "total": 1},
	  "activity": {"scope": "this_lane_run", "observed": false,
	    "unobserved": "the monitor lane answered 503: nope", "turns": []}
	}`

	view, err := engine.Monitor(context.Background(), 1)
	if err != nil {
		t.Fatal(err)
	}
	if view.Lane == nil || view.Lane.Observed {
		t.Fatalf("an unreachable monitor was reported as observed: %+v", view.Lane)
	}
	if view.Lane.Working {
		t.Error("an unreachable monitor was reported as working")
	}
	if view.Lane.Unobserved == "" {
		t.Error("the reason the monitor was not observed did not reach the app")
	}
	if view.Activity == nil || view.Activity.Observed || view.Activity.Unobserved == "" {
		t.Fatalf("the activity of an unreachable monitor: %+v", view.Activity)
	}
	if len(view.Activity.Turns) != 0 {
		t.Errorf("an unread activity carried %d turns, want none", len(view.Activity.Turns))
	}
	// Still paired. The pair exists; it is the observation that is missing, and
	// reporting it as unpaired would hide a broken monitor behind "there is
	// none".
	if !view.Paired {
		t.Error("a paired session whose monitor would not answer was reported as unpaired")
	}
	if view.Counts == nil || view.Counts.Unknown != 1 || view.Counts.Waiting != 0 {
		t.Errorf("counts = %+v, want the row counted as unknown and not as waiting", view.Counts)
	}
}

// The activity list is this run's and says so. An empty list after a restart is
// not a quiet monitor, and the flag is what stops the app drawing it as one.
func TestMonitor_ActivityIsThisRunsAndNewestFirst(t *testing.T) {
	store, engine, platform := monitorEngine(t)
	bindSession(t, store, 1, "s-pair")
	platform.view["s-pair"] = monitorPairedView

	view, err := engine.Monitor(context.Background(), 1)
	if err != nil {
		t.Fatal(err)
	}
	if view.Activity == nil || !view.Activity.ThisRunOnly {
		t.Fatalf("the activity did not say it covers only this run: %+v", view.Activity)
	}
	if !view.Activity.Observed || len(view.Activity.Turns) != 2 {
		t.Fatalf("the activity = %+v, want the two turns the monitor listed", view.Activity)
	}
	if view.Activity.Turns[0].Turn != 9 {
		t.Errorf("the first turn shown = %d, want the newest", view.Activity.Turns[0].Turn)
	}
	running := view.Activity.Turns[0]
	if running.Ended || running.Failed {
		t.Errorf("a running turn was shown as ended: %+v", running)
	}
	failed := view.Activity.Turns[1]
	if !failed.Ended || !failed.Failed || failed.Status != "error" {
		t.Errorf("a turn that ended badly = %+v, want ended and failed with its status", failed)
	}
	if failed.Receipt != "e7-8" {
		t.Errorf("the receipt = %q, want the platform's own id for that turn", failed.Receipt)
	}
	if view.Activity.Kept != 4 {
		t.Errorf("kept = %d, want what the monitor still holds", view.Activity.Kept)
	}
}

// Reading where the monitor stands never reads the monitor's conversation. That
// read can restore a snapshot, so a panel that did it on open would wake a
// session every time somebody glanced at the chat tab.
func TestMonitor_ThePanelsReadNeverTouchesTheConversation(t *testing.T) {
	store, engine, platform := monitorEngine(t)
	bindSession(t, store, 1, "s-pair")
	platform.view["s-pair"] = monitorPairedView

	if _, err := engine.Monitor(context.Background(), 1); err != nil {
		t.Fatal(err)
	}
	if len(platform.reads) != 0 {
		t.Fatalf("the panel's read opened the monitor's conversation: %v", platform.reads)
	}
	for _, path := range platform.paths {
		if !strings.HasSuffix(path, "/work/monitor") {
			t.Errorf("the panel's read also called %q", path)
		}
	}
}

// The two refusals are the ones the task panel already knows, so the app needs
// no second set of strings for one fact. Neither is an unpaired answer.
func TestMonitor_UnsupportedAndUnavailableAreNotUnpairedAnswers(t *testing.T) {
	store, engine, platform := monitorEngine(t)
	bindSession(t, store, 1, "s-pair")

	for status, want := range map[int]error{
		http.StatusNotImplemented: chat.ErrTasksUnsupported,
		http.StatusNotFound:       chat.ErrTasksUnsupported,
		http.StatusConflict:       chat.ErrTasksUnavailable,
	} {
		platform.status["s-pair"] = status
		view, err := engine.Monitor(context.Background(), 1)
		if !errors.Is(err, want) {
			t.Errorf("platform %d = %v, want %v", status, err, want)
		}
		if view.Paired {
			t.Errorf("platform %d answered as a paired monitor", status)
		}
	}
	platform.status["s-pair"] = http.StatusInternalServerError
	if _, err := engine.Monitor(context.Background(), 1); err == nil {
		t.Error("a platform fault was answered as a monitor view")
	}
}

// One turn's log is the monitor's own account of it, read on the monitor lane
// and asked for by receipt.
func TestMonitorLog_IsTheMonitorsOwnAccountOfThatTurn(t *testing.T) {
	store, engine, platform := monitorEngine(t)
	bindSession(t, store, 1, "s-pair")
	platform.laneRead["e7-8"] = `{
	  "payload": "", "nextOffset": 120,
	  "turn": {"ticket": "e7-8", "epoch": "e7", "seq": 8, "state": "done",
	           "status": "error", "ended_at": "2026-12-03T00:00:30Z",
	           "final_answer": "작업 t-a 의 CI 가 실패해서 다음 회차에 다시 봅니다"}
	}`

	log, err := engine.MonitorLog(context.Background(), 1, "e7-8")
	if err != nil {
		t.Fatal(err)
	}
	if log.Receipt != "e7-8" || log.Turn != 8 || log.Run != "e7" {
		t.Errorf("the log names %+v, want that receipt's own turn and run", log)
	}
	if !log.Ended || !log.Failed || log.Status != "error" {
		t.Errorf("a turn that ended badly = %+v, want ended and failed", log)
	}
	if log.Partial {
		t.Error("a turn that ended was marked as still changing")
	}
	if !strings.Contains(log.Answer, "다음 회차에 다시 봅니다") {
		t.Errorf("the answer = %q, want what the monitor wrote", log.Answer)
	}
	if len(platform.reads) != 1 || platform.reads[0] != "monitor/e7-8" {
		t.Fatalf("the log read = %v, want one read of the monitor lane by that receipt",
			platform.reads)
	}
}

// A receipt this run no longer has is its own answer. The log went with the
// monitor's restart; the request it belonged to may well still be owed, so this
// must not read as the work having vanished.
func TestMonitorLog_AReceiptFromAGoneRunIsItsOwnAnswer(t *testing.T) {
	store, engine, platform := monitorEngine(t)
	bindSession(t, store, 1, "s-pair")
	platform.laneRead["e6-3"] = `{"payload": "", "turn": {"ticket": "e6-3", "state": "unknown_run"}}`
	platform.laneRead["e7-1"] = `{"payload": "", "turn": {"ticket": "e7-1", "state": "absent"}}`
	platform.laneRead["e7-2"] = `{"payload": "", "nextOffset": 4}`

	for _, receipt := range []string{"e6-3", "e7-1", "e7-2", "nope"} {
		if _, err := engine.MonitorLog(context.Background(), 1, receipt); !errors.Is(err, chat.ErrMonitorTurnUnknown) {
			t.Errorf("receipt %q = %v, want %v", receipt, err, chat.ErrMonitorTurnUnknown)
		}
	}
	if _, err := engine.MonitorLog(context.Background(), 1, "  "); !errors.Is(err, chat.ErrMonitorReceiptInvalid) {
		t.Errorf("a request naming no turn = %v, want %v", err, chat.ErrMonitorReceiptInvalid)
	}
}

// A turn with no final answer — still running, or ended badly — shows no
// answer at all rather than the lane's scrollback. The payload the platform
// sends beside a receipt is every turn of the run from offset 0, prompts
// included, so showing it would put the monitor's whole run (and the parent's
// handed-over words) in one turn's log.
func TestMonitorLog_ATurnWithNoFinalAnswerShowsNoScrollback(t *testing.T) {
	store, engine, platform := monitorEngine(t)
	bindSession(t, store, 1, "s-pair")
	scrollback, err := json.Marshal("\x1esession-platform agent: input seq=1\n부모가 넘긴 첫 요청\n" +
		"\x1esession-platform agent: output seq=1\n앞 회차의 답\n" +
		"\x1esession-platform agent: output seq=9\n작업을 훑고 있어요\n")
	if err != nil {
		t.Fatal(err)
	}
	platform.laneRead["e7-9"] = `{
	  "payload": ` + string(scrollback) + `,
	  "turn": {"ticket": "e7-9", "epoch": "e7", "seq": 9, "state": "running"}
	}`
	platform.laneRead["e7-8"] = `{
	  "payload": ` + string(scrollback) + `,
	  "turn": {"ticket": "e7-8", "epoch": "e7", "seq": 8, "state": "done",
	    "status": "error", "ended_at": "2026-12-09T00:00:00Z"}
	}`

	running, err := engine.MonitorLog(context.Background(), 1, "e7-9")
	if err != nil {
		t.Fatal(err)
	}
	if running.Ended || !running.Partial {
		t.Errorf("a running turn = %+v, want not ended and marked as still changing", running)
	}
	if running.Failed {
		t.Error("a turn that has not ended was shown as failed")
	}
	failed, err := engine.MonitorLog(context.Background(), 1, "e7-8")
	if err != nil {
		t.Fatal(err)
	}
	if !failed.Ended || !failed.Failed {
		t.Errorf("a turn that ended badly = %+v, want ended and failed", failed)
	}
	for _, log := range []chat.MonitorLog{running, failed} {
		if log.Answer != "" {
			t.Errorf("turn %d answered with the lane's scrollback: %q", log.Turn, log.Answer)
		}
	}
}

// One user's monitor is never read through another user's request: the session
// comes from the caller's own conversation row, so a second user with no
// session of their own gets their own answer and not the first one's.
func TestMonitor_IsScopedToTheCallersOwnConversation(t *testing.T) {
	store, engine, platform := monitorEngine(t)
	bindSession(t, store, 1, "s-pair")
	platform.view["s-pair"] = monitorPairedView

	view, err := engine.Monitor(context.Background(), 2)
	if err != nil {
		t.Fatal(err)
	}
	if view.SessionID != "" || view.Paired {
		t.Fatalf("a second user read the first user's monitor: %+v", view)
	}
	if _, err := engine.MonitorLog(context.Background(), 2, "e7-8"); !errors.Is(err, chat.ErrMonitorTurnUnknown) {
		t.Errorf("a second user's log read = %v, want it to find nothing", err)
	}
	if len(platform.reads) != 0 {
		t.Fatalf("a second user's read reached the first one's lane: %v", platform.reads)
	}
}

// What the monitor did in one turn, step by step — and the boundary that makes
// it safe to show: the platform publishes its own sentences and the tools'
// display names, and this route relays exactly those.
func TestMonitorLog_RelaysTheStepsThePlatformPublishesAndNothingElse(t *testing.T) {
	store, engine, platform := monitorEngine(t)
	bindSession(t, store, 1, "s-pair")
	platform.laneRead["e7-9"] = `{
	  "payload": "", "nextOffset": 120,
	  "turn": {"ticket": "e7-9", "epoch": "e7", "seq": 9, "state": "running",
	    "events": [
	      {"kind": "message", "text": "테스트를 돌리고 있어요", "at": "t1"},
	      {"kind": "tool", "tool": "k3s.pod_list", "status": "started", "at": "t2"},
	      {"kind": "tool", "tool": "skills.read_skill", "status": "failed", "at": "t3"},
	      {"kind": "message", "text": "앞부분만", "truncated": true, "at": "t4"},
	      {"kind": "message", "text": "   ", "at": "t5"},
	      {"kind": "tool", "tool": "", "status": "started", "at": "t6"},
	      {"kind": "reasoning", "text": "secret thoughts", "at": "t7"}
	    ],
	    "events_dropped": 3, "events_collected": true}
	}`

	log, err := engine.MonitorLog(context.Background(), 1, "e7-9")
	if err != nil {
		t.Fatal(err)
	}
	if !log.Collected {
		t.Fatal("a recorded turn arrived as not collected")
	}
	if log.Dropped != 3 {
		t.Errorf("dropped = %d, want the platform's 3", log.Dropped)
	}
	got := make([]string, 0, len(log.Steps))
	for _, step := range log.Steps {
		switch step.Kind {
		case chat.MonitorStepMessage:
			got = append(got, "message:"+step.Text)
		case chat.MonitorStepTool:
			got = append(got, "tool:"+step.Tool+":"+step.Status)
		default:
			t.Errorf("a relayed step of unknown kind %q", step.Kind)
		}
	}
	want := []string{
		"message:테스트를 돌리고 있어요",
		"tool:k3s.pod_list:started",
		"tool:skills.read_skill:failed",
		"message:앞부분만",
	}
	if strings.Join(got, "\n") != strings.Join(want, "\n") {
		t.Fatalf("steps =\n%s\nwant\n%s", strings.Join(got, "\n"), strings.Join(want, "\n"))
	}
	if !log.Steps[3].Truncated {
		t.Error("a cut sentence arrived as a whole one")
	}
	// A kind this app does not draw, a blank sentence and an unnamed tool are
	// dropped rather than relayed as rows a person cannot read. The reasoning
	// the fixture carried is one of them, and it must not reach the app at all.
	encoded, err := json.Marshal(log.Steps)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(encoded), "secret thoughts") {
		t.Errorf("the relayed steps carry the model's reasoning: %s", encoded)
	}
}

// A turn the platform never recorded is "cannot be determined", not a turn in
// which nothing happened. The flag travels so the screen can say which.
func TestMonitorLog_AnUnrecordedTurnIsNotAQuietTurn(t *testing.T) {
	store, engine, platform := monitorEngine(t)
	bindSession(t, store, 1, "s-pair")
	platform.laneRead["e7-1"] = `{
	  "payload": "", "turn": {"ticket": "e7-1", "epoch": "e7", "seq": 1, "state": "done",
	    "ended_at": "2026-12-04T00:00:00Z", "final_answer": "다 봤어요"}
	}`

	log, err := engine.MonitorLog(context.Background(), 1, "e7-1")
	if err != nil {
		t.Fatal(err)
	}
	if log.Collected {
		t.Error("a turn the platform did not record arrived as collected")
	}
	if len(log.Steps) != 0 {
		t.Errorf("an unrecorded turn carried %d steps", len(log.Steps))
	}
	// What the turn did say is still there — the missing part is the step list,
	// not the turn.
	if log.Answer != "다 봤어요" {
		t.Errorf("the answer = %q, want what the monitor wrote", log.Answer)
	}
}

// A platform pod that has not restarted onto the 2026-12-13 image still names
// its queue rows "handovers". They are the same review answer notices and are
// read as such, not dropped as an empty queue.
func TestMonitor_AnOldPodsHandoversAreReadAsNotices(t *testing.T) {
	store, engine, platform := monitorEngine(t)
	bindSession(t, store, 1, "s-old")
	platform.view["s-old"] = strings.Replace(monitorPairedView, `"notices": [`, `"handovers": [`, 1)

	view, err := engine.Monitor(context.Background(), 1)
	if err != nil {
		t.Fatal(err)
	}
	if len(view.Requests) != 4 {
		t.Fatalf("an old pod's rows = %+v", view.Requests)
	}
	if row := monitorRequest(t, view, "req-1"); !row.Lost {
		t.Errorf("an old pod's lost row = %+v", row)
	}
}
