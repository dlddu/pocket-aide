package chat_test

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"

	"github.com/dlddu/pocket-aide/backend/internal/chat"
	"github.com/dlddu/pocket-aide/backend/internal/db"
)

// workPlatform is session-platform's read-only work task route as the engine
// sees it. It pages by id the way the platform does, so a test reads pages
// rather than one canned answer, and it records which sessions were asked for
// so a test can show one user's read never reaches another's session.
type workPlatform struct {
	rows map[string][]workRow // platform session id -> its tasks, in id order
	// status, when set for a session, is answered instead of a page.
	status map[string]int
	asked  []string
	// paths is every path that was asked for, so a test can show the engine
	// stopped calling a route that no longer exists.
	paths []string
	// stuckCursor makes every page answer the same cursor, as a misbehaving
	// platform would.
	stuckCursor bool
	pages       int
}

// workRow is one task as the platform's page carries it: the agreed task, its
// turn count, its latest turn and whether it came from the retired ledger.
type workRow struct {
	Observation        *chat.TaskObservation
	ID                 string
	Title              string
	Status             string
	Description        *string
	CompletionCriteria *string
	TurnsTotal         int64
	Migrated           bool
	Latest             *workLatest
	// UpdatedAt is when the platform's record says this task last moved, and
	// nil is a row whose record does not say — which is what a task migrated
	// from the retired ledger honestly carries.
	UpdatedAt *string
}

type workLatest struct {
	ID          int64
	Request     *string
	Explanation *string
	Question    *string
	Choices     []chat.TaskChoice
	StartedAt   *string
	EndedAt     *string
}

func newWorkPlatform() *workPlatform {
	return &workPlatform{rows: map[string][]workRow{}, status: map[string]int{}}
}

func (p *workPlatform) Do(_ context.Context, method, path string, _ []byte) (int, []byte, error) {
	p.paths = append(p.paths, method+" "+path)
	if method != http.MethodGet || !strings.Contains(path, "/work/tasks") {
		return http.StatusNotFound, nil, nil
	}
	raw := strings.TrimPrefix(path, "/sessions/")
	id, query, _ := strings.Cut(raw, "/work/tasks?")
	id, _ = url.PathUnescape(id)
	p.asked = append(p.asked, id)
	if s, ok := p.status[id]; ok {
		return s, []byte(`{"error":"no"}`), nil
	}
	values, _ := url.ParseQuery(query)
	limit := 100
	if v := values.Get("limit"); v != "" {
		_, _ = fmt.Sscanf(v, "%d", &limit)
	}
	after := values.Get("after_id")

	// The platform's page carries the whole latest turn, so the fixture does
	// too — including the long response, which is exactly the field the panel
	// must not start shipping to the app.
	type outTurn struct {
		ID          int64             `json:"id"`
		Request     *string           `json:"request"`
		Instruction *string           `json:"instruction"`
		Response    *string           `json:"response"`
		Explanation *string           `json:"explanation"`
		Question    *string           `json:"question"`
		Choices     []chat.TaskChoice `json:"choices"`
		StartedAt   *string           `json:"started_at"`
		EndedAt     *string           `json:"ended_at"`
	}
	type outTask struct {
		ID                 string  `json:"id"`
		Title              string  `json:"title"`
		Description        *string `json:"description"`
		CompletionCriteria *string `json:"completion_criteria"`
		Status             string  `json:"status"`
		UpdatedAt          *string `json:"updated_at"`
	}
	type outRow struct {
		Observation *chat.TaskObservation `json:"monitor_observation,omitempty"`
		Task        outTask               `json:"task"`
		TurnsTotal  int64                 `json:"turns_total"`
		LatestTurn  *outTurn              `json:"latest_turn,omitempty"`
		Migrated    bool                  `json:"migrated,omitempty"`
	}
	page := struct {
		Tasks      []outRow `json:"tasks"`
		NextCursor string   `json:"next_cursor"`
	}{Tasks: []outRow{}}

	p.pages++
	for _, row := range p.rows[id] {
		if after != "" && row.ID <= after {
			continue
		}
		if len(page.Tasks) == limit {
			page.NextCursor = page.Tasks[len(page.Tasks)-1].Task.ID
			break
		}
		out := outRow{
			Observation: row.Observation,
			Task: outTask{
				ID: row.ID, Title: row.Title, Status: row.Status,
				Description: row.Description, CompletionCriteria: row.CompletionCriteria,
				UpdatedAt: row.UpdatedAt,
			},
			TurnsTotal: row.TurnsTotal, Migrated: row.Migrated,
		}
		if row.Latest != nil {
			out.LatestTurn = &outTurn{
				ID: row.Latest.ID, Request: row.Latest.Request,
				Instruction: str("세션에 전달한 지시 " + row.ID),
				Response:    str(strings.Repeat("세션이 스스로 쓴 아주 긴 원문 답 ", 200)),
				Explanation: row.Latest.Explanation, Question: row.Latest.Question,
				Choices: row.Latest.Choices, StartedAt: row.Latest.StartedAt, EndedAt: row.Latest.EndedAt,
			}
		}
		page.Tasks = append(page.Tasks, out)
	}
	if p.stuckCursor {
		page.NextCursor = after
		if page.NextCursor == "" {
			page.NextCursor = "stuck"
		}
	}
	body, _ := json.Marshal(page)
	return http.StatusOK, body, nil
}

// workEngine is a chat engine over the work platform, with each user's
// conversation already bound to its own platform session.
func workEngine(t *testing.T) (*chat.Store, *chat.Engine, *workPlatform) {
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
	platform := newWorkPlatform()
	engine := chat.NewEngine(store, platform, nil)
	t.Cleanup(engine.Wait)
	return store, engine, platform
}

// bindSession gives userID's conversation a platform session id.
func bindSession(t *testing.T, store *chat.Store, userID int64, sessionID string) {
	t.Helper()
	conv, err := store.Conversation(context.Background(), userID)
	if err != nil {
		t.Fatal(err)
	}
	if err := store.SetPlatform(context.Background(), userID, conv.ID, sessionID, 0); err != nil {
		t.Fatal(err)
	}
}

func str(s string) *string { return &s }

// legacyBlockedStatus is what a work record written before "blocked" and
// "review" became one judgment status holds, and what a writer that has not
// caught up still produces. The package exports no constant for it on purpose
// — nothing may build a count or a chip from it — so the tests that stand for
// an old record spell the wire value out.
const legacyBlockedStatus = "blocked"

func row(id, status string) workRow {
	return workRow{ID: id, Title: "작업 " + id, Status: status}
}

// rowAt is a task whose record says when it last moved. The stamp is written
// the way the platform writes it — RFC3339, to the second — because that
// precision is what makes equal stamps ordinary rather than exotic.
func rowAt(id, status, updatedAt string) workRow {
	r := row(id, status)
	r.UpdatedAt = str(updatedAt)
	return r
}

// taskIDs is the answer's order as a list of ids, so an assertion can state the
// order it expects instead of walking indexes.
func taskIDs(list chat.TaskList) []string {
	ids := make([]string, 0, len(list.Tasks))
	for _, task := range list.Tasks {
		ids = append(ids, task.ID)
	}
	return ids
}

// taskByID finds one task in the answer, so an assertion names the task it is
// about rather than an index that shifts when the fixture grows.
func taskByID(t *testing.T, list chat.TaskList, id string) chat.Task {
	t.Helper()
	for _, task := range list.Tasks {
		if task.ID == id {
			return task
		}
	}
	t.Fatalf("task %q is not in %+v", id, list.Tasks)
	return chat.Task{}
}

// The whole read side in one test: the panel walks every page of its own
// session's work records, carries the agreed task fields the ledger page could
// not hold, and counts by status.
func TestTasks_CarryTheAgreedModelAndWalkEveryPage(t *testing.T) {
	store, engine, platform := workEngine(t)
	bindSession(t, store, 1, "sess-1")
	rows := []workRow{}
	for i := 0; i < 150; i++ {
		rows = append(rows, row(fmt.Sprintf("t%03d", i), chat.TaskStatusRunning))
	}
	rows[0].Observation = &chat.TaskObservation{TurnID: 42, Owner: "worker", Evidence: "CI 접수 확인", Next: "CI 종료 뒤 결과 확인", ObservedAt: "2026-12-01T00:00:00Z"}
	rows[0].Description = str("무엇을 why")
	rows[0].CompletionCriteria = str("머지되면 끝")
	rows[0].TurnsTotal = 3
	rows[0].Migrated = true
	// A record written before the fold. It is a review task to the panel.
	rows[1].Status = legacyBlockedStatus
	platform.rows["sess-1"] = rows

	list, err := engine.Tasks(context.Background(), 1)
	if err != nil {
		t.Fatalf("tasks: %v", err)
	}
	if len(list.Tasks) != 150 || list.Truncated {
		t.Fatalf("tasks = %d truncated=%v, want the whole walk", len(list.Tasks), list.Truncated)
	}
	if list.Tasks[0].Observation == nil || *list.Tasks[0].Observation != *rows[0].Observation || list.Tasks[1].Observation != nil {
		t.Fatal("monitor evidence lost or crossed tasks")
	}
	if platform.pages < 2 {
		t.Fatalf("pages = %d, want more than one page walked", platform.pages)
	}
	first := taskByID(t, list, "t000")
	// The two fields the ledger page had nowhere to put. Without them a panel
	// could say work existed but never what the work was.
	if first.Description != "무엇을 why" || first.CompletionCriteria != "머지되면 끝" {
		t.Fatalf("task = %+v, want the agreed description and completion criteria", first)
	}
	if first.TurnsTotal != 3 || !first.Migrated {
		t.Fatalf("task = %+v, want the turn count and the carried-over flag", first)
	}
	if list.Counts[chat.TaskStatusReview] != 1 || list.Counts[chat.TaskStatusRunning] != 149 {
		t.Fatalf("counts = %v", list.Counts)
	}
	// Every status is a key even at zero, so the panel's filter chips do not
	// have to decide between "no such status" and "none of these".
	for _, s := range []string{chat.TaskStatusPlanned, chat.TaskStatusReview,
		chat.TaskStatusCompleted, chat.TaskStatusCancelled,
		chat.TaskStatusUnknown, chat.TaskStatusRunning} {
		if _, ok := list.Counts[s]; !ok {
			t.Fatalf("counts = %v, want %s present at zero", list.Counts, s)
		}
	}
	// It read the work route and never the ledger route the platform retired.
	for _, path := range platform.paths {
		if strings.Contains(path, "/ledger/") {
			t.Fatalf("the engine called a retired route: %s", path)
		}
	}
}

// Keyset pages are not a snapshot, so a retried page can repeat a row. The
// first sighting of an id wins; a second would show the task twice.
func TestTasks_DeduplicatesByTaskID(t *testing.T) {
	store, engine, platform := workEngine(t)
	bindSession(t, store, 1, "sess-1")
	platform.rows["sess-1"] = []workRow{
		row("t1", chat.TaskStatusRunning), row("t1", chat.TaskStatusCompleted),
		row("t2", chat.TaskStatusPlanned),
	}
	list, err := engine.Tasks(context.Background(), 1)
	if err != nil {
		t.Fatal(err)
	}
	if len(list.Tasks) != 2 {
		t.Fatalf("tasks = %+v, want the repeat dropped", list.Tasks)
	}
	if taskByID(t, list, "t1").Status != chat.TaskStatusRunning {
		t.Fatalf("the repeat replaced the first sighting: %+v", list.Tasks)
	}
}

// What the panel shows as "somebody is waiting" now comes from the task's
// latest turn, because that is where the agreed records keep it. A turn with
// words and no end is one somebody still owes an answer; started means the
// parent took it.
func TestTasks_WaitingComesFromTheLatestTurn(t *testing.T) {
	store, engine, platform := workEngine(t)
	bindSession(t, store, 1, "sess-1")
	waiting := row("t-waiting", chat.TaskStatusReview)
	waiting.Latest = &workLatest{ID: 7, Request: str("이거 해 줘"), Question: str("어디까지 할까요?")}
	running := row("t-running", chat.TaskStatusRunning)
	running.Latest = &workLatest{ID: 8, Request: str("저것도"), StartedAt: str("2026-11-20T00:00:00Z")}
	done := row("t-done", chat.TaskStatusCompleted)
	done.Latest = &workLatest{
		ID: 9, Request: str("끝난 말"),
		StartedAt: str("2026-11-20T00:00:00Z"), EndedAt: str("2026-11-20T01:00:00Z"),
	}
	quiet := row("t-quiet", chat.TaskStatusPlanned)
	platform.rows["sess-1"] = []workRow{done, quiet, running, waiting}

	list, err := engine.Tasks(context.Background(), 1)
	if err != nil {
		t.Fatal(err)
	}
	w := taskByID(t, list, "t-waiting").Waiting
	if w == nil || w.TurnID != 7 || w.Running {
		t.Fatalf("waiting = %+v, want the open turn nobody has taken", w)
	}
	// The question is what the session is actually asking — the nearest thing
	// the agreed records have to the ledger's free-text reason.
	if w.Question != "어디까지 할까요?" || w.Request != "이거 해 줘" {
		t.Fatalf("waiting = %+v, want the words and the question", w)
	}
	if r := taskByID(t, list, "t-running").Waiting; r == nil || !r.Running {
		t.Fatalf("running = %+v, want the turn marked taken", r)
	}
	// A finished turn and a task with no turn at all are both "nothing
	// waiting", and neither gets a zeroed record that would read as "nothing
	// was ever asked here".
	if taskByID(t, list, "t-done").Waiting != nil {
		t.Fatal("a finished turn is shown as waiting")
	}
	if taskByID(t, list, "t-quiet").Waiting != nil {
		t.Fatal("a task with no turns is shown as waiting")
	}
}

// Only the latest turn's choices are current, and the turn they belong to
// travels with them — that turn id is what the platform checks a pick against.
func TestTasks_OfferedChoicesCarryTheirTurn(t *testing.T) {
	store, engine, platform := workEngine(t)
	bindSession(t, store, 1, "sess-1")
	offered := row("t-offer", chat.TaskStatusReview)
	offered.Latest = &workLatest{
		ID: 42, Request: str("리뷰 반영해 줘"), Question: str("어디까지?"),
		Choices: []chat.TaskChoice{
			{Label: "전부", RequestText: "코멘트 전부 반영해 줘"},
			{Label: "필수만", RequestText: "필수 코멘트만 반영해 줘"},
		},
	}
	bare := row("t-bare", chat.TaskStatusRunning)
	bare.Latest = &workLatest{ID: 43, Request: str("진행 중")}
	platform.rows["sess-1"] = []workRow{bare, offered}

	list, err := engine.Tasks(context.Background(), 1)
	if err != nil {
		t.Fatal(err)
	}
	got := taskByID(t, list, "t-offer")
	if len(got.Choices) != 2 || got.Choices[0].RequestText != "코멘트 전부 반영해 줘" {
		t.Fatalf("choices = %+v", got.Choices)
	}
	if got.ChoiceTurnID != 42 {
		t.Fatalf("choice_turn_id = %d, want the turn the choices were offered on", got.ChoiceTurnID)
	}
	// A turn offering none carries no turn id either: a bare id with no
	// choices would let a screen send a pick nothing offered.
	if bareTask := taskByID(t, list, "t-bare"); len(bareTask.Choices) != 0 || bareTask.ChoiceTurnID != 0 {
		t.Fatalf("a turn with no choices = %+v", bareTask)
	}
}

// The words shown above a set of choices are the words of the turn that
// offered them, projected from the page the panel already reads — no second
// call, no history page, and never another turn's.
//
// A choice means nothing on its own: a person reading "전부 반영해 줘" needs the
// request that went, what came of it, and what is being asked. The exchanges
// that hold all three start closed at the bottom of the pane, so the panel's
// own poll has to carry them.
func TestTasks_ChoiceTurnWordsComeFromTheTurnThatOfferedThem(t *testing.T) {
	store, engine, platform := workEngine(t)
	bindSession(t, store, 1, "sess-1")
	// A turn that offered sentences and said all three things, with the
	// padding the platform's own column can carry.
	offered := row("t-offer", chat.TaskStatusReview)
	offered.Latest = &workLatest{
		ID: 42, Request: str("  리뷰 반영해 줘  "),
		Explanation: str("  필수 코멘트 3건을 반영했고 2건은 의견이 갈려요.  "),
		Question:    str("  남은 2건은 어떻게 할까요?  "),
		Choices:     []chat.TaskChoice{{Label: "전부", RequestText: "둘 다 반영해 줘"}},
	}
	// A turn that offered sentences without saying anything itself. Nothing to
	// draw is not an empty frame.
	mute := row("t-mute", chat.TaskStatusReview)
	mute.Latest = &workLatest{
		ID: 50, Request: str("   "), Explanation: str(""),
		Choices: []chat.TaskChoice{{Label: "그대로", RequestText: "그대로 진행해 줘"}},
	}
	// A turn that said plenty and offered nothing. Its words have nothing on
	// screen to sit above, so they are not sent as a choice turn.
	quiet := row("t-quiet", chat.TaskStatusRunning)
	quiet.Latest = &workLatest{ID: 60, Request: str("이거 해 줘"), Question: str("되나요?")}
	platform.rows["sess-1"] = []workRow{offered, mute, quiet}

	list, err := engine.Tasks(context.Background(), 1)
	if err != nil {
		t.Fatal(err)
	}

	got := taskByID(t, list, "t-offer")
	if got.ChoiceTurn == nil {
		t.Fatal("the turn that offered the choices said nothing to the pane")
	}
	// The same turn as the choices, and its own three words.
	if got.ChoiceTurnID != 42 {
		t.Fatalf("choice_turn_id = %d", got.ChoiceTurnID)
	}
	if got.ChoiceTurn.Request != "리뷰 반영해 줘" {
		t.Fatalf("request = %q", got.ChoiceTurn.Request)
	}
	if got.ChoiceTurn.Explanation != "필수 코멘트 3건을 반영했고 2건은 의견이 갈려요." {
		t.Fatalf("explanation = %q", got.ChoiceTurn.Explanation)
	}
	if got.ChoiceTurn.Question != "남은 2건은 어떻게 할까요?" {
		t.Fatalf("question = %q", got.ChoiceTurn.Question)
	}
	if muted := taskByID(t, list, "t-mute"); muted.ChoiceTurn != nil {
		t.Fatalf("a turn with nothing to say sent an empty frame: %+v", muted.ChoiceTurn)
	}
	if q := taskByID(t, list, "t-quiet"); q.ChoiceTurn != nil {
		t.Fatalf("words with no choices under them were sent anyway: %+v", q.ChoiceTurn)
	}
	// One page, which is the one the panel polls anyway. Reading these three
	// words must not cost a turns route or a second task read.
	for _, path := range platform.paths {
		if strings.Contains(path, "/turns") {
			t.Fatalf("the panel read a task's turns to show the words above its choices: %v", platform.paths)
		}
	}
	// And the session's verbatim answer stays out of the answer entirely: it is
	// the long field, it is on screen when somebody opens the exchanges, and
	// shipping it per poll per task is what this projection exists to avoid.
	encoded, err := json.Marshal(list)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(encoded), "세션이 스스로 쓴 아주 긴 원문 답") {
		t.Fatal("the task list carried the session's verbatim response")
	}
	if strings.Contains(string(encoded), "세션에 전달한 지시") {
		t.Fatal("the task list carried the instruction, which nothing on the pane shows")
	}
}

// A turn can be finished and still be the one offering sentences. Nothing is
// then "waiting", and the words above the choices must come from that turn all
// the same — the pane used to have only the open turn to read them from, so a
// finished one left a person choosing with the question blank.
func TestTasks_ChoiceTurnSurvivesAFinishedTurn(t *testing.T) {
	store, engine, platform := workEngine(t)
	bindSession(t, store, 1, "sess-1")
	done := row("t-done", chat.TaskStatusReview)
	done.Latest = &workLatest{
		ID: 77, Request: str("고쳐 줘"), Question: str("이대로 머지할까요?"),
		Explanation: str("고쳤고 CI 는 초록이에요."),
		Choices:     []chat.TaskChoice{{Label: "머지", RequestText: "머지해 줘"}},
		StartedAt:   str("2026-11-26T00:00:00Z"), EndedAt: str("2026-11-26T00:10:00Z"),
	}
	platform.rows["sess-1"] = []workRow{done}

	list, err := engine.Tasks(context.Background(), 1)
	if err != nil {
		t.Fatal(err)
	}
	got := taskByID(t, list, "t-done")
	// Nothing is waiting — the turn ended.
	if got.Waiting != nil {
		t.Fatalf("a finished turn is shown as waiting: %+v", got.Waiting)
	}
	// And the choices still carry their turn's own words.
	if got.ChoiceTurn == nil || got.ChoiceTurn.Question != "이대로 머지할까요?" {
		t.Fatalf("choice turn = %+v", got.ChoiceTurn)
	}
	if got.ChoiceTurn.Explanation != "고쳤고 CI 는 초록이에요." || got.ChoiceTurn.Request != "고쳐 줘" {
		t.Fatalf("choice turn = %+v", got.ChoiceTurn)
	}
}

// A walk that stops at its page bound says so. A panel that silently dropped
// the tail would read as "this is all the work there is".
func TestTasks_UnfinishedWalkIsReportedTruncated(t *testing.T) {
	store, engine, platform := workEngine(t)
	bindSession(t, store, 1, "sess-1")
	platform.rows["sess-1"] = []workRow{row("t1", chat.TaskStatusRunning)}
	platform.stuckCursor = true
	list, err := engine.Tasks(context.Background(), 1)
	if err != nil {
		t.Fatal(err)
	}
	if !list.Truncated {
		t.Fatal("a cursor that never moves was reported as a finished walk")
	}
}

// A conversation no session has answered yet simply has no tasks — not an
// error, and not a reason to open a session.
func TestTasks_NoSessionYetIsAnEmptyList(t *testing.T) {
	_, engine, platform := workEngine(t)
	list, err := engine.Tasks(context.Background(), 1)
	if err != nil {
		t.Fatalf("tasks: %v", err)
	}
	if len(list.Tasks) != 0 || list.SessionID != "" {
		t.Fatalf("list = %+v, want an empty list for no session", list)
	}
	if len(platform.asked) != 0 {
		t.Fatalf("the platform was asked %v for a conversation with no session", platform.asked)
	}
}

// The three answers the panel must tell apart. Neither refusal may arrive as
// an empty list, which would claim there is no work.
func TestTasks_UnsupportedAndUnavailableAreNotEmptyLists(t *testing.T) {
	for _, tc := range []struct {
		name   string
		status int
		want   error
	}{
		{"a session type that keeps no work records", http.StatusNotImplemented, chat.ErrTasksUnsupported},
		{"a control plane without the route", http.StatusNotFound, chat.ErrTasksUnsupported},
		{"a session with no live pod", http.StatusConflict, chat.ErrTasksUnavailable},
	} {
		t.Run(tc.name, func(t *testing.T) {
			store, engine, platform := workEngine(t)
			bindSession(t, store, 1, "sess-1")
			platform.status["sess-1"] = tc.status
			if _, err := engine.Tasks(context.Background(), 1); !errors.Is(err, tc.want) {
				t.Fatalf("err = %v, want %v", err, tc.want)
			}
		})
	}
}

// A fault is an error, not an empty panel.
func TestTasks_PlatformFaultIsAnError(t *testing.T) {
	store, engine, platform := workEngine(t)
	bindSession(t, store, 1, "sess-1")
	platform.status["sess-1"] = http.StatusInternalServerError
	_, err := engine.Tasks(context.Background(), 1)
	if err == nil || errors.Is(err, chat.ErrTasksUnsupported) || errors.Is(err, chat.ErrTasksUnavailable) {
		t.Fatalf("err = %v, want a plain failure", err)
	}
}

// The session comes from the caller's own row, so one user's panel can never
// reach another's slot.
func TestTasks_ReadsOnlyTheCallersOwnSession(t *testing.T) {
	store, engine, platform := workEngine(t)
	bindSession(t, store, 1, "sess-1")
	bindSession(t, store, 2, "sess-2")
	platform.rows["sess-1"] = []workRow{row("mine", chat.TaskStatusRunning)}
	platform.rows["sess-2"] = []workRow{row("theirs", chat.TaskStatusRunning)}

	list, err := engine.Tasks(context.Background(), 1)
	if err != nil {
		t.Fatal(err)
	}
	if len(list.Tasks) != 1 || list.Tasks[0].ID != "mine" {
		t.Fatalf("tasks = %+v", list.Tasks)
	}
	for _, asked := range platform.asked {
		if asked != "sess-1" {
			t.Fatalf("user 1's read reached %q", asked)
		}
	}
}

// The answer names the session it came from, so a page that arrives after the
// conversation moved is discarded rather than shown under the new session.
func TestTasks_SessionIsIdentifiedInTheAnswer(t *testing.T) {
	store, engine, platform := workEngine(t)
	bindSession(t, store, 1, "sess-1")
	platform.rows["sess-1"] = []workRow{row("t1", chat.TaskStatusRunning)}
	list, err := engine.Tasks(context.Background(), 1)
	if err != nil {
		t.Fatal(err)
	}
	if list.SessionID != "sess-1" {
		t.Fatalf("session_id = %q", list.SessionID)
	}
}

// A status this app does not know is reported as unknown rather than guessed,
// so a newer platform cannot make the panel show a status it cannot render.
func TestTasks_UnknownStatusIsNotGuessed(t *testing.T) {
	store, engine, platform := workEngine(t)
	bindSession(t, store, 1, "sess-1")
	platform.rows["sess-1"] = []workRow{
		row("t1", "something-new"), row("t2", "  RUNNING  "), row("t3", ""),
	}
	list, err := engine.Tasks(context.Background(), 1)
	if err != nil {
		t.Fatal(err)
	}
	if taskByID(t, list, "t1").Status != chat.TaskStatusUnknown {
		t.Fatalf("an unknown status was guessed: %+v", list.Tasks)
	}
	// Case and padding are the platform's to write however it likes.
	if taskByID(t, list, "t2").Status != chat.TaskStatusRunning {
		t.Fatalf("a padded status was not normalised: %+v", list.Tasks)
	}
	if taskByID(t, list, "t3").Status != chat.TaskStatusUnknown {
		t.Fatalf("an empty status = %+v", list.Tasks)
	}
}

// Cancelled is carried through as itself. Only the explicit word converts —
// nothing near it does, and nothing is folded into completed, because the panel
// hides the two together and would otherwise be reporting abandoned work as
// delivered.
func TestTasks_CancelledIsItsOwnStatusAndOnlyTheExplicitWordConverts(t *testing.T) {
	store, engine, platform := workEngine(t)
	bindSession(t, store, 1, "sess-1")
	platform.rows["sess-1"] = []workRow{
		row("t1", "cancelled"), row("t2", "  CANCELLED  "), row("t3", "canceled"),
		row("t4", "cancelling"), row("t5", "completed"),
	}
	list, err := engine.Tasks(context.Background(), 1)
	if err != nil {
		t.Fatal(err)
	}
	if taskByID(t, list, "t1").Status != chat.TaskStatusCancelled {
		t.Fatalf("an explicit cancellation was not carried: %+v", list.Tasks)
	}
	// Case and padding are the platform's to write however it likes.
	if taskByID(t, list, "t2").Status != chat.TaskStatusCancelled {
		t.Fatalf("a padded cancellation was not normalised: %+v", list.Tasks)
	}
	// Neither the one-l American spelling nor the in-progress word is the
	// agreed status, and guessing either would put a task in an ending it was
	// never written into.
	for _, id := range []string{"t3", "t4"} {
		if got := taskByID(t, list, id).Status; got != chat.TaskStatusUnknown {
			t.Fatalf("%s status = %q, want unknown rather than a guessed cancellation", id, got)
		}
	}
	if taskByID(t, list, "t5").Status != chat.TaskStatusCompleted {
		t.Fatalf("completed was not left alone: %+v", list.Tasks)
	}
	// The two endings are counted apart, which is what lets the panel offer
	// either one back after hiding both.
	if list.Counts[chat.TaskStatusCancelled] != 2 || list.Counts[chat.TaskStatusCompleted] != 1 {
		t.Fatalf("counts = %v, want cancelled and completed counted separately", list.Counts)
	}
}

// A monitoring loop is not a task and never arrives as one: the parent's loops
// are a record of their own on the slot (platform AC-N10). The panel therefore
// has no kind filter, and a task whose details once said "monitor" is just a
// task — the filter that used to be here would now hide a person's work.
func TestTasks_NoMonitoringRowsArriveAsTasks(t *testing.T) {
	store, engine, platform := workEngine(t)
	bindSession(t, store, 1, "sess-1")
	platform.rows["sess-1"] = []workRow{
		row("t-work", chat.TaskStatusRunning), row("monitor-loop", chat.TaskStatusRunning),
	}
	list, err := engine.Tasks(context.Background(), 1)
	if err != nil {
		t.Fatal(err)
	}
	if len(list.Tasks) != 2 {
		t.Fatalf("tasks = %+v, want both — the platform sends no monitoring rows here", list.Tasks)
	}
}

// There is one status for work that is the person's to decide. A record the
// platform still writes as "blocked" and one written as "review" are the same
// status to the panel, counted once under one name, so the panel has one chip
// to press rather than two that mean the same thing.
func TestTasks_BlockedAndReviewAreOneJudgmentStatus(t *testing.T) {
	store, engine, platform := workEngine(t)
	bindSession(t, store, 1, "sess-1")
	old := row("t-old", legacyBlockedStatus)
	old.CompletionCriteria = str("권한이 생기면 끝")
	old.Latest = &workLatest{ID: 7, Request: str("권한을 줘"), Question: str("이 저장소 읽기를 열어 줄까요?")}
	platform.rows["sess-1"] = []workRow{
		old,
		row("t-new", chat.TaskStatusReview),
		row("t-running", chat.TaskStatusRunning),
	}

	list, err := engine.Tasks(context.Background(), 1)
	if err != nil {
		t.Fatal(err)
	}
	for _, id := range []string{"t-old", "t-new"} {
		if got := taskByID(t, list, id).Status; got != chat.TaskStatusReview {
			t.Fatalf("%s status = %q, want the one judgment status %q", id, got, chat.TaskStatusReview)
		}
	}
	if list.Counts[chat.TaskStatusReview] != 2 || list.Counts[chat.TaskStatusRunning] != 1 {
		t.Fatalf("counts = %v, want both judgment records under review once each", list.Counts)
	}
	// No second key for the same judgment: a panel that read one would draw a
	// chip nothing can be filtered to, and the two counts would not add up to
	// the list.
	if _, ok := list.Counts[legacyBlockedStatus]; ok {
		t.Fatalf("counts = %v, want no %q key", list.Counts, legacyBlockedStatus)
	}
	total := 0
	for _, n := range list.Counts {
		total += n
	}
	if total != len(list.Tasks) {
		t.Fatalf("counts %v sum to %d, want one count per task (%d)", list.Counts, total, len(list.Tasks))
	}
	// Why the old record was the person's is still on it. Folding the name
	// must not cost the evidence a person reads to act.
	carried := taskByID(t, list, "t-old")
	if carried.CompletionCriteria != "권한이 생기면 끝" ||
		carried.Waiting == nil || carried.Waiting.Question != "이 저장소 읽기를 열어 줄까요?" {
		t.Fatalf("the old record lost what it was waiting on: %+v", carried)
	}
}

// The fold is exactly one value wide. A status the records do not have is still
// unknown — reading it as review would tell a person a decision is theirs on no
// evidence at all — and case and padding are the platform's own column, not a
// different status.
func TestTasks_OnlyBlockedFolds(t *testing.T) {
	store, engine, platform := workEngine(t)
	bindSession(t, store, 1, "sess-1")
	platform.rows["sess-1"] = []workRow{
		row("t-pad", "  BLOCKED  "),
		row("t-future", "awaiting_something"),
		row("t-empty", ""),
		// Work that is not anybody's decision. A task written down and not yet
		// handed to a session waits under planned — including one waiting for an
		// approved slot to come free, which nobody is being asked about — and
		// work already under way, retries included, stays running. Neither is a
		// question for a person, so neither may arrive under the status that
		// means there is one.
		row("t-waiting-for-a-slot", chat.TaskStatusPlanned),
		row("t-under-way", chat.TaskStatusRunning),
	}

	list, err := engine.Tasks(context.Background(), 1)
	if err != nil {
		t.Fatal(err)
	}
	if got := taskByID(t, list, "t-pad").Status; got != chat.TaskStatusReview {
		t.Fatalf("padded status = %q, want %q", got, chat.TaskStatusReview)
	}
	for _, id := range []string{"t-future", "t-empty"} {
		if got := taskByID(t, list, id).Status; got != chat.TaskStatusUnknown {
			t.Fatalf("%s status = %q, want %q — an unknown status is not a decision", id, got, chat.TaskStatusUnknown)
		}
	}
	// The fold is one value wide in the other direction too: nothing but the
	// records' second name for a judgment may land on the judgment status.
	for id, want := range map[string]string{
		"t-waiting-for-a-slot": chat.TaskStatusPlanned,
		"t-under-way":          chat.TaskStatusRunning,
	} {
		if got := taskByID(t, list, id).Status; got != want {
			t.Fatalf("%s status = %q, want %q — waiting is not a decision to make", id, got, want)
		}
	}
	if list.Counts[chat.TaskStatusReview] != 1 || list.Counts[chat.TaskStatusUnknown] != 2 ||
		list.Counts[chat.TaskStatusPlanned] != 1 || list.Counts[chat.TaskStatusRunning] != 1 {
		t.Fatalf("counts = %v", list.Counts)
	}
}

// A retried page can repeat a row, and across a writer upgrade the two
// sightings can disagree on the name of the same judgment. The task is one row
// either way, under the one status — neither duplicated nor flipped by whichever
// sighting came last.
func TestTasks_ARepeatedRowUnderBothNamesIsOneReviewTask(t *testing.T) {
	store, engine, platform := workEngine(t)
	bindSession(t, store, 1, "sess-1")
	platform.rows["sess-1"] = []workRow{
		row("t-same", legacyBlockedStatus),
		row("t-same", chat.TaskStatusReview),
	}

	list, err := engine.Tasks(context.Background(), 1)
	if err != nil {
		t.Fatal(err)
	}
	if len(list.Tasks) != 1 || list.Tasks[0].Status != chat.TaskStatusReview {
		t.Fatalf("tasks = %+v, want one review task", list.Tasks)
	}
	if list.Counts[chat.TaskStatusReview] != 1 {
		t.Fatalf("counts = %v, want the repeat counted once", list.Counts)
	}
}

// receiptPlatform is the two routes a submission actually touches, in one fake:
// the read the panel polls and the write the request box performs. It applies
// the platform's own receipt rule — a stored request moves the task to
// `planned` **only when the stored status is `review`** — so a test can show
// what the fold does and does not reach.
type receiptPlatform struct {
	status map[string]string // task id -> the status the slot holds
	moved  []string          // task ids the receipt rule moved, in order
}

func (p *receiptPlatform) Do(_ context.Context, method, path string, _ []byte) (int, []byte, error) {
	switch {
	case method == http.MethodGet && strings.Contains(path, "/work/tasks?"):
		rows := []string{}
		for _, id := range []string{"t-legacy", "t-review"} {
			if s, ok := p.status[id]; ok {
				rows = append(rows, fmt.Sprintf(
					`{"task":{"id":%q,"title":"작업","status":%q},"turns_total":1}`, id, s))
			}
		}
		body := fmt.Sprintf(`{"tasks":[%s],"next_cursor":""}`, strings.Join(rows, ","))
		return http.StatusOK, []byte(body), nil
	case method == http.MethodPost && strings.Contains(path, "/review-answers"):
		rest := strings.TrimPrefix(path, "/sessions/")
		_, rest, _ = strings.Cut(rest, "/work/tasks/")
		taskID, _, _ := strings.Cut(rest, "/review-answers")
		if _, ok := p.status[taskID]; !ok {
			return http.StatusNotFound, []byte(`{"error":"no task"}`), nil
		}
		// The receipt is the platform's, in the same transaction as the turn,
		// and it keys off the status the slot holds — not off whatever a reader
		// folded that status into.
		if p.status[taskID] == TaskStatusReviewWire {
			p.status[taskID] = "planned"
			p.moved = append(p.moved, taskID)
		}
		return http.StatusCreated, []byte(
			`{"turn":{"id":7,"request":"이거 해 줘","origin":"app_request"},"replayed":false}`), nil
	}
	return http.StatusNotFound, nil, nil
}

// TaskStatusReviewWire is the wire value the receipt rule keys off. Spelled out
// rather than taken from the package so this fake stands for the platform
// rather than for us.
const TaskStatusReviewWire = "review"

// The fold and the submission receipt, together, on a record written before the
// fold. A legacy `blocked` task is shown as review, so the person can submit on
// it — and the receipt that would move a review task to `planned` is the
// platform's, keyed off the status the slot holds. The fold is a reader's
// display and does not reach it, so this task stays where the slot leaves it.
//
// That is the honest outcome, not a wish: the panel never shows a status the
// slot does not hold, and nothing here fabricates `planned` to make the screen
// match the diagram.
func TestTasks_FoldedLegacyBlockedDoesNotForgeTheServersReceipt(t *testing.T) {
	store, _, _ := workEngine(t)
	bindSession(t, store, 1, "sess-1")
	platform := &receiptPlatform{status: map[string]string{
		"t-legacy": legacyBlockedStatus, "t-review": TaskStatusReviewWire,
	}}
	engine := chat.NewEngine(store, platform, nil)
	t.Cleanup(engine.Wait)

	// Both rows reach the person as the one judgment status.
	before, err := engine.Tasks(context.Background(), 1)
	if err != nil {
		t.Fatal(err)
	}
	for _, id := range []string{"t-legacy", "t-review"} {
		if got := taskByID(t, before, id).Status; got != chat.TaskStatusReview {
			t.Fatalf("%s = %q before any submission, want %q", id, got, chat.TaskStatusReview)
		}
	}
	if before.Counts[chat.TaskStatusReview] != 2 {
		t.Fatalf("counts = %v, want both under the one chip", before.Counts)
	}

	for _, id := range []string{"t-review", "t-legacy"} {
		if _, err := engine.CreateTaskReviewAnswer(context.Background(), 1, id, "req-"+id, "이거 해 줘", 0); err != nil {
			t.Fatalf("store on %s: %v", id, err)
		}
	}

	after, err := engine.Tasks(context.Background(), 1)
	if err != nil {
		t.Fatal(err)
	}
	// The row the slot holds as review was received, so the panel reads planned.
	if got := taskByID(t, after, "t-review").Status; got != chat.TaskStatusPlanned {
		t.Fatalf("t-review = %q after submitting, want the %q the slot wrote", got, chat.TaskStatusPlanned)
	}
	// The legacy row is still what the slot holds, read through the fold. The
	// panel does not claim a receipt the platform did not make.
	if got := taskByID(t, after, "t-legacy").Status; got != chat.TaskStatusReview {
		t.Fatalf("t-legacy = %q, want %q — the fold is display, not a write", got, chat.TaskStatusReview)
	}
	if len(platform.moved) != 1 || platform.moved[0] != "t-review" {
		t.Fatalf("the slot moved %v, want only the row it holds as review", platform.moved)
	}
	// And no status ever left this app: the receipt is the slot's own.
	if after.Counts[chat.TaskStatusReview] != 1 || after.Counts[chat.TaskStatusPlanned] != 1 {
		t.Fatalf("counts = %v", after.Counts)
	}
}

// The state diagram in the product test document and the statuses this route
// answers are one fact, so they are compared rather than kept in step by hand.
// A diagram node this route cannot answer would be a status the panel is told
// to draw and never gets; a status this route answers that the diagram does not
// declare would be a chip nobody agreed to.
//
// Only the node set is pinned here. Which arrows the diagram draws is the
// product owner's to revise, and a test that froze them would fail every time
// that document is edited for a reason this package has no part in.
func TestTasks_TheProductStateDiagramDeclaresExactlyTheStatusesWeAnswer(t *testing.T) {
	const doc = "../../../docs/product/test-ai-chat.md"
	raw, err := os.ReadFile(doc)
	if err != nil {
		t.Fatalf("read %s: %v", doc, err)
	}
	body := string(raw)
	open := strings.Index(body, "```mermaid")
	if open < 0 {
		t.Fatalf("%s has no mermaid block — the diagram is the contract this compares against", doc)
	}
	diagram := body[open:]
	if end := strings.Index(diagram[len("```mermaid"):], "```"); end >= 0 {
		diagram = diagram[:len("```mermaid")+end]
	}

	// state "planned 「예정」" as planned
	declared := map[string]bool{}
	for _, m := range regexp.MustCompile(`(?m)^\s*state\s+"[^"]*"\s+as\s+(\w+)\s*$`).
		FindAllStringSubmatch(diagram, -1) {
		declared[m[1]] = true
	}
	// 기대 집합은 손으로 적지 않는다 — 대시보드가 실제로 쓰는 경로를 불러
	// 그 응답의 `counts` 키를 읽는다. 작업이 하나도 없어도 도메인마다 0 이
	// 시드되므로(`emptyTaskList`), 이 키 집합이 곧 이 라우트가 답하는 상태
	// 전부다. 여기에 이름을 다시 적으면 명단이 둘이 되고, 둘은 갈라진다.
	store, engine, _ := workEngine(t)
	bindSession(t, store, 1, "sess-1")
	list, err := engine.Tasks(context.Background(), 1)
	if err != nil {
		t.Fatalf("tasks: %v", err)
	}
	answered := map[string]bool{}
	for status := range list.Counts {
		answered[status] = true
	}
	if len(answered) == 0 {
		t.Fatal("the route answered no status counts — the comparison would pass on nothing")
	}
	for node := range declared {
		if !answered[node] {
			t.Fatalf("the diagram declares %q but this route never answers it", node)
		}
	}
	for status := range answered {
		if !declared[status] {
			t.Fatalf("this route answers %q but the diagram declares no such state", status)
		}
	}
	// The retired name is not a state of its own anywhere in the diagram.
	if declared[legacyBlockedStatus] {
		t.Fatalf("the diagram still declares a %q state", legacyBlockedStatus)
	}
	// Every arrow has to land on a declared state, or the diagram would promise
	// a place the panel cannot show.
	for _, m := range regexp.MustCompile(`(?m)^\s*(\w+)\s*-->\s*(\w+)\s*:`).
		FindAllStringSubmatch(diagram, -1) {
		for _, side := range []string{m[1], m[2]} {
			if side == "[*]" || declared[side] {
				continue
			}
			t.Fatalf("an arrow names %q, which is not a declared state", side)
		}
	}
}

// The order the panel reads the list in: what moved most recently is first.
// The walk pages by id, so this also shows the order is decided over the whole
// walk — a task that moved a minute ago sits on top even when its id puts it on
// the last page, which is exactly what ordering each page as it arrived would
// get wrong.
func TestTasks_MostRecentlyUpdatedComesFirstAcrossEveryPage(t *testing.T) {
	store, engine, platform := workEngine(t)
	bindSession(t, store, 1, "sess-1")
	rows := []workRow{}
	// 150 tasks in id order: more than one page, so the walk must read two.
	// They share one stamp, the way a parent's single write of many tasks
	// leaves them, so the tie spans the page boundary too.
	for i := 1; i <= 150; i++ {
		rows = append(rows, rowAt(fmt.Sprintf("t%03d", i), chat.TaskStatusRunning, "2026-11-29T04:00:00Z"))
	}
	// The task that moved last is on the final page, where a per-page sort
	// would leave it under a hundred older rows.
	rows[149] = rowAt("t150", chat.TaskStatusRunning, "2026-11-29T05:00:00Z")
	platform.rows["sess-1"] = rows

	list, err := engine.Tasks(context.Background(), 1)
	if err != nil {
		t.Fatal(err)
	}
	if platform.pages < 2 {
		t.Fatalf("the fixture was read in %d page(s); this test is about a walk that pages", platform.pages)
	}
	if len(list.Tasks) != 150 {
		t.Fatalf("tasks = %d, want all 150 read across the pages", len(list.Tasks))
	}
	if got := taskIDs(list)[0]; got != "t150" {
		t.Fatalf("first task = %q, want t150 — the one that moved most recently, from the last page", got)
	}
	if list.Truncated {
		t.Fatal("a walk that reached the end was reported as truncated")
	}
	// The rest share one stamp and so run by id — across the page boundary as
	// well, which is the join a per-page sort would leave stepped.
	want := make([]string, 0, 150)
	want = append(want, "t150")
	for i := 1; i <= 149; i++ {
		want = append(want, fmt.Sprintf("t%03d", i))
	}
	if got := taskIDs(list); !slices.Equal(got, want) {
		for i := range got {
			if got[i] != want[i] {
				t.Fatalf("order breaks at row %d: got %q, want %q (first rows %v)", i, got[i], want[i], got[:min(i+3, len(got))])
			}
		}
		t.Fatalf("order = %d rows, want %d", len(got), len(want))
	}
}

// Equal stamps are ordinary, not an edge case: the platform stamps to the
// second, so one write of several tasks gives them all the same second. The tie
// is settled by id, and the same unchanged list read twice gives the very same
// order — a tie broken some other way each read would reshuffle rows under
// somebody's finger between two polls.
func TestTasks_EqualStampsAreOrderedByIDAndEveryReadAgrees(t *testing.T) {
	store, engine, platform := workEngine(t)
	bindSession(t, store, 1, "sess-1")
	same := "2026-11-29T05:00:00Z"
	platform.rows["sess-1"] = []workRow{
		rowAt("t-a", chat.TaskStatusRunning, same),
		rowAt("t-b", chat.TaskStatusPlanned, same),
		rowAt("t-c", chat.TaskStatusCompleted, same),
		rowAt("t-older", chat.TaskStatusRunning, "2026-11-29T04:59:59Z"),
	}
	first, err := engine.Tasks(context.Background(), 1)
	if err != nil {
		t.Fatal(err)
	}
	want := []string{"t-a", "t-b", "t-c", "t-older"}
	if got := taskIDs(first); !slices.Equal(got, want) {
		t.Fatalf("order = %v, want %v — ties by id, then the older row", got, want)
	}
	second, err := engine.Tasks(context.Background(), 1)
	if err != nil {
		t.Fatal(err)
	}
	if got := taskIDs(second); !slices.Equal(got, taskIDs(first)) {
		t.Fatalf("a second read of the same list reordered it: %v then %v", taskIDs(first), got)
	}
}

// A refresh after somebody's work moves: that task rises to the top, and the
// list still holds every task exactly once. This is the duplicate-and-miss
// check the order could plausibly break — sorting is where a row gets written
// twice or dropped.
func TestTasks_ARefreshRaisesWhatMovedWithoutRepeatingOrLosingATask(t *testing.T) {
	store, engine, platform := workEngine(t)
	bindSession(t, store, 1, "sess-1")
	platform.rows["sess-1"] = []workRow{
		rowAt("t-a", chat.TaskStatusRunning, "2026-11-29T05:00:00Z"),
		rowAt("t-b", chat.TaskStatusPlanned, "2026-11-29T04:00:00Z"),
		rowAt("t-c", chat.TaskStatusCompleted, "2026-11-29T03:00:00Z"),
	}
	before, err := engine.Tasks(context.Background(), 1)
	if err != nil {
		t.Fatal(err)
	}
	if got, want := taskIDs(before), []string{"t-a", "t-b", "t-c"}; !slices.Equal(got, want) {
		t.Fatalf("order = %v, want %v", got, want)
	}
	// The oldest row is the one that moves.
	platform.rows["sess-1"][2] = rowAt("t-c", chat.TaskStatusRunning, "2026-11-29T06:00:00Z")
	after, err := engine.Tasks(context.Background(), 1)
	if err != nil {
		t.Fatal(err)
	}
	if got, want := taskIDs(after), []string{"t-c", "t-a", "t-b"}; !slices.Equal(got, want) {
		t.Fatalf("order after the refresh = %v, want %v", got, want)
	}
	sortedBefore, sortedAfter := slices.Clone(taskIDs(before)), slices.Clone(taskIDs(after))
	slices.Sort(sortedBefore)
	slices.Sort(sortedAfter)
	if !slices.Equal(sortedBefore, sortedAfter) {
		t.Fatalf("the refresh changed which tasks are listed: %v then %v", sortedBefore, sortedAfter)
	}
	if n := len(after.Counts); n == 0 {
		t.Fatal("the refresh answered no counts")
	}
}

// A row repeated across a page boundary is one task, in one place. The repeat
// is dropped before anything is ordered, so a retried page cannot put the same
// task on screen twice — and cannot move it either, because the first sighting
// is the one that was kept.
func TestTasks_ARepeatAcrossAPageBoundaryIsOneRowInOnePlace(t *testing.T) {
	store, engine, platform := workEngine(t)
	bindSession(t, store, 1, "sess-1")
	rows := []workRow{}
	for i := 1; i <= 100; i++ {
		rows = append(rows, rowAt(fmt.Sprintf("t%03d", i), chat.TaskStatusRunning, "2026-11-29T04:00:00Z"))
	}
	// The first page ends here; the next page repeats its last row, with a
	// stamp that would have floated it to the top had the repeat been taken.
	rows = append(rows, rowAt("t100", chat.TaskStatusCompleted, "2026-11-29T09:00:00Z"))
	rows = append(rows, rowAt("t101", chat.TaskStatusRunning, "2026-11-29T05:00:00Z"))
	platform.rows["sess-1"] = rows

	list, err := engine.Tasks(context.Background(), 1)
	if err != nil {
		t.Fatal(err)
	}
	seen := map[string]int{}
	for _, task := range list.Tasks {
		seen[task.ID]++
	}
	if seen["t100"] != 1 {
		t.Fatalf("t100 appears %d times; a repeated row is one task", seen["t100"])
	}
	if len(list.Tasks) != 101 {
		t.Fatalf("tasks = %d, want 101 — the repeat dropped and nothing else lost", len(list.Tasks))
	}
	if got := taskIDs(list)[0]; got != "t101" {
		t.Fatalf("first task = %q, want t101 — the repeat's later stamp was not the one kept", got)
	}
	if list.Counts[chat.TaskStatusCompleted] != 0 {
		t.Fatalf("counts = %v, want the repeat's status uncounted", list.Counts)
	}
}

// A record that does not say when its task moved goes last, together and by id,
// and is never shown as the work that just moved. "Not recorded" is not "moved
// long ago" — a migrated task carries no stamp at all — so it is kept apart
// from the oldest real stamp rather than collapsed onto the zero instant.
func TestTasks_TasksWithNoRecordedUpdateComeLastByID(t *testing.T) {
	store, engine, platform := workEngine(t)
	bindSession(t, store, 1, "sess-1")
	platform.rows["sess-1"] = []workRow{
		row("t-no-b", chat.TaskStatusRunning),
		row("t-no-a", chat.TaskStatusRunning),
		rowAt("t-oldest", chat.TaskStatusCompleted, "2020-01-01T00:00:00Z"),
		rowAt("t-newest", chat.TaskStatusRunning, "2026-11-29T05:00:00Z"),
	}
	list, err := engine.Tasks(context.Background(), 1)
	if err != nil {
		t.Fatal(err)
	}
	want := []string{"t-newest", "t-oldest", "t-no-a", "t-no-b"}
	if got := taskIDs(list); !slices.Equal(got, want) {
		t.Fatalf("order = %v, want %v — unstamped rows last, after even the oldest stamp", got, want)
	}
}

// A stamp nobody can read as a time is treated as not recorded. Ordering by a
// string that is not a time would be a guess, and this list is the one place a
// guess is read as "this is the newest work".
func TestTasks_AStampThatIsNotATimeIsTreatedAsNotRecorded(t *testing.T) {
	store, engine, platform := workEngine(t)
	bindSession(t, store, 1, "sess-1")
	platform.rows["sess-1"] = []workRow{
		rowAt("t-junk", chat.TaskStatusRunning, "9999-99-99 nonsense"),
		rowAt("t-blank", chat.TaskStatusRunning, "   "),
		rowAt("t-real", chat.TaskStatusRunning, "2020-01-01T00:00:00Z"),
	}
	list, err := engine.Tasks(context.Background(), 1)
	if err != nil {
		t.Fatal(err)
	}
	want := []string{"t-real", "t-blank", "t-junk"}
	if got := taskIDs(list); !slices.Equal(got, want) {
		t.Fatalf("order = %v, want %v — an unreadable stamp is not a time", got, want)
	}
}

// Stamps are compared as instants, not as text. The platform writes UTC today,
// which makes string order happen to be time order; a record that arrived with
// an offset would sort by the digits of its local clock and land in the wrong
// place while looking like a valid answer.
func TestTasks_StampsAreComparedAsInstantsNotText(t *testing.T) {
	store, engine, platform := workEngine(t)
	bindSession(t, store, 1, "sess-1")
	platform.rows["sess-1"] = []workRow{
		// 2026-11-28T20:00:00Z, written in a +09:00 offset. Its digits start
		// with the later date, so text order would put it first.
		rowAt("t-offset", chat.TaskStatusRunning, "2026-11-29T05:00:00+09:00"),
		// An hour later in real time, and earlier as text.
		rowAt("t-utc", chat.TaskStatusRunning, "2026-11-28T21:00:00Z"),
	}
	list, err := engine.Tasks(context.Background(), 1)
	if err != nil {
		t.Fatal(err)
	}
	want := []string{"t-utc", "t-offset"}
	if got := taskIDs(list); !slices.Equal(got, want) {
		t.Fatalf("order = %v, want %v — the offset stamp is the older instant", got, want)
	}
}

// A walk that stopped at its page bound is ordered by recency within what it
// read, and says so. The unread tail may hold a task that moved more recently
// than the row now on top, so "most recent first" is not claimed for the whole
// session's work.
func TestTasks_ATruncatedWalkOrdersWhatItRead(t *testing.T) {
	store, engine, platform := workEngine(t)
	bindSession(t, store, 1, "sess-1")
	platform.rows["sess-1"] = []workRow{
		rowAt("t-a", chat.TaskStatusRunning, "2026-11-29T04:00:00Z"),
		rowAt("t-b", chat.TaskStatusRunning, "2026-11-29T05:00:00Z"),
	}
	platform.stuckCursor = true
	list, err := engine.Tasks(context.Background(), 1)
	if err != nil {
		t.Fatal(err)
	}
	if !list.Truncated {
		t.Fatal("a walk that never reached the end was reported as whole")
	}
	want := []string{"t-b", "t-a"}
	if got := taskIDs(list); !slices.Equal(got, want) {
		t.Fatalf("order = %v, want %v — what was read is still ordered by recency", got, want)
	}
}
