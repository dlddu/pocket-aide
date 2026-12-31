package handlers_test

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/go-chi/chi/v5"

	"github.com/dlddu/pocket-aide/backend/internal/approvals"
	"github.com/dlddu/pocket-aide/backend/internal/chat"
	"github.com/dlddu/pocket-aide/backend/internal/commitstatus"
	"github.com/dlddu/pocket-aide/backend/internal/db"
	"github.com/dlddu/pocket-aide/backend/internal/handlers"
	"github.com/dlddu/pocket-aide/backend/internal/sessions"
)

// Asking the owner, from a task's own screen, for the human approval one of its
// pull requests is waiting on (PRD-AI채팅 AC10, 수동 승인 요청).
//
// What these tests hold to is that the button files a *request* and nothing
// else. Every case below checks either which commit the request is about or
// that no request was filed at all — because the ways this could go wrong are
// asking about the wrong commit, asking twice for the same one, and asking when
// nobody needs to be asked.

const (
	manualHeadSHA = "aa11bb22cc33dd44ee55ff6677889900aabbccdd"
	manualOldSHA  = "1111111111111111111111111111111111111111"
	manualOtherPR = "bb22cc33dd44ee55ff6677889900aabbccddeeff"
	manualContext = "review/manual-approval"
)

// stubReviewer answers for GitHub: what each pull request's head is, what its
// base branch requires, and what the head already carries. It counts reads so a
// test can say whether the head was looked at again at the moment of the
// request rather than taken from the screen.
type stubReviewer struct {
	mu      sync.Mutex
	reviews map[string]commitstatus.PullRequestReview
	errs    map[string]error
	reads   map[string]int
	// batches is each repository read, as "owner/repo" and the numbers it asked for.
	batches map[string][][]int
	// onBatch, when set, runs before a repository read answers.
	onBatch func(repo string)
}

func newStubReviewer() *stubReviewer {
	return &stubReviewer{
		reviews: map[string]commitstatus.PullRequestReview{},
		errs:    map[string]error{},
		reads:   map[string]int{},
		batches: map[string][][]int{},
	}
}

func prKey(owner, repo string, number int) string {
	return fmt.Sprintf("%s/%s#%d", owner, repo, number)
}

func (s *stubReviewer) set(review commitstatus.PullRequestReview) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.reviews[prKey(review.Owner, review.Repo, review.Number)] = review
}

func (s *stubReviewer) fail(owner, repo string, number int, err error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.errs[prKey(owner, repo, number)] = err
}

func (s *stubReviewer) clearFailure(owner, repo string, number int) {
	s.mu.Lock()
	defer s.mu.Unlock()
	delete(s.errs, prKey(owner, repo, number))
}

func (s *stubReviewer) readCount(owner, repo string, number int) int {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.reads[prKey(owner, repo, number)]
}

func (s *stubReviewer) ReadPullRequest(
	_ context.Context, owner, repo string, number int,
) (commitstatus.PullRequestReview, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	key := prKey(owner, repo, number)
	s.reads[key]++
	if err := s.errs[key]; err != nil {
		return commitstatus.PullRequestReview{}, err
	}
	review, ok := s.reviews[key]
	if !ok {
		return commitstatus.PullRequestReview{}, fmt.Errorf("no such pull request: %s", key)
	}
	return review, nil
}

func (s *stubReviewer) ReadPullRequests(
	ctx context.Context, owner, repo string, numbers []int,
) map[int]commitstatus.PullRequestRead {
	full := owner + "/" + repo
	s.mu.Lock()
	s.batches[full] = append(s.batches[full], numbers)
	s.mu.Unlock()
	if s.onBatch != nil {
		s.onBatch(full)
	}
	out := map[int]commitstatus.PullRequestRead{}
	for _, number := range numbers {
		review, err := s.ReadPullRequest(ctx, owner, repo, number)
		out[number] = commitstatus.PullRequestRead{Review: review, Err: err}
	}
	return out
}

// reviewOf is the ordinary case: an open pull request whose base branch
// requires the human approval and whose head carries nothing for it yet.
func reviewOf(number int, head string) commitstatus.PullRequestReview {
	return commitstatus.PullRequestReview{
		Owner:    "dlddu",
		Repo:     "pocket-aide",
		Number:   number,
		Title:    fmt.Sprintf("PR %d", number),
		State:    "open",
		HeadSHA:  head,
		BaseRef:  "main",
		Required: []commitstatus.RequiredContext{{Context: manualContext}},
		Statuses: map[string]string{},
	}
}

// The task under review produced two pull requests across its history, which is
// the case the screen has to tell apart: one button per pull request, each
// naming its own commit.
const manualApprovalTurnsPage = `{
  "task_id": "t1", "task_version": 3,
  "task": {"id": "t1", "title": "수동 승인 대상", "status": "review", "version": 3},
  "turns": [
    {"id": 1, "request": "구현해 줘", "choices": [],
     "artifacts": ["https://github.com/dlddu/pocket-aide/pull/411",
                   "https://github.com/dlddu/pocket-aide/pull/412"],
     "requested_at": "2026-12-16T00:00:00Z", "ended_at": "2026-12-16T01:00:00Z"},
    {"id": 2, "request": "검토해 주세요", "choices": [], "artifacts": [],
     "requested_at": "2026-12-16T02:00:00Z", "origin": "app_request"}
  ]
}`

// manualApprovalTurnsPageWith is the same page with the task's status replaced,
// so the not-in-review cases read from the same records.
func manualApprovalTurnsPageWith(status string) string {
	return strings.Replace(manualApprovalTurnsPage, `"status": "review"`, `"status": "`+status+`"`, 1)
}

// taskRowOf is the task list page for the fixture, with the same status its
// turns page carries. The route reads the status from the list — the turns page
// is only where the pull requests come from — so the fixture keeps one source
// for it rather than letting the two drift.
func taskRowOf(turnsPage string) string {
	status := chat.TaskStatusReview
	for _, candidate := range []string{
		chat.TaskStatusPlanned, chat.TaskStatusRunning, chat.TaskStatusCompleted, chat.TaskStatusCancelled,
	} {
		if strings.Contains(turnsPage, `"status": "`+candidate+`"`) {
			status = candidate
			break
		}
	}
	return `{"tasks":[{"task":{"id":"t1","title":"수동 승인 대상","status":"` + status + `"},"turns_total":2}]}`
}

type manualApprovalEnv struct {
	router   http.Handler
	engine   *chat.Engine
	reviewer *stubReviewer
	requests *commitstatus.Store
	callers  *approvals.Store
	writes   *recordingWriter
}

// recordingWriter stands in for the GitHub App on the *approval* side. Nothing
// in these tests writes a status to GitHub; this is here so the existing inbox
// route can be driven end to end and the test can say that approving an
// app-filed request goes through exactly the same decider an agent's does.
type recordingWriter struct {
	mu      sync.Mutex
	written []commitstatus.StatusWrite
	err     error
}

func (w *recordingWriter) WriteStatus(_ context.Context, in commitstatus.StatusWrite) (int64, error) {
	w.mu.Lock()
	defer w.mu.Unlock()
	if w.err != nil {
		return 0, w.err
	}
	w.written = append(w.written, in)
	return int64(len(w.written)), nil
}

func (w *recordingWriter) all() []commitstatus.StatusWrite {
	w.mu.Lock()
	defer w.mu.Unlock()
	return append([]commitstatus.StatusWrite(nil), w.written...)
}

// manualApprovalRouter wires the two new routes onto the real chat engine, the
// real commit status store and the real approval caller store, plus the inbox
// routes a person decides through. Only GitHub is stubbed.
func manualApprovalRouter(t *testing.T, turnsPage string, withReviewer bool) *manualApprovalEnv {
	t.Helper()
	conn, err := db.Open(filepath.Join(t.TempDir(), "manual-approval.db"))
	if err != nil {
		t.Fatalf("db open: %v", err)
	}
	t.Cleanup(func() { _ = conn.Close() })
	if _, err := conn.Exec(`INSERT INTO users (id, oidc_sub) VALUES (1, 'u1'), (2, 'u2')`); err != nil {
		t.Fatalf("seed users: %v", err)
	}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		path := strings.TrimPrefix(r.URL.Path, "/api/v1")
		switch {
		case path == "/sessions" && r.Method == http.MethodGet:
			_, _ = w.Write([]byte(`{"sessions":[]}`))
		case strings.HasSuffix(path, "/turns"):
			_, _ = w.Write([]byte(turnsPage))
		case strings.HasSuffix(path, "/work/tasks"):
			// The one task row, carrying the status this fixture is about. The
			// status the route answers with comes from here and not from the
			// turns page, which is why the two say the same thing.
			_, _ = w.Write([]byte(taskRowOf(turnsPage)))
		default:
			w.WriteHeader(http.StatusTeapot)
		}
	}))
	t.Cleanup(srv.Close)
	store := chat.New(conn)
	engine := chat.NewEngine(store, sessions.NewClient(srv.URL), nil)
	t.Cleanup(engine.Wait)
	conv, err := store.Conversation(context.Background(), 1)
	if err != nil {
		t.Fatalf("conversation: %v", err)
	}
	if err := store.SetPlatform(context.Background(), 1, conv.ID, "worker-1", 0); err != nil {
		t.Fatalf("bind session: %v", err)
	}
	env := &manualApprovalEnv{
		engine:   engine,
		reviewer: newStubReviewer(),
		requests: commitstatus.New(conn),
		callers:  approvals.New(conn),
		writes:   &recordingWriter{},
	}
	var reviewer commitstatus.Reviewer
	if withReviewer {
		reviewer = env.reviewer
	}
	env.route(reviewer, env.writes)
	return env
}

func (env *manualApprovalEnv) route(reviewer commitstatus.Reviewer, writer commitstatus.Writer) {
	engine, decider := env.engine, commitstatus.NewDecider(env.requests, writer)
	r := chi.NewRouter()
	r.Get("/api/chat/tasks/{taskID}/manual-approval",
		handlers.GetChatTaskManualApproval(engine, reviewer, env.requests))
	r.Post("/api/chat/tasks/{taskID}/manual-approval-requests",
		handlers.PostChatTaskManualApprovalRequest(engine, reviewer, env.requests, env.callers))
	r.Post("/api/chat/tasks/{taskID}/manual-approval-requests/{requestID}/approve",
		handlers.ApproveChatTaskManualApprovalRequest(engine, reviewer, decider))
	r.Post("/api/chat/tasks/{taskID}/manual-approval-requests/{requestID}/reject",
		handlers.RejectChatTaskManualApprovalRequest(engine, reviewer, decider))
	r.Get("/api/commit-status-requests", handlers.ListCommitStatusRequests(env.requests))
	r.Post("/api/commit-status-requests/{id}/approve", handlers.ApproveCommitStatusRequest(decider))
	r.Post("/api/commit-status-requests/{id}/reject", handlers.RejectCommitStatusRequest(decider))
	env.router = r
}

type manualApprovalView struct {
	TaskID    string `json:"task_id"`
	SessionID string `json:"session_id"`
	Status    string `json:"status"`
	InReview  bool   `json:"in_review"`
	Readable  bool   `json:"readable"`
	Error     string `json:"error"`
	Truncated bool   `json:"truncated"`
	Targets   []struct {
		Repo     string `json:"repo"`
		Number   int    `json:"number"`
		URL      string `json:"url"`
		Title    string `json:"title"`
		State    string `json:"state"`
		Merged   bool   `json:"merged"`
		HeadSHA  string `json:"head_sha"`
		BaseRef  string `json:"base_ref"`
		TurnID   int64  `json:"turn_id"`
		Error    string `json:"error"`
		Contexts []struct {
			Context     string `json:"context"`
			State       string `json:"state"`
			Satisfied   bool   `json:"satisfied"`
			Requestable bool   `json:"requestable"`
			Reason      string `json:"reason"`
			Pending     *struct {
				ID     string `json:"id"`
				SHA    string `json:"sha"`
				Status string `json:"status"`
			} `json:"pending"`
			Stale []struct {
				ID  string `json:"id"`
				SHA string `json:"sha"`
			} `json:"stale"`
		} `json:"contexts"`
	} `json:"targets"`
}

func (v manualApprovalView) target(number int) (int, bool) {
	for i, t := range v.Targets {
		if t.Number == number {
			return i, true
		}
	}
	return 0, false
}

func getManualApproval(t *testing.T, env *manualApprovalEnv) manualApprovalView {
	t.Helper()
	rec := chatDo(t, env.router, http.MethodGet, "/api/chat/tasks/t1/manual-approval", nil, 1)
	if rec.Code != http.StatusOK {
		t.Fatalf("GET status = %d, body %s", rec.Code, rec.Body.String())
	}
	var view manualApprovalView
	if err := json.Unmarshal(rec.Body.Bytes(), &view); err != nil {
		t.Fatalf("decode: %v (%s)", err, rec.Body.String())
	}
	return view
}

type manualApprovalPosted struct {
	Request struct {
		ID          string `json:"id"`
		Status      string `json:"status"`
		Owner       string `json:"owner"`
		Repo        string `json:"repo"`
		SHA         string `json:"sha"`
		State       string `json:"state"`
		Context     string `json:"context"`
		Description string `json:"description"`
		TargetURL   string `json:"target_url"`
		Requester   string `json:"requester"`
		Reason      string `json:"reason"`
		SessionID   string `json:"session_id"`
		KeyName     string `json:"key_name"`
	} `json:"request"`
	Duplicate bool   `json:"duplicate"`
	HeadSHA   string `json:"head_sha"`
	Code      string `json:"code"`
	Error     string `json:"error"`
}

func postManualApproval(t *testing.T, env *manualApprovalEnv, body map[string]any) (int, manualApprovalPosted) {
	t.Helper()
	rec := chatDo(t, env.router, http.MethodPost, "/api/chat/tasks/t1/manual-approval-requests", body, 1)
	var out manualApprovalPosted
	if rec.Body.Len() > 0 {
		if err := json.Unmarshal(rec.Body.Bytes(), &out); err != nil {
			t.Fatalf("decode: %v (%s)", err, rec.Body.String())
		}
	}
	return rec.Code, out
}

func requestBody(number int, sha string) map[string]any {
	return map[string]any{
		"repo": "dlddu/pocket-aide", "number": number, "sha": sha, "context": manualContext,
	}
}

func pendingRows(t *testing.T, env *manualApprovalEnv, userID int64) []commitstatus.Request {
	t.Helper()
	rows, err := env.requests.PendingForRepository(context.Background(), userID, "dlddu", "pocket-aide")
	if err != nil {
		t.Fatalf("pending rows: %v", err)
	}
	return rows
}

// 완료 기준 1 — the screen names the repository, the pull request, the *full*
// head sha and the required context, for each of the task's pull requests
// separately.
func TestManualApprovalNamesEachPullRequestsHeadAndRequiredContext(t *testing.T) {
	env := manualApprovalRouter(t, manualApprovalTurnsPage, true)
	env.reviewer.set(reviewOf(411, manualHeadSHA))
	env.reviewer.set(reviewOf(412, manualOtherPR))

	view := getManualApproval(t, env)
	if !view.Readable || !view.InReview || view.Status != "review" {
		t.Fatalf("view = %+v, want a readable task in review", view)
	}
	if len(view.Targets) != 2 {
		t.Fatalf("targets = %d, want one per linked pull request", len(view.Targets))
	}
	for _, want := range []struct {
		number int
		head   string
	}{{411, manualHeadSHA}, {412, manualOtherPR}} {
		at, ok := view.target(want.number)
		if !ok {
			t.Fatalf("no target for #%d in %+v", want.number, view.Targets)
		}
		got := view.Targets[at]
		if got.Repo != "dlddu/pocket-aide" || got.HeadSHA != want.head {
			t.Errorf("#%d = %s head %q, want dlddu/pocket-aide head %q", want.number, got.Repo, got.HeadSHA, want.head)
		}
		if len(got.HeadSHA) != 40 {
			t.Errorf("#%d head %q is not a full sha; a prefix names whatever it resolves to later", want.number, got.HeadSHA)
		}
		if got.URL == "" || got.TurnID != 1 {
			t.Errorf("#%d = url %q turn %d, want the recorded link and the turn that produced it", want.number, got.URL, got.TurnID)
		}
		if len(got.Contexts) != 1 || got.Contexts[0].Context != manualContext {
			t.Fatalf("#%d contexts = %+v, want only the required human approval", want.number, got.Contexts)
		}
		if !got.Contexts[0].Requestable || got.Contexts[0].Reason != "" {
			t.Errorf("#%d context = %+v, want it requestable", want.number, got.Contexts[0])
		}
	}
}

// 완료 기준 2 — one press files one request, against the head the server read
// for itself, and it lands as a pending row for the signed-in user.
func TestManualApprovalFilesOnePendingRequestForTheCurrentHead(t *testing.T) {
	env := manualApprovalRouter(t, manualApprovalTurnsPage, true)
	env.reviewer.set(reviewOf(411, manualHeadSHA))

	code, out := postManualApproval(t, env, requestBody(411, manualHeadSHA))
	if code != http.StatusCreated {
		t.Fatalf("status = %d, body %+v", code, out)
	}
	if out.Duplicate || out.HeadSHA != manualHeadSHA {
		t.Errorf("answer = duplicate %v head %q, want a fresh request on the read head", out.Duplicate, out.HeadSHA)
	}
	if out.Request.Status != string(commitstatus.StatusPending) {
		t.Errorf("status = %q, want PENDING: the button asks, it does not approve", out.Request.Status)
	}
	if out.Request.SHA != manualHeadSHA || out.Request.Context != manualContext {
		t.Errorf("filed %q/%q, want the read head and the required context", out.Request.SHA, out.Request.Context)
	}
	if out.Request.State != "success" {
		t.Errorf("state = %q; a human approval writes success and nothing else", out.Request.State)
	}
	// Who asked is on the row, so somebody about to approve reads that the app
	// filed it for this task rather than an agent.
	if !strings.Contains(out.Request.Requester, approvals.AppCallerName) || !strings.Contains(out.Request.Requester, "t1") {
		t.Errorf("requester = %q, want the app and the task named", out.Request.Requester)
	}
	if out.Request.KeyName != approvals.AppCallerName {
		t.Errorf("caller = %q, want the app's own caller row", out.Request.KeyName)
	}
	if out.Request.TargetURL == "" || out.Request.SessionID != "worker-1" {
		t.Errorf("row = url %q session %q, want the pull request link and this conversation", out.Request.TargetURL, out.Request.SessionID)
	}
	if rows := pendingRows(t, env, 1); len(rows) != 1 || rows[0].SHA != manualHeadSHA {
		t.Fatalf("pending rows = %+v, want exactly one for the head", rows)
	}
	// Nothing was written to GitHub by filing it.
	if got := env.writes.all(); len(got) != 0 {
		t.Fatalf("writes = %+v, want none: filing a request writes no status", got)
	}
}

// 완료 기준 2 — two taps, a retry and a reopened screen all mean the same one
// waiting request. The second answer says so instead of failing.
func TestManualApprovalDoesNotFileASecondRequestForTheSameCommit(t *testing.T) {
	env := manualApprovalRouter(t, manualApprovalTurnsPage, true)
	env.reviewer.set(reviewOf(411, manualHeadSHA))

	first, firstOut := postManualApproval(t, env, requestBody(411, manualHeadSHA))
	second, secondOut := postManualApproval(t, env, requestBody(411, manualHeadSHA))
	if first != http.StatusCreated || second != http.StatusOK {
		t.Fatalf("statuses = %d then %d, want 201 then 200", first, second)
	}
	if !secondOut.Duplicate {
		t.Errorf("second answer = %+v, want it marked as the one already waiting", secondOut)
	}
	if secondOut.Request.ID != firstOut.Request.ID {
		t.Errorf("second id = %q, want the first request %q", secondOut.Request.ID, firstOut.Request.ID)
	}
	if rows := pendingRows(t, env, 1); len(rows) != 1 {
		t.Fatalf("pending rows = %d, want one however many taps", len(rows))
	}
	// And a reopened screen reports the waiting one rather than offering the
	// button again.
	view := getManualApproval(t, env)
	at, ok := view.target(411)
	if !ok {
		t.Fatal("no target for #411")
	}
	ctxView := view.Targets[at].Contexts[0]
	if ctxView.Requestable || ctxView.Reason != "pending" {
		t.Errorf("context = %+v, want it reported as already waiting", ctxView)
	}
	if ctxView.Pending == nil || ctxView.Pending.SHA != manualHeadSHA {
		t.Errorf("pending = %+v, want the waiting request for this head", ctxView.Pending)
	}
}

// 완료 기준 2 — concurrent taps are the same case as sequential ones. The
// guard is one statement in SQLite, so this is the test that it holds when two
// requests actually overlap.
func TestManualApprovalDoesNotFileTwiceUnderConcurrentTaps(t *testing.T) {
	env := manualApprovalRouter(t, manualApprovalTurnsPage, true)
	env.reviewer.set(reviewOf(411, manualHeadSHA))

	const taps = 6
	codes := make([]int, taps)
	var wg sync.WaitGroup
	for i := range taps {
		wg.Add(1)
		go func() {
			defer wg.Done()
			rec := chatDo(t, env.router, http.MethodPost,
				"/api/chat/tasks/t1/manual-approval-requests", requestBody(411, manualHeadSHA), 1)
			codes[i] = rec.Code
		}()
	}
	wg.Wait()
	created := 0
	for i, code := range codes {
		switch code {
		case http.StatusCreated:
			created++
		case http.StatusOK:
		default:
			t.Errorf("tap %d = %d, want 201 or 200", i, code)
		}
	}
	if created != 1 {
		t.Errorf("created = %d, want exactly one of %d taps to file", created, taps)
	}
	if rows := pendingRows(t, env, 1); len(rows) != 1 {
		t.Fatalf("pending rows = %d, want one", len(rows))
	}
}

// 완료 기준 2 · 3 — a request is about the commit it names. A push between the
// screen and the press is refused with the new head, and the earlier commit's
// waiting request is not carried over to it.
func TestManualApprovalRefusesAStaleHeadAndDoesNotInheritTheEarlierRequest(t *testing.T) {
	env := manualApprovalRouter(t, manualApprovalTurnsPage, true)
	env.reviewer.set(reviewOf(411, manualOldSHA))

	if code, _ := postManualApproval(t, env, requestBody(411, manualOldSHA)); code != http.StatusCreated {
		t.Fatalf("first request status = %d", code)
	}
	// A push moves the head.
	env.reviewer.set(reviewOf(411, manualHeadSHA))

	code, out := postManualApproval(t, env, requestBody(411, manualOldSHA))
	if code != http.StatusConflict || out.Code != "manual_approval_head_moved" {
		t.Fatalf("status = %d code %q, want a refusal naming the moved head", code, out.Code)
	}
	if rows := pendingRows(t, env, 1); len(rows) != 1 || rows[0].SHA != manualOldSHA {
		t.Fatalf("pending rows = %+v, want only the earlier commit's", rows)
	}
	// The screen shows the earlier commit's request as the earlier commit's,
	// and offers the new head its own button.
	view := getManualApproval(t, env)
	at, ok := view.target(411)
	if !ok {
		t.Fatal("no target for #411")
	}
	ctxView := view.Targets[at].Contexts[0]
	if view.Targets[at].HeadSHA != manualHeadSHA {
		t.Errorf("head = %q, want the new one", view.Targets[at].HeadSHA)
	}
	if ctxView.Pending != nil {
		t.Errorf("pending = %+v, want none for this head: the request was about the earlier commit", ctxView.Pending)
	}
	if len(ctxView.Stale) != 1 || ctxView.Stale[0].SHA != manualOldSHA {
		t.Errorf("stale = %+v, want the earlier commit's request listed as that commit's", ctxView.Stale)
	}
	if !ctxView.Requestable {
		t.Errorf("context = %+v, want the new head requestable on its own", ctxView)
	}
	// And asking for the new head files a second row, for that commit.
	if code, out := postManualApproval(t, env, requestBody(411, manualHeadSHA)); code != http.StatusCreated || out.Request.SHA != manualHeadSHA {
		t.Fatalf("new head request = %d sha %q, want a fresh one for the new commit", code, out.Request.SHA)
	}
	if rows := pendingRows(t, env, 1); len(rows) != 2 {
		t.Fatalf("pending rows = %d, want one per commit", len(rows))
	}
}

// 완료 기준 2 · 4 — a head that already carries the approval is reported as
// approved and asked for no second time.
func TestManualApprovalRefusesACommitThatIsAlreadyApproved(t *testing.T) {
	env := manualApprovalRouter(t, manualApprovalTurnsPage, true)
	approved := reviewOf(411, manualHeadSHA)
	approved.Statuses[manualContext] = "success"
	env.reviewer.set(approved)

	view := getManualApproval(t, env)
	at, _ := view.target(411)
	ctxView := view.Targets[at].Contexts[0]
	if !ctxView.Satisfied || ctxView.Requestable || ctxView.Reason != "satisfied" {
		t.Errorf("context = %+v, want it reported as already approved", ctxView)
	}

	code, out := postManualApproval(t, env, requestBody(411, manualHeadSHA))
	if code != http.StatusConflict || out.Code != "manual_approval_already_approved" {
		t.Fatalf("status = %d code %q, want the already-approved refusal", code, out.Code)
	}
	if rows := pendingRows(t, env, 1); len(rows) != 0 {
		t.Fatalf("pending rows = %+v, want none", rows)
	}
}

// 완료 기준 4 — a review task whose pull request needs no human approval is
// offered nothing, and a request against it is refused.
func TestManualApprovalOffersNothingWhenTheRulesRequireNoHumanApproval(t *testing.T) {
	env := manualApprovalRouter(t, manualApprovalTurnsPage, true)
	free := reviewOf(411, manualHeadSHA)
	free.Required = []commitstatus.RequiredContext{{Context: "ci/build"}}
	env.reviewer.set(free)
	env.reviewer.set(reviewOf(412, manualOtherPR))

	view := getManualApproval(t, env)
	at, _ := view.target(411)
	if len(view.Targets[at].Contexts) != 0 {
		t.Errorf("contexts = %+v, want none: ci/build is a machine's to write", view.Targets[at].Contexts)
	}
	code, out := postManualApproval(t, env, requestBody(411, manualContext))
	if code != http.StatusBadRequest {
		// The body above names the context in the sha slot on purpose — it is
		// not a 40-char sha, so it is refused as malformed before anything else.
		t.Fatalf("status = %d code %q, want the malformed request refused", code, out.Code)
	}
	code, out = postManualApproval(t, env, requestBody(411, manualHeadSHA))
	if code != http.StatusConflict || out.Code != "manual_approval_not_required" {
		t.Fatalf("status = %d code %q, want the not-required refusal", code, out.Code)
	}
	// A context outside the namespace a person signs is refused outright, so
	// this route cannot be turned into a general status writer.
	body := requestBody(411, manualHeadSHA)
	body["context"] = "ci/build"
	rec := chatDo(t, env.router, http.MethodPost, "/api/chat/tasks/t1/manual-approval-requests", body, 1)
	if rec.Code != http.StatusBadRequest || !strings.Contains(rec.Body.String(), "manual_approval_context_not_allowed") {
		t.Fatalf("ci/build request = %d, body %s", rec.Code, rec.Body.String())
	}
	if rows := pendingRows(t, env, 1); len(rows) != 0 {
		t.Fatalf("pending rows = %+v, want none", rows)
	}
}

// 완료 기준 4 — outside review nothing is offered and nothing is filed, for
// every status that is not review.
func TestManualApprovalIsRefusedOutsideReview(t *testing.T) {
	for _, status := range []string{
		chat.TaskStatusPlanned, chat.TaskStatusRunning, chat.TaskStatusCompleted, chat.TaskStatusCancelled,
	} {
		t.Run(status, func(t *testing.T) {
			env := manualApprovalRouter(t, manualApprovalTurnsPageWith(status), true)
			env.reviewer.set(reviewOf(411, manualHeadSHA))

			view := getManualApproval(t, env)
			if view.InReview {
				t.Fatalf("status %q read as in review", view.Status)
			}
			at, ok := view.target(411)
			if ok && len(view.Targets[at].Contexts) > 0 {
				ctxView := view.Targets[at].Contexts[0]
				if ctxView.Requestable || ctxView.Reason != "not_in_review" {
					t.Errorf("context = %+v, want it refused for not being in review", ctxView)
				}
			}
			code, out := postManualApproval(t, env, requestBody(411, manualHeadSHA))
			if code != http.StatusConflict || out.Code != "manual_approval_not_in_review" {
				t.Fatalf("status = %d code %q, want the not-in-review refusal", code, out.Code)
			}
			if rows := pendingRows(t, env, 1); len(rows) != 0 {
				t.Fatalf("pending rows = %+v, want none", rows)
			}
		})
	}
}

// 완료 기준 1 · 4 — a pull request the task's records never named is not this
// button's to ask about, whatever the body says.
func TestManualApprovalRefusesAPullRequestTheTaskNeverProduced(t *testing.T) {
	env := manualApprovalRouter(t, manualApprovalTurnsPage, true)
	env.reviewer.set(reviewOf(411, manualHeadSHA))
	env.reviewer.set(reviewOf(999, manualHeadSHA))

	code, out := postManualApproval(t, env, requestBody(999, manualHeadSHA))
	if code != http.StatusNotFound || out.Code != "manual_approval_pr_not_linked" {
		t.Fatalf("status = %d code %q, want the unlinked refusal", code, out.Code)
	}
	if env.reviewer.readCount("dlddu", "pocket-aide", 999) != 0 {
		t.Error("GitHub was read for a pull request this task never produced")
	}
	if rows := pendingRows(t, env, 1); len(rows) != 0 {
		t.Fatalf("pending rows = %+v, want none", rows)
	}
}

// 완료 기준 2 — a failed read is a refusal that can be retried, and the retry
// files the request. The failure leaves nothing behind.
func TestManualApprovalCanBeRetriedAfterAFailedRead(t *testing.T) {
	env := manualApprovalRouter(t, manualApprovalTurnsPage, true)
	env.reviewer.set(reviewOf(411, manualHeadSHA))
	env.reviewer.fail("dlddu", "pocket-aide", 411, fmt.Errorf("github is unreachable"))

	// The screen says why, for that one pull request, and still answers for the
	// task as a whole.
	env.reviewer.set(reviewOf(412, manualOtherPR))
	view := getManualApproval(t, env)
	at, _ := view.target(411)
	if view.Targets[at].Error == "" || len(view.Targets[at].Contexts) != 0 {
		t.Errorf("target = %+v, want the read failure said and nothing claimed about it", view.Targets[at])
	}
	if other, ok := view.target(412); !ok || view.Targets[other].HeadSHA != manualOtherPR {
		t.Error("one unreadable pull request blanked the rest of the screen")
	}

	code, out := postManualApproval(t, env, requestBody(411, manualHeadSHA))
	if code != http.StatusServiceUnavailable || out.Code != "manual_approval_unreadable" {
		t.Fatalf("status = %d code %q, want a retryable refusal", code, out.Code)
	}
	if rows := pendingRows(t, env, 1); len(rows) != 0 {
		t.Fatalf("pending rows = %+v, want none after a failed read", rows)
	}

	env.reviewer.clearFailure("dlddu", "pocket-aide", 411)
	if code, out := postManualApproval(t, env, requestBody(411, manualHeadSHA)); code != http.StatusCreated || out.Duplicate {
		t.Fatalf("retry = %d duplicate %v, want it filed once", code, out.Duplicate)
	}
	if rows := pendingRows(t, env, 1); len(rows) != 1 {
		t.Fatalf("pending rows = %d, want one after the retry", len(rows))
	}
}

// Pull requests of several repositories come back in the task's own order, each
// repository is read once, and all of them are read at the same time.
func TestManualApprovalReadsEachRepositoryOnceInTheTasksOrder(t *testing.T) {
	const other = "dlddu/session-platform"
	refs := []string{"dlddu/pocket-aide/pull/411", other + "/pull/291", "dlddu/pocket-aide/pull/412",
		other + "/pull/292", "dlddu/pocket-aide/pull/413", "dlddu/pocket-aide/pull/414"}
	page := strings.Replace(manualApprovalTurnsPage,
		`"https://github.com/dlddu/pocket-aide/pull/411",
                   "https://github.com/dlddu/pocket-aide/pull/412"`,
		`"https://github.com/`+strings.Join(refs, `", "https://github.com/`)+`"`, 1)
	env := manualApprovalRouter(t, page, true)
	for i, number := range []int{411, 412, 413} {
		env.reviewer.set(reviewOf(number, fmt.Sprintf("%040x", i+1)))
	}
	platform := reviewOf(292, manualOtherPR)
	platform.Repo = "session-platform"
	env.reviewer.set(platform)
	env.reviewer.fail("dlddu", "session-platform", 291, fmt.Errorf("GitHub answered 403: Resource not accessible by integration"))
	if code, _ := postManualApproval(t, env, requestBody(412, fmt.Sprintf("%040x", 2))); code != http.StatusCreated {
		t.Fatalf("file a request = %d", code)
	}

	var arrived sync.WaitGroup
	arrived.Add(2)
	env.reviewer.onBatch = func(repo string) {
		arrived.Done()
		both := make(chan struct{})
		go func() { arrived.Wait(); close(both) }()
		select {
		case <-both:
		case <-time.After(5 * time.Second):
			t.Errorf("%s was read alone", repo)
		}
	}
	view := getManualApproval(t, env)

	want := []struct {
		repo   string
		number int
		failed bool
		reason string
	}{
		{"dlddu/pocket-aide", 411, false, ""}, {other, 291, true, ""}, {"dlddu/pocket-aide", 412, false, "pending"},
		{other, 292, false, ""}, {"dlddu/pocket-aide", 413, false, ""},
	}
	if len(view.Targets) != len(want) || !view.Truncated {
		t.Fatalf("targets = %+v truncated %v, want the first %d and the rest said to be left out", view.Targets, view.Truncated, len(want))
	}
	for i, w := range want {
		got := view.Targets[i]
		if got.Repo != w.repo || got.Number != w.number || (got.Error != "") != w.failed {
			t.Errorf("targets[%d] = %+v, want %+v", i, got, w)
			continue
		}
		if w.failed {
			if len(got.Contexts) != 0 || got.HeadSHA != "" {
				t.Errorf("targets[%d] = %+v, want nothing claimed about an unreadable pull request", i, got)
			}
			continue
		}
		if len(got.Contexts) != 1 || got.Contexts[0].Reason != w.reason || got.Contexts[0].Requestable != (w.reason == "") {
			t.Errorf("targets[%d].contexts = %+v, want reason %q", i, got.Contexts, w.reason)
		}
	}
	if got := fmt.Sprint(env.reviewer.batches); got != "map[dlddu/pocket-aide:[[411 412 413]] dlddu/session-platform:[[291 292]]]" {
		t.Errorf("repository reads = %s", got)
	}
}

// 완료 기준 3 — the head and the required contexts are read again at the moment
// of the request, not taken from the screen.
func TestManualApprovalRereadsTheHeadWhenTheRequestIsFiled(t *testing.T) {
	env := manualApprovalRouter(t, manualApprovalTurnsPage, true)
	env.reviewer.set(reviewOf(411, manualHeadSHA))
	env.reviewer.set(reviewOf(412, manualOtherPR))

	getManualApproval(t, env)
	before := env.reviewer.readCount("dlddu", "pocket-aide", 411)
	if _, _ = postManualApproval(t, env, requestBody(411, manualHeadSHA)); true {
		if got := env.reviewer.readCount("dlddu", "pocket-aide", 411); got != before+1 {
			t.Errorf("reads = %d, want one more than the screen's %d", got, before)
		}
	}
}

// 완료 기준 3 — a request the app filed is decided in the existing inbox, by
// the same person, through the same routes an agent's request goes through. The
// status reaches GitHub only on their approval.
func TestManualApprovalRequestIsDecidedInTheExistingInbox(t *testing.T) {
	env := manualApprovalRouter(t, manualApprovalTurnsPage, true)
	env.reviewer.set(reviewOf(411, manualHeadSHA))

	_, filed := postManualApproval(t, env, requestBody(411, manualHeadSHA))
	// The owner's own inbox lists it.
	rec := chatDo(t, env.router, http.MethodGet, "/api/commit-status-requests", nil, 1)
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), filed.Request.ID) {
		t.Fatalf("inbox = %d, body %s", rec.Code, rec.Body.String())
	}
	// Somebody else's does not, and they cannot decide it.
	rec = chatDo(t, env.router, http.MethodGet, "/api/commit-status-requests", nil, 2)
	if strings.Contains(rec.Body.String(), filed.Request.ID) {
		t.Fatal("another user's inbox lists this request")
	}
	rec = chatDo(t, env.router, http.MethodPost,
		"/api/commit-status-requests/"+filed.Request.ID+"/approve", map[string]any{}, 2)
	if rec.Code != http.StatusNotFound {
		t.Fatalf("another user's approval = %d, want it refused", rec.Code)
	}
	if got := env.writes.all(); len(got) != 0 {
		t.Fatalf("writes = %+v, want none before the owner approves", got)
	}
	// The owner's approval is what writes the status, with the commit the
	// request named.
	rec = chatDo(t, env.router, http.MethodPost,
		"/api/commit-status-requests/"+filed.Request.ID+"/approve", map[string]any{}, 1)
	if rec.Code != http.StatusOK {
		t.Fatalf("owner approval = %d, body %s", rec.Code, rec.Body.String())
	}
	written := env.writes.all()
	if len(written) != 1 || written[0].SHA != manualHeadSHA || written[0].Context != manualContext {
		t.Fatalf("writes = %+v, want exactly the request's own commit and context", written)
	}
	if written[0].State != "success" {
		t.Errorf("written state = %q, want success", written[0].State)
	}
}

// 완료 기준 2 — a rejected request is a decision about that commit, not a
// permanent refusal to ask again.
func TestManualApprovalCanBeAskedAgainAfterARejection(t *testing.T) {
	env := manualApprovalRouter(t, manualApprovalTurnsPage, true)
	env.reviewer.set(reviewOf(411, manualHeadSHA))

	_, filed := postManualApproval(t, env, requestBody(411, manualHeadSHA))
	rec := chatDo(t, env.router, http.MethodPost,
		"/api/commit-status-requests/"+filed.Request.ID+"/reject", map[string]any{}, 1)
	if rec.Code != http.StatusOK {
		t.Fatalf("reject = %d, body %s", rec.Code, rec.Body.String())
	}
	if got := env.writes.all(); len(got) != 0 {
		t.Fatalf("writes = %+v, want none: a rejection writes nothing", got)
	}
	code, out := postManualApproval(t, env, requestBody(411, manualHeadSHA))
	if code != http.StatusCreated || out.Duplicate {
		t.Fatalf("after rejection = %d duplicate %v, want a new request", code, out.Duplicate)
	}
	if out.Request.ID == filed.Request.ID {
		t.Error("the rejected request was reused rather than a new one filed")
	}
}

// 완료 기준 2 — a closed or merged pull request takes no approval.
func TestManualApprovalIsRefusedOnAClosedPullRequest(t *testing.T) {
	env := manualApprovalRouter(t, manualApprovalTurnsPage, true)
	merged := reviewOf(411, manualHeadSHA)
	merged.State, merged.Merged = "closed", true
	env.reviewer.set(merged)

	view := getManualApproval(t, env)
	at, _ := view.target(411)
	if ctxView := view.Targets[at].Contexts[0]; ctxView.Requestable || ctxView.Reason != "closed" {
		t.Errorf("context = %+v, want it refused as closed", ctxView)
	}
	code, out := postManualApproval(t, env, requestBody(411, manualHeadSHA))
	if code != http.StatusConflict || out.Code != "manual_approval_closed" {
		t.Fatalf("status = %d code %q, want the closed refusal", code, out.Code)
	}
	if rows := pendingRows(t, env, 1); len(rows) != 0 {
		t.Fatalf("pending rows = %+v, want none", rows)
	}
}

// 완료 기준 3 — a context the rules pin to one app cannot be satisfied by this
// server's, so it is not offered and not filed.
func TestManualApprovalIsRefusedWhenTheRulePinsTheContextToAnotherApp(t *testing.T) {
	env := manualApprovalRouter(t, manualApprovalTurnsPage, true)
	pinned := reviewOf(411, manualHeadSHA)
	other := int64(12345)
	pinned.Required = []commitstatus.RequiredContext{{Context: manualContext, IntegrationID: &other}}
	env.reviewer.set(pinned)

	view := getManualApproval(t, env)
	at, _ := view.target(411)
	if ctxView := view.Targets[at].Contexts[0]; ctxView.Requestable || ctxView.Reason != "pinned_integration" {
		t.Errorf("context = %+v, want it refused as pinned", ctxView)
	}
	code, out := postManualApproval(t, env, requestBody(411, manualHeadSHA))
	if code != http.StatusConflict || out.Code != "manual_approval_pinned_integration" {
		t.Fatalf("status = %d code %q, want the pinned refusal", code, out.Code)
	}
}

// A deployment with no GitHub App credentials says it cannot tell, which is not
// the same answer as "nothing needs approving".
func TestManualApprovalSaysItCannotTellWithoutAppCredentials(t *testing.T) {
	env := manualApprovalRouter(t, manualApprovalTurnsPage, false)

	view := getManualApproval(t, env)
	if view.Readable || view.Error == "" {
		t.Errorf("view = %+v, want it to say it cannot read GitHub", view)
	}
	if len(view.Targets) != 0 {
		t.Errorf("targets = %+v, want none claimed", view.Targets)
	}
	code, out := postManualApproval(t, env, requestBody(411, manualHeadSHA))
	if code != http.StatusServiceUnavailable || out.Code != "manual_approval_unavailable" {
		t.Fatalf("status = %d code %q, want it unavailable", code, out.Code)
	}
}

// A malformed body is refused before anything is read or filed.
func TestManualApprovalRefusesAMalformedRequest(t *testing.T) {
	env := manualApprovalRouter(t, manualApprovalTurnsPage, true)
	env.reviewer.set(reviewOf(411, manualHeadSHA))

	for name, body := range map[string]map[string]any{
		"no repo":    {"number": 411, "sha": manualHeadSHA, "context": manualContext},
		"bad repo":   {"repo": "pocket-aide", "number": 411, "sha": manualHeadSHA, "context": manualContext},
		"no number":  {"repo": "dlddu/pocket-aide", "sha": manualHeadSHA, "context": manualContext},
		"short sha":  {"repo": "dlddu/pocket-aide", "number": 411, "sha": "aa11bb2", "context": manualContext},
		"no context": {"repo": "dlddu/pocket-aide", "number": 411, "sha": manualHeadSHA},
	} {
		t.Run(name, func(t *testing.T) {
			if code, _ := postManualApproval(t, env, body); code != http.StatusBadRequest {
				t.Fatalf("status = %d, want 400", code)
			}
			if rows := pendingRows(t, env, 1); len(rows) != 0 {
				t.Fatalf("pending rows = %+v, want none", rows)
			}
		})
	}
}

// The app's caller row is created once and reused, so one person's requests are
// not split across a new caller per tap.
func TestManualApprovalReusesOneAppCallerRow(t *testing.T) {
	env := manualApprovalRouter(t, manualApprovalTurnsPage, true)
	env.reviewer.set(reviewOf(411, manualHeadSHA))
	env.reviewer.set(reviewOf(412, manualOtherPR))

	_, first := postManualApproval(t, env, requestBody(411, manualHeadSHA))
	_, second := postManualApproval(t, env, requestBody(412, manualOtherPR))
	if first.Request.KeyName != approvals.AppCallerName || second.Request.KeyName != first.Request.KeyName {
		t.Fatalf("callers = %q and %q, want one app caller", first.Request.KeyName, second.Request.KeyName)
	}
	a, err := env.callers.AppCaller(context.Background(), 1)
	if err != nil {
		t.Fatalf("app caller: %v", err)
	}
	b, err := env.callers.AppCaller(context.Background(), 1)
	if err != nil {
		t.Fatalf("app caller again: %v", err)
	}
	if a.KeyID != b.KeyID {
		t.Errorf("caller ids = %d and %d, want the same row", a.KeyID, b.KeyID)
	}
	// Another person's app caller is their own.
	other, err := env.callers.AppCaller(context.Background(), 2)
	if err != nil {
		t.Fatalf("other app caller: %v", err)
	}
	if other.KeyID == a.KeyID || other.UserID != 2 {
		t.Errorf("other caller = %+v, want a row of their own", other)
	}
}
