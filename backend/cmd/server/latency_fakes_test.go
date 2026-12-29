//go:build latency

package main

import (
	"bytes"
	"crypto/sha256"
	"crypto/tls"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/emersion/go-imap/v2"
	"github.com/emersion/go-imap/v2/imapserver"
	"github.com/emersion/go-imap/v2/imapserver/imapmemserver"

	"github.com/dlddu/pocket-aide/backend/internal/chat"
	"github.com/dlddu/pocket-aide/backend/internal/sessions"
)

func reply(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}

func fallback(rec *recorder, boundary string) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		rec.reject("%s has no answer for %s %s", boundary, r.Method, r.URL.RequestURI())
		reply(w, http.StatusNotFound, map[string]string{"message": "Not Found"})
	}
}

type fakePull struct {
	Title     string
	SHA       string
	Forbidden bool
}

type githubFake struct {
	*http.ServeMux
	mu       sync.Mutex
	pulls    map[string]fakePull
	tokens   map[string]string
	minted   int
	statuses map[string]string
}

func githubLatency(r *http.Request) time.Duration {
	if strings.HasSuffix(r.URL.Path, "/installation") || strings.HasPrefix(r.URL.Path, "/app/installations/") ||
		r.URL.Path == "/installation/token" {
		return githubAuthLatency
	}
	return githubAPILatency
}

func newGitHubFake(rec *recorder) *githubFake {
	g := &githubFake{
		ServeMux: http.NewServeMux(), pulls: map[string]fakePull{},
		tokens: map[string]string{}, statuses: map[string]string{},
	}
	g.HandleFunc("/", fallback(rec, "github"))
	g.HandleFunc("GET /repos/{owner}/{repo}/installation", func(w http.ResponseWriter, r *http.Request) {
		if strings.Count(r.Header.Get("Authorization"), ".") != 2 {
			reply(w, http.StatusUnauthorized, map[string]string{"message": "A JSON web token could not be decoded"})
			return
		}
		reply(w, http.StatusOK, map[string]any{"id": 4242, "permissions": map[string]string{
			"metadata": "read", "pull_requests": "read", "statuses": "write",
		}})
	})
	g.HandleFunc("POST /app/installations/4242/access_tokens", func(w http.ResponseWriter, r *http.Request) {
		var in struct {
			Repositories []string `json:"repositories"`
		}
		if json.NewDecoder(r.Body).Decode(&in) != nil || len(in.Repositories) == 0 {
			reply(w, http.StatusUnprocessableEntity, map[string]string{"message": "repositories required"})
			return
		}
		g.mu.Lock()
		defer g.mu.Unlock()
		g.minted++
		token := fmt.Sprintf("installation-token-%d", g.minted)
		g.tokens[token] = strings.Join(in.Repositories, ",")
		reply(w, http.StatusCreated, map[string]string{"token": token})
	})
	g.HandleFunc("DELETE /installation/token", func(w http.ResponseWriter, r *http.Request) {
		g.mu.Lock()
		defer g.mu.Unlock()
		delete(g.tokens, strings.TrimPrefix(r.Header.Get("Authorization"), "Bearer "))
		w.WriteHeader(http.StatusNoContent)
	})
	g.HandleFunc("GET /repos/{owner}/{repo}/pulls/{number}", g.authorized(func(w http.ResponseWriter, r *http.Request) {
		number, _ := strconv.Atoi(r.PathValue("number"))
		g.mu.Lock()
		pull, ok := g.pulls[pullKey(r.PathValue("owner")+"/"+r.PathValue("repo"), number)]
		g.mu.Unlock()
		switch {
		case !ok:
			reply(w, http.StatusNotFound, map[string]string{"message": "Not Found"})
		case pull.Forbidden:
			reply(w, http.StatusForbidden, map[string]string{"message": "Resource not accessible by integration"})
		default:
			reply(w, http.StatusOK, map[string]any{
				"number": number, "title": pull.Title, "state": "open", "merged": false,
				"head": map[string]string{"sha": pull.SHA}, "base": map[string]string{"ref": "main"},
			})
		}
	}))
	g.HandleFunc("GET /repos/{owner}/{repo}/rules/branches/main", g.authorized(func(w http.ResponseWriter, _ *http.Request) {
		reply(w, http.StatusOK, []any{
			map[string]any{"type": "pull_request"},
			map[string]any{"type": "required_status_checks", "parameters": map[string]any{
				"required_status_checks": []any{
					map[string]any{"context": "ci-success", "integration_id": 15368},
					map[string]any{"context": approvalContext},
				},
			}},
		})
	}))
	g.HandleFunc("GET /repos/{owner}/{repo}/commits/{sha}/status", g.authorized(func(w http.ResponseWriter, _ *http.Request) {
		reply(w, http.StatusOK, map[string]any{"statuses": []any{
			map[string]string{"context": approvalContext, "state": "pending"},
		}})
	}))
	g.HandleFunc("POST /repos/{owner}/{repo}/statuses/{sha}", g.authorized(func(w http.ResponseWriter, r *http.Request) {
		var in struct {
			State   string `json:"state"`
			Context string `json:"context"`
		}
		_ = json.NewDecoder(r.Body).Decode(&in)
		g.mu.Lock()
		defer g.mu.Unlock()
		g.statuses[r.PathValue("sha")+" "+in.Context] = in.State
		reply(w, http.StatusCreated, map[string]any{"id": 990001})
	}))
	return g
}

func pullKey(repo string, number int) string { return repo + "#" + strconv.Itoa(number) }

func (g *githubFake) authorized(next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		g.mu.Lock()
		repos, ok := g.tokens[strings.TrimPrefix(r.Header.Get("Authorization"), "Bearer ")]
		g.mu.Unlock()
		if !ok || !slices.Contains(strings.Split(repos, ","), r.PathValue("repo")) {
			reply(w, http.StatusUnauthorized, map[string]string{"message": "Bad credentials"})
			return
		}
		next(w, r)
	}
}

func (g *githubFake) setPull(repo string, number int, pull fakePull) {
	g.mu.Lock()
	defer g.mu.Unlock()
	g.pulls[pullKey(repo, number)] = pull
}

func (g *githubFake) status(sha, context string) string {
	g.mu.Lock()
	defer g.mu.Unlock()
	return g.statuses[sha+" "+context]
}

type fakeSession struct {
	sessions.Session
	world      int
	transcript string
	seq        int
	receipts   map[string]string
	digests    map[string]bool
	written    []string
	steered    []string
	tasks      []map[string]any
	turns      map[string][]chat.TaskTurn
	round      map[string]any
}

type platformFake struct {
	*http.ServeMux
	mu       sync.Mutex
	world    int
	created  int
	sessions map[string]*fakeSession
}

const (
	monitorRun     = "run-7"
	monitorReceipt = "handover-2"
)

func newPlatformFake(rec *recorder) *platformFake {
	p := &platformFake{ServeMux: http.NewServeMux(), sessions: map[string]*fakeSession{}}
	p.HandleFunc("/", fallback(rec, "session-platform"))
	p.HandleFunc("GET /api/v1/config", func(w http.ResponseWriter, _ *http.Request) {
		reply(w, http.StatusOK, map[string]any{
			"claudeCode": map[string]any{"defaultModel": "claude-opus", "models": []string{"claude-opus", "claude-sonnet"}},
			"workloadTypes": []any{
				map[string]any{"type": "claude-code", "label": "Claude Code", "takesModel": true, "input": "prompt",
					"defaultModel": "claude-opus", "models": []string{"claude-opus", "claude-sonnet"}},
				map[string]any{"type": "codex-chat", "label": "Codex", "takesModel": false, "input": "prompt"},
			},
		})
	})
	p.HandleFunc("GET /api/v1/sessions", func(w http.ResponseWriter, _ *http.Request) {
		p.mu.Lock()
		defer p.mu.Unlock()
		out := []sessions.Session{}
		for _, s := range p.sessions {
			if s.world == p.world {
				out = append(out, s.Session)
			}
		}
		reply(w, http.StatusOK, map[string]any{"sessions": out})
	})
	p.HandleFunc("POST /api/v1/sessions", func(w http.ResponseWriter, r *http.Request) {
		var in struct {
			Name         string `json:"name"`
			WorkloadType string `json:"workloadType"`
			Model        string `json:"model"`
		}
		if json.NewDecoder(r.Body).Decode(&in) != nil || in.Name == "" || in.WorkloadType == "" {
			reply(w, http.StatusBadRequest, map[string]string{"error": "name and workloadType are required"})
			return
		}
		s := p.add(in.Name, in.WorkloadType)
		p.mu.Lock()
		defer p.mu.Unlock()
		s.Model = in.Model
		reply(w, http.StatusCreated, s.Session)
	})
	p.session("GET /api/v1/sessions/{id}", func(w http.ResponseWriter, _ *http.Request, s *fakeSession) {
		reply(w, http.StatusOK, s.Session)
	})
	p.session("DELETE /api/v1/sessions/{id}", func(w http.ResponseWriter, _ *http.Request, s *fakeSession) {
		delete(p.sessions, s.ID)
		w.WriteHeader(http.StatusNoContent)
	})
	p.session("POST /api/v1/sessions/{id}/read", platformRead)
	p.session("POST /api/v1/sessions/{id}/write", func(w http.ResponseWriter, r *http.Request, s *fakeSession) {
		var in struct {
			Payload     string   `json:"payload"`
			Attachments []string `json:"attachments"`
		}
		if json.NewDecoder(r.Body).Decode(&in) != nil || in.Payload == "" {
			reply(w, http.StatusBadRequest, map[string]string{"error": "payload is required"})
			return
		}
		for _, digest := range in.Attachments {
			if !s.digests[digest] {
				reply(w, http.StatusBadRequest, map[string]string{"error": "unknown attachment"})
				return
			}
		}
		s.written = append(s.written, in.Payload)
		s.finishTurn("답: " + in.Payload)
		ticket := fmt.Sprintf("ticket-%d", s.seq)
		s.receipts[ticket] = "done"
		reply(w, http.StatusOK, map[string]any{"session": s.Session, "ticket": ticket, "accepted_seq": s.seq})
	})
	for action, state := range map[string]string{"switch": "active", "snapshot": "snapshot"} {
		p.session("POST /api/v1/sessions/{id}/"+action, func(w http.ResponseWriter, _ *http.Request, s *fakeSession) {
			s.State = state
			reply(w, http.StatusOK, s.Session)
		})
	}
	p.session("POST /api/v1/sessions/{id}/steer", func(w http.ResponseWriter, r *http.Request, s *fakeSession) {
		var in struct {
			Text   string `json:"text"`
			Ticket string `json:"ticket"`
			Lane   string `json:"lane"`
		}
		_ = json.NewDecoder(r.Body).Decode(&in)
		if in.Lane != "monitor" && s.receipts[in.Ticket] != "running" {
			reply(w, http.StatusConflict, map[string]any{"status": "refused", "reason": "not running"})
			return
		}
		s.steered = append(s.steered, in.Text)
		reply(w, http.StatusOK, map[string]any{"status": "applied", "ticket": in.Ticket,
			"target": map[string]any{"ticket": in.Ticket, "seq": 1, "state": "running"}})
	})
	p.session("POST /api/v1/sessions/{id}/plugins/refresh", func(w http.ResponseWriter, _ *http.Request, _ *fakeSession) {
		reply(w, http.StatusOK, map[string]any{"state": "refreshed", "revision": "rev-9",
			"added": []string{"codex-session"}, "updated": []string{}, "removed": []string{}})
	})
	p.session("POST /api/v1/sessions/{id}/attachments", func(w http.ResponseWriter, r *http.Request, s *fakeSession) {
		raw, _ := io.ReadAll(r.Body)
		sum := sha256.Sum256(raw)
		digest := hex.EncodeToString(sum[:])
		s.digests[digest] = true
		reply(w, http.StatusOK, map[string]any{"attachment": map[string]any{"digest": digest, "bytes": len(raw)}})
	})
	p.session("GET /api/v1/sessions/{id}/work/tasks", platformTasks)
	p.session("GET /api/v1/sessions/{id}/work/tasks/{task}/turns", platformTurns)
	p.session("POST /api/v1/sessions/{id}/work/tasks/{task}/review-answers", func(w http.ResponseWriter, r *http.Request, s *fakeSession) {
		var in struct {
			Text string `json:"text"`
		}
		_ = json.NewDecoder(r.Body).Decode(&in)
		turns := s.turns[r.PathValue("task")]
		turn := chat.TaskTurn{ID: int64(len(turns) + 1), Request: &in.Text, RequestedAt: "2026-12-23T11:30:00Z"}
		s.turns[r.PathValue("task")] = append(turns, turn)
		reply(w, http.StatusCreated, map[string]any{"turn": turn})
	})
	p.session("GET /api/v1/sessions/{id}/work/monitor", func(w http.ResponseWriter, _ *http.Request, _ *fakeSession) {
		reply(w, http.StatusOK, map[string]any{
			"paired": true,
			"lane":   map[string]any{"observed": true, "epoch": monitorRun, "working": true, "finished": 1},
			"activity": map[string]any{"observed": true, "kept": 2, "turns": []any{
				map[string]any{"ticket": "handover-1", "state": "done", "seq": 1, "status": "ok", "ended_at": "2026-12-23T11:00:00Z"},
				map[string]any{"ticket": monitorReceipt, "state": "running", "seq": 2, "started_at": "2026-12-23T11:20:00Z"},
			}},
		})
	})
	p.session("GET /api/v1/sessions/{id}/work/monitor/round", func(w http.ResponseWriter, _ *http.Request, s *fakeSession) {
		reply(w, http.StatusOK, s.round)
	})
	p.session("PUT /api/v1/sessions/{id}/work/monitor/round", func(w http.ResponseWriter, r *http.Request, s *fakeSession) {
		var in struct {
			Enabled  bool   `json:"enabled"`
			Interval string `json:"interval"`
		}
		_ = json.NewDecoder(r.Body).Decode(&in)
		s.round["enabled"], s.round["interval"] = in.Enabled, in.Interval
		reply(w, http.StatusOK, s.round)
	})
	return p
}

func (p *platformFake) session(pattern string, h func(http.ResponseWriter, *http.Request, *fakeSession)) {
	p.HandleFunc(pattern, func(w http.ResponseWriter, r *http.Request) {
		p.mu.Lock()
		defer p.mu.Unlock()
		s, ok := p.sessions[r.PathValue("id")]
		if !ok {
			reply(w, http.StatusNotFound, map[string]string{"error": "session not found"})
			return
		}
		h(w, r, s)
	})
}

func (p *platformFake) add(name, workload string) *fakeSession {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.created++
	s := &fakeSession{
		Session: sessions.Session{
			ID: fmt.Sprintf("session-%d", p.created), Name: name, WorkloadType: workload, State: "active",
			CreatedAt: "2026-12-23T09:00:00Z", LastAccess: fmt.Sprintf("2026-12-23T10:%02d:00Z", p.created%60),
		},
		world: p.world, receipts: map[string]string{}, digests: map[string]bool{}, turns: map[string][]chat.TaskTurn{},
		round: map[string]any{"paired": true, "enabled": true, "interval": "10m", "nextRunAt": "2026-12-23T12:00:00Z", "runs": 3},
	}
	p.sessions[s.ID] = s
	return s
}

func (p *platformFake) inspect(s *fakeSession, read func(*fakeSession)) {
	p.mu.Lock()
	defer p.mu.Unlock()
	read(s)
}

func (s *fakeSession) finishTurn(answer string) {
	s.seq++
	s.transcript += fmt.Sprintf("\x1esession-platform input seq=%d\n질문\n\x1esession-platform output seq=%d\n%s\n\x1esession-platform end seq=%d status=ok\n",
		s.seq, s.seq, answer, s.seq)
}

func platformRead(w http.ResponseWriter, r *http.Request, s *fakeSession) {
	var in struct {
		Offset int    `json:"offset"`
		Ticket string `json:"ticket"`
		Lane   string `json:"lane"`
	}
	_ = json.NewDecoder(r.Body).Decode(&in)
	switch {
	case in.Lane == "monitor":
		reply(w, http.StatusOK, map[string]any{"turn": map[string]any{
			"ticket": in.Ticket, "epoch": monitorRun, "seq": 1, "state": "done", "status": "ok",
			"ended_at": "2026-12-23T11:00:00Z", "final_answer": "배포 완료", "events_collected": true,
			"events": []any{
				map[string]any{"kind": "tool", "tool": "kubectl", "status": "started"},
				map[string]any{"kind": "message", "text": "롤아웃을 확인했습니다"},
			},
		}})
	case in.Ticket != "":
		state := s.receipts[in.Ticket]
		if state == "" {
			state = "absent"
		}
		reply(w, http.StatusOK, map[string]any{"turn": map[string]any{"ticket": in.Ticket, "state": state, "endStatus": "ok"}})
	case in.Offset > len(s.transcript):
		reply(w, http.StatusBadRequest, map[string]string{"error": "offset past the end"})
	default:
		reply(w, http.StatusOK, sessions.ReadResult{Session: &s.Session, Payload: s.transcript[in.Offset:], NextOffset: int64(len(s.transcript))})
	}
}

func platformTasks(w http.ResponseWriter, r *http.Request, s *fakeSession) {
	limit, _ := strconv.Atoi(r.URL.Query().Get("limit"))
	start := 0
	if after := r.URL.Query().Get("after_id"); after != "" {
		start = 1 + slices.IndexFunc(s.tasks, func(row map[string]any) bool { return row["task"].(map[string]any)["id"] == after })
	}
	page := s.tasks[start:]
	out := map[string]any{}
	if limit > 0 && len(page) > limit {
		page = page[:limit]
		out["next_cursor"] = page[limit-1]["task"].(map[string]any)["id"]
	}
	out["tasks"] = page
	reply(w, http.StatusOK, out)
}

func platformTurns(w http.ResponseWriter, r *http.Request, s *fakeSession) {
	task := r.PathValue("task")
	turns, ok := s.turns[task]
	if !ok {
		reply(w, http.StatusNotFound, map[string]string{"error": "task not found"})
		return
	}
	query := r.URL.Query()
	limit, _ := strconv.Atoi(query.Get("limit"))
	if limit == 0 {
		limit = 50
	}
	out := chat.TaskTurnPage{TaskID: task, Task: chat.TaskTurnTask{ID: task, Title: taskTitle(task), Status: "review"}}
	page := []chat.TaskTurn{}
	if query.Has("before_turn_id") {
		out.Order = chat.TaskTurnOrderDesc
		before, _ := strconv.ParseInt(query.Get("before_turn_id"), 10, 64)
		for _, turn := range slices.Backward(turns) {
			if before == 0 || turn.ID < before {
				page = append(page, turn)
			}
		}
	} else {
		after, _ := strconv.ParseInt(query.Get("after_turn_id"), 10, 64)
		for _, turn := range turns {
			if turn.ID > after {
				page = append(page, turn)
			}
		}
	}
	if len(page) > limit {
		page = page[:limit]
		out.NextCursor = page[limit-1].ID
	}
	out.Turns = page
	reply(w, http.StatusOK, out)
}

func taskTitle(id string) string { return "작업 " + id }

type fcmFake struct {
	*http.ServeMux
	mu   sync.Mutex
	sent map[string]int
}

func newFCMFake(rec *recorder) *fcmFake {
	f := &fcmFake{ServeMux: http.NewServeMux(), sent: map[string]int{}}
	f.HandleFunc("/", fallback(rec, "fcm"))
	f.HandleFunc("POST /token", func(w http.ResponseWriter, _ *http.Request) {
		reply(w, http.StatusOK, map[string]any{"access_token": "fcm-access", "token_type": "Bearer", "expires_in": 3600})
	})
	f.HandleFunc("POST /v1/projects/"+latencyFCMProject+"/messages:send", func(w http.ResponseWriter, r *http.Request) {
		var in struct {
			Message struct {
				Token string `json:"token"`
			} `json:"message"`
		}
		if json.NewDecoder(r.Body).Decode(&in) != nil || in.Message.Token == "" {
			reply(w, http.StatusBadRequest, map[string]string{"error": "no token"})
			return
		}
		f.mu.Lock()
		defer f.mu.Unlock()
		f.sent[in.Message.Token]++
		reply(w, http.StatusOK, map[string]string{"name": "projects/latency/messages/1"})
	})
	return f
}

func (f *fcmFake) sentTo(tokens []string) int {
	f.mu.Lock()
	defer f.mu.Unlock()
	n := 0
	for _, token := range tokens {
		n += f.sent[token]
	}
	return n
}

type imapFake struct {
	mem *imapmemserver.Server
}

// Accounts are always connected on this port: mail.Service.Connect takes a host
// but no port.
const imapsPort = 993

func startIMAPFake(t *testing.T, rec *recorder, cert tls.Certificate) *imapFake {
	t.Helper()
	ln, err := net.Listen("tcp", fmt.Sprintf("127.0.0.1:%d", imapsPort))
	if err != nil {
		t.Fatalf("listen for the IMAP fake: %v (without root: sudo sysctl -w net.ipv4.ip_unprivileged_port_start=%d)", err, imapsPort)
	}
	f := &imapFake{mem: imapmemserver.New()}
	srv := imapserver.New(&imapserver.Options{
		NewSession: func(*imapserver.Conn) (imapserver.Session, *imapserver.GreetingData, error) {
			return f.mem.NewSession(), nil, nil
		},
		Caps:         imap.CapSet{imap.CapIMAP4rev1: {}, imap.CapIMAP4rev2: {}},
		InsecureAuth: true,
	})
	go func() { _ = srv.Serve(imapListener{ln, rec, &tls.Config{Certificates: []tls.Certificate{cert}}}) }()
	t.Cleanup(func() { _ = srv.Close() })
	return f
}

func (f *imapFake) addMailbox(t *testing.T, email, password string, messages int) {
	t.Helper()
	user := imapmemserver.NewUser(email, password)
	if err := user.Create("INBOX", nil); err != nil {
		t.Fatal(err)
	}
	base := time.Date(2026, 12, 23, 9, 0, 0, 0, time.UTC)
	for i := range messages {
		at := base.Add(time.Duration(i) * time.Minute)
		raw := fmt.Sprintf("From: sender@example.com\r\nSubject: 메일 %d\r\nDate: %s\r\nMessage-Id: <%d@latency>\r\n\r\n본문 %d\r\n",
			i+1, at.Format(time.RFC1123Z), i, i+1)
		if _, err := user.Append("INBOX", imapLiteral{bytes.NewReader([]byte(raw))}, &imap.AppendOptions{Time: at}); err != nil {
			t.Fatal(err)
		}
	}
	f.mem.AddUser(user)
}

type imapLiteral struct{ *bytes.Reader }

func (l imapLiteral) Size() int64 { return int64(l.Len()) }

type imapListener struct {
	net.Listener
	rec *recorder
	cfg *tls.Config
}

func (l imapListener) Accept() (net.Conn, error) {
	conn, err := l.Listener.Accept()
	if err != nil {
		return nil, err
	}
	return &imapConn{Conn: tls.Server(conn, l.cfg), rec: l.rec}, nil
}

type imapConn struct {
	net.Conn
	rec     *recorder
	greeted sync.Once
}

func (c *imapConn) wait(command string) {
	start := time.Now()
	time.Sleep(imapLatency)
	c.rec.add(boundaryCall{Boundary: "imap", Method: command, Path: c.LocalAddr().String(), Latency: imapLatency, Start: start, End: time.Now()})
}

func (c *imapConn) Write(p []byte) (int, error) {
	c.greeted.Do(func() { c.wait("CONNECT") })
	return c.Conn.Write(p)
}

func (c *imapConn) Read(p []byte) (int, error) {
	n, err := c.Conn.Read(p)
	if n > 0 {
		c.wait(imapCommand(p[:n]))
	}
	return n, err
}

// imapCommand names the command without its arguments, which carry the password.
func imapCommand(line []byte) string {
	fields := strings.Fields(string(line))
	switch {
	case len(fields) < 2:
		return "DATA"
	case strings.EqualFold(fields[1], "UID") && len(fields) > 2:
		return "UID " + strings.ToUpper(fields[2])
	}
	return strings.ToUpper(fields[1])
}
