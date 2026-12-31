//go:build latency

package main

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/dlddu/pocket-aide/backend/internal/approvals"
	"github.com/dlddu/pocket-aide/backend/internal/chat"
	"github.com/dlddu/pocket-aide/backend/internal/commitstatus"
	"github.com/dlddu/pocket-aide/backend/internal/devicetokens"
	"github.com/dlddu/pocket-aide/backend/internal/mail"
)

const (
	reviewTask      = "task-review"
	approvalContext = "review/manual-approval"
	mailPassword    = "app-password"
)

// world is one attempt's own user and data, so an attempt never meets rows or
// chat state another left behind.
type world struct {
	*harness
	t      *testing.T
	ctx    context.Context
	n      int
	userID int64
	token  string
}

func (h *harness) newWorld(t *testing.T) *world {
	t.Helper()
	h.worlds++
	w := &world{harness: h, t: t, ctx: context.Background(), n: h.worlds}
	h.platform.mu.Lock()
	h.platform.world = w.n
	h.platform.mu.Unlock()
	if h.conn == nil {
		t.Fatal("the seeding connection is not open")
	}
	sub := fmt.Sprintf("latency-user-%d", w.n)
	w.userID = w.insert(`INSERT INTO users (oidc_sub) VALUES (?)`, sub)
	token, err := h.oidc.SignAccessToken(sub, time.Hour)
	w.must(err)
	w.token = token
	return w
}

func (w *world) must(err error) {
	w.t.Helper()
	if err != nil {
		w.t.Fatalf("seed: %v", err)
	}
}

func (w *world) insert(query string, args ...any) int64 {
	w.t.Helper()
	res, err := w.conn.ExecContext(w.ctx, query, args...)
	w.must(err)
	id, err := res.LastInsertId()
	w.must(err)
	return id
}

func (w *world) insertMany(n int, query string, args func(i int) []any) {
	w.t.Helper()
	tx, err := w.conn.BeginTx(w.ctx, nil)
	w.must(err)
	for i := range n {
		if _, err := tx.ExecContext(w.ctx, query, args(i)...); err != nil {
			_ = tx.Rollback()
			w.must(err)
		}
	}
	w.must(tx.Commit())
}

func (w *world) count(query string, args ...any) int {
	w.t.Helper()
	var n int
	w.must(w.conn.QueryRowContext(w.ctx, query, args...).Scan(&n))
	return n
}

func (w *world) get(path string) apiRequest {
	return apiRequest{Method: "GET", Path: path, Bearer: w.token}
}

func (w *world) delete(path string) apiRequest {
	return apiRequest{Method: "DELETE", Path: path, Bearer: w.token}
}

func (w *world) with(method, path string, body any) apiRequest {
	raw, err := json.Marshal(body)
	w.must(err)
	return apiRequest{Method: method, Path: path, Bearer: w.token, ContentType: "application/json", Body: raw}
}

func (w *world) caller() (approvals.Caller, string) {
	w.t.Helper()
	key, err := approvals.New(w.conn).IssueKey(w.ctx, w.userID, "ci-agent")
	w.must(err)
	return approvals.Caller{KeyID: key.ID, UserID: w.userID, Name: key.Name}, key.Key
}

func (in apiRequest) as(key string) apiRequest {
	in.Bearer = key
	return in
}

func (w *world) approvals(n int) []string {
	w.t.Helper()
	caller, _ := w.caller()
	ids := make([]string, 0, n)
	for i := range n {
		created, err := approvals.New(w.conn).Create(w.ctx, caller, approvals.NewRequest{
			ExternalID: fmt.Sprintf("external-%d", i), Context: fmt.Sprintf("배포 승인 %d", i), RequesterName: "agent", SessionID: "session-x",
		})
		w.must(err)
		ids = append(ids, created.ID)
	}
	return ids
}

func (w *world) commitStatusRequests(n int) []string {
	w.t.Helper()
	caller, _ := w.caller()
	ids := make([]string, 0, n)
	for i := range n {
		ids = append(ids, w.commitStatusRequest(caller, w.sha(i)))
	}
	return ids
}

func (w *world) commitStatusRequest(caller approvals.Caller, sha string) string {
	w.t.Helper()
	created, err := commitstatus.New(w.conn).Create(w.ctx, caller, commitstatus.NewRequest{
		Owner: "dlddu", Repo: "pocket-aide", SHA: sha, State: "success", Context: approvalContext, Requester: "agent",
	})
	w.must(err)
	return created.ID
}

func (w *world) sha(i int) string { return fmt.Sprintf("%040x", w.n*1000+i+1) }

func (w *world) devices(n int) []string {
	w.t.Helper()
	tokens := make([]string, 0, n)
	for i := range n {
		token := fmt.Sprintf("fcm-token-%d-%d", w.n, i)
		w.must(devicetokens.New(w.conn).Upsert(w.ctx, w.userID, token, devicetokens.PlatformAndroid, "기기"))
		tokens = append(tokens, token)
	}
	return tokens
}

func (w *world) awaitPushes(tokens []string) {
	w.t.Helper()
	w.eventually("every device to be pushed to", func() bool { return w.fcm.sentTo(tokens) == len(tokens) })
}

func (w *world) eventually(what string, ok func() bool) {
	w.t.Helper()
	deadline := time.Now().Add(30 * time.Second)
	for !ok() {
		if time.Now().After(deadline) {
			w.t.Fatalf("timed out waiting for %s", what)
		}
		time.Sleep(20 * time.Millisecond)
	}
}

func (w *world) mailbox(name string, messages int) string {
	w.t.Helper()
	email := fmt.Sprintf("%s-%d@example.com", name, w.n)
	w.imap.addMailbox(w.t, email, mailPassword, messages)
	return email
}

func (w *world) mailAccount(name string, messages int) int64 {
	w.t.Helper()
	cipher, err := mail.NewCipher("1", w.mailKey)
	w.must(err)
	account, err := mail.NewStore(w.conn, cipher).Add(w.ctx, w.userID, mail.Credentials{
		Email: w.mailbox(name, messages), Password: mailPassword, Host: "127.0.0.1", Port: imapsPort,
	})
	w.must(err)
	return account.ID
}

func (w *world) conversation() chat.Session {
	w.t.Helper()
	conv, err := chat.New(w.conn).Conversation(w.ctx, w.userID)
	w.must(err)
	return conv
}

func (w *world) chatSession() *fakeSession {
	w.t.Helper()
	s := w.platform.add(fmt.Sprintf("pocket-aide-chat-%d", w.userID), "codex-chat")
	w.must(chat.New(w.conn).SetPlatform(w.ctx, w.userID, w.conversation().ID, s.ID, 0))
	return s
}

func (w *world) chatMessages(n int) []int64 {
	w.t.Helper()
	conv := w.conversation()
	w.insertMany(n, `INSERT INTO chat_messages (session_id, role, content) VALUES (?, ?, ?)`, func(i int) []any {
		return []any{conv.ID, []string{"user", "assistant"}[i%2], fmt.Sprintf("메시지 %d", i+1)}
	})
	rows, err := w.conn.QueryContext(w.ctx, `SELECT id FROM chat_messages WHERE session_id = ? ORDER BY id`, conv.ID)
	w.must(err)
	defer func() { _ = rows.Close() }()
	ids := []int64{}
	for rows.Next() {
		var id int64
		w.must(rows.Scan(&id))
		ids = append(ids, id)
	}
	w.must(rows.Err())
	return ids
}

// sentRequests stores n messages with the platform's receipts; the newest is
// still running and the others are done.
func (w *world) sentRequests(s *fakeSession, n int) []int64 {
	w.t.Helper()
	conv := w.conversation()
	ids := make([]int64, 0, n)
	for i := range n {
		ticket := fmt.Sprintf("sent-%d-%d", w.n, i)
		msg, err := chat.New(w.conn).AppendRequest(w.ctx, w.userID, conv.ID, fmt.Sprintf("요청 %d", i+1), ticket, i+1)
		w.must(err)
		state := "done"
		if i == n-1 {
			state = "running"
		}
		w.platform.inspect(s, func(s *fakeSession) { s.receipts[ticket] = state })
		ids = append(ids, msg.ID)
	}
	return ids
}

func (w *world) attachment(name string) string {
	w.t.Helper()
	saved := w.send(w.t, w.upload(name))
	var out struct {
		Attachment struct {
			ID string `json:"id"`
		} `json:"attachment"`
	}
	if err := saved.decode(&out); err != nil || out.Attachment.ID == "" {
		w.t.Fatalf("seed an attachment: %d %s", saved.Status, saved.Body)
	}
	return out.Attachment.ID
}

const photoBytes = 2 << 20

func (w *world) upload(name string) apiRequest {
	photo := append([]byte("\x89PNG\r\n\x1a\n"), bytes.Repeat([]byte{0, 1, 2, 3}, photoBytes/4)...)
	return apiRequest{
		Method: "POST", Path: "/api/chat/attachments?filename=" + name, Bearer: w.token,
		ContentType: "application/octet-stream", Body: photo[:photoBytes],
	}
}

type reviewPull struct {
	repo      string
	number    int
	forbidden bool
}

func (p reviewPull) sha() string { return fmt.Sprintf("%040x", p.number) }

func (p reviewPull) url() string {
	return fmt.Sprintf("https://github.com/%s/pull/%d", p.repo, p.number)
}

var reviewPulls = []reviewPull{
	{repo: "dlddu/pocket-aide", number: 529},
	{repo: "dlddu/pocket-aide", number: 527},
	{repo: "dlddu/pocket-aide", number: 526},
	{repo: "dlddu/session-platform", number: 291, forbidden: true},
}

func taskID(i int) string { return fmt.Sprintf("task-%03d", i) }

// seedReviewTask gives the session 120 tasks — two pages of the task list — and
// one of them in review with the pull requests linked from its turns.
func seedReviewTask(platform *platformFake, github *githubFake, session *fakeSession, pulls []reviewPull) {
	for _, p := range pulls {
		github.setPull(p.repo, p.number, fakePull{Title: fmt.Sprintf("PR %d", p.number), SHA: p.sha(), Forbidden: p.forbidden})
	}
	text := func(s string) *string { return &s }
	platform.inspect(session, func(s *fakeSession) {
		for i := range 119 {
			s.tasks = append(s.tasks, map[string]any{
				"task": map[string]any{"id": taskID(i + 1), "title": taskTitle(taskID(i + 1)), "status": "completed",
					"updated_at": "2026-12-20T00:00:00Z"},
				"turns_total": 3,
			})
		}
		s.tasks = append(s.tasks, map[string]any{
			"task": map[string]any{"id": reviewTask, "title": taskTitle(reviewTask), "status": "review",
				"updated_at": "2026-12-23T11:00:00Z"},
			"turns_total": 12,
		})
		turns := make([]chat.TaskTurn, 12)
		for i := range turns {
			turns[i] = chat.TaskTurn{
				ID: int64(i + 1), Request: text(fmt.Sprintf("요청 %d", i+1)), Response: text("처리했습니다"),
				RequestedAt: "2026-12-23T10:00:00Z", Artifacts: []string{}, Choices: []chat.TaskTurnChoice{},
			}
		}
		for i := range pulls {
			p := pulls[len(pulls)-1-i]
			turns[i].Artifacts = []string{p.url()}
		}
		s.turns[reviewTask] = turns
	})
}

func (w *world) reviewSession(pulls []reviewPull) *fakeSession {
	w.t.Helper()
	s := w.chatSession()
	seedReviewTask(w.platform, w.github, s, pulls)
	return s
}

// expect checks the status and the values at dotted JSON paths; "#" is a length.
func (w *world) expect(got apiResponse, status int, want map[string]any) {
	w.t.Helper()
	if got.Status != status {
		w.t.Errorf("status = %d, want %d", got.Status, status)
		return
	}
	if want == nil {
		if len(got.Body) != 0 {
			w.t.Errorf("body = %s, want none", got.Body)
		}
		return
	}
	var root any
	dec := json.NewDecoder(bytes.NewReader(got.Body))
	dec.UseNumber()
	if err := dec.Decode(&root); err != nil {
		w.t.Errorf("the response is not JSON: %v", err)
		return
	}
	for path, value := range want {
		found, ok := lookup(root, path)
		if !ok {
			w.t.Errorf("the response has no %s", path)
		} else if fmt.Sprint(found) != fmt.Sprint(value) {
			w.t.Errorf("%s = %v, want %v", path, found, value)
		}
	}
}

func lookup(v any, path string) (any, bool) {
	for _, key := range strings.Split(path, ".") {
		switch node := v.(type) {
		case map[string]any:
			next, ok := node[key]
			if !ok {
				return nil, false
			}
			v = next
		case []any:
			if key == "#" {
				v = len(node)
				continue
			}
			i, err := strconv.Atoi(key)
			if err != nil || i >= len(node) {
				return nil, false
			}
			v = node[i]
		default:
			return nil, false
		}
	}
	return v, true
}
