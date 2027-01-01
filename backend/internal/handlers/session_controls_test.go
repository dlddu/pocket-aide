package handlers_test

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"
)

func (f *fakePlatform) set(id, key string, value any) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.sessions[id][key] = value
}

func (f *fakePlatform) answer(id, action string, status int, body string) {
	f.mu.Lock()
	defer f.mu.Unlock()
	call := "POST /api/v1/sessions/" + id + "/" + action
	f.statusFor[call], f.bodyFor[call] = status, body
}

func (f *fakePlatform) sent(id, action string) string {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.bodies["POST /api/v1/sessions/"+id+"/"+action]
}

func decodeSessionBody[T any](t *testing.T, rec *httptest.ResponseRecorder) T {
	t.Helper()
	var out T
	if err := json.Unmarshal(rec.Body.Bytes(), &out); err != nil {
		t.Fatalf("decode %s: %v", rec.Body.String(), err)
	}
	return out
}

type coded struct {
	Code string `json:"code"`
}

const stopTicket = "run1-7"

func stopBody() map[string]any {
	return map[string]any{"ticket": stopTicket, "seq": 7, "text": " 그만해 주세요 "}
}

func TestSessionSupportsFollowsWorkload(t *testing.T) {
	fx := newSessionFixture(t)
	type view struct {
		ID       string   `json:"id"`
		Supports []string `json:"supports"`
	}
	want := map[string][]string{}
	both := []string{"refresh-plugins", "stop-turn"}
	for workload, supports := range map[string][]string{
		"shell": {}, "claude-code": {}, "minimax-code": {}, "future-kind": {},
		"codex-task": both, "codex-manager": both, "codex-chat": both,
	} {
		id := fx.platform.seed(workload, workload, "2026-12-23T00:00:00Z")
		want[id] = supports
		one := decodeSessionBody[view](t, doTodo(t, fx.router, http.MethodGet, "/api/sessions/"+id, nil, 1))
		if one.Supports == nil || !slices.Equal(one.Supports, supports) {
			t.Errorf("%s: got supports %v want %v", workload, one.Supports, supports)
		}
	}
	list := decodeSessionBody[struct {
		Sessions []view `json:"sessions"`
	}](t, doTodo(t, fx.router, http.MethodGet, "/api/sessions", nil, 1))
	if len(list.Sessions) != len(want) {
		t.Fatalf("list: got %d sessions want %d", len(list.Sessions), len(want))
	}
	for _, s := range list.Sessions {
		if !slices.Equal(s.Supports, want[s.ID]) {
			t.Errorf("list %s: got %v want %v", s.ID, s.Supports, want[s.ID])
		}
	}
}

func TestSessionReadNamesOnlyTheRunningTurn(t *testing.T) {
	fx := newSessionFixture(t)
	id := fx.platform.seed("work", "codex-task", "2026-12-23T00:00:00Z")
	type view struct {
		Payload     string `json:"payload"`
		NextOffset  int64  `json:"nextOffset"`
		RunningTurn *struct {
			Ticket string `json:"ticket"`
			Seq    int    `json:"seq"`
		} `json:"runningTurn"`
	}
	fx.platform.answer(id, "read", http.StatusOK, `{"payload":"out","nextOffset":3,"turns":[
		{"ticket":"run1-6","epoch":"run1","seq":6,"state":"done","status":"ok","final_answer":"secret answer"},
		{"ticket":"run1-7","epoch":"run1","seq":7,"state":"running"}]}`)
	rec := doTodo(t, fx.router, http.MethodPost, "/api/sessions/"+id+"/read", map[string]any{"offset": 0}, 1)
	got := decodeSessionBody[view](t, rec)
	if got.Payload != "out" || got.NextOffset != 3 {
		t.Errorf("output must survive, got %+v", got)
	}
	if got.RunningTurn == nil || got.RunningTurn.Ticket != "run1-7" || got.RunningTurn.Seq != 7 {
		t.Errorf("running turn: got %+v", got.RunningTurn)
	}
	if strings.Contains(rec.Body.String(), "run1-6") {
		t.Errorf("a finished turn must not be named: %s", rec.Body.String())
	}
	if sent := fx.platform.sent(id, "read"); sent != `{"offset":0}` {
		t.Errorf("read body: got %s", sent)
	}

	fx.platform.answer(id, "read", http.StatusOK, `{"payload":"","nextOffset":3,"turns":[{"ticket":"run1-7","seq":7,"state":"done"}]}`)
	idle := decodeSessionBody[view](t, doTodo(t, fx.router, http.MethodPost, "/api/sessions/"+id+"/read", nil, 1))
	if idle.RunningTurn != nil {
		t.Errorf("no turn is running, got %+v", idle.RunningTurn)
	}
}

func TestSessionControlsReachOnlyTheChosenSession(t *testing.T) {
	fx := newSessionFixture(t)
	chosen := fx.platform.seed("chosen", "codex-task", "2026-12-23T00:00:00Z")
	other := fx.platform.seed("other", "codex-task", "2026-12-23T00:00:00Z")
	fx.platform.answer(chosen, "plugins/refresh", http.StatusOK,
		`{"session":{"id":"x","pod":"session-x-pod"},"state":"ready","added":["a"],"updated":[],"removed":["b","c"]}`)
	fx.platform.answer(chosen, "steer", http.StatusOK,
		`{"status":"applied","ticket":"run1-7","target":{"ticket":"run1-7","seq":7,"state":"running"}}`)

	rec := doTodo(t, fx.router, http.MethodPost, "/api/sessions/"+chosen+"/refresh-plugins", nil, 1)
	refreshed := decodeSessionBody[struct {
		State   string   `json:"state"`
		Added   []string `json:"added"`
		Updated []string `json:"updated"`
		Removed []string `json:"removed"`
	}](t, rec)
	if rec.Code != http.StatusOK || refreshed.State != "ready" || len(refreshed.Added) != 1 || len(refreshed.Removed) != 2 {
		t.Errorf("refresh: got %d %s", rec.Code, rec.Body.String())
	}
	if strings.Contains(rec.Body.String(), "pod") {
		t.Errorf("refresh leaks upstream detail: %s", rec.Body.String())
	}

	rec = doTodo(t, fx.router, http.MethodPost, "/api/sessions/"+chosen+"/stop", stopBody(), 1)
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `"delivery":"delivered"`) {
		t.Errorf("stop: got %d %s", rec.Code, rec.Body.String())
	}
	if sent := fx.platform.sent(chosen, "steer"); sent != `{"ticket":"run1-7","seq":7,"text":"그만해 주세요"}` {
		t.Errorf("the platform must be told which turn, sent %s", sent)
	}
	if n := fx.platform.callCount("POST /api/v1/sessions/" + other); n != 0 {
		t.Errorf("the other session received %d calls", n)
	}
}

func TestSessionControlsRefuseUnsupportedArchivedAndUnknown(t *testing.T) {
	for _, tc := range []struct {
		name, workload, state string
		status                int
		code                  string
	}{
		{"shell", "shell", "active", http.StatusNotImplemented, "session_action_unsupported"},
		{"claude-code", "claude-code", "active", http.StatusNotImplemented, "session_action_unsupported"},
		{"minimax-code", "minimax-code", "idle", http.StatusNotImplemented, "session_action_unsupported"},
		{"archived shell", "shell", "snapshot", http.StatusNotImplemented, "session_action_unsupported"},
		{"archived codex", "codex-task", "snapshot", http.StatusUnprocessableEntity, ""},
		{"unknown", "", "", http.StatusNotFound, ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			fx := newSessionFixture(t)
			id := "s-404"
			if tc.workload != "" {
				id = fx.platform.seed(tc.name, tc.workload, "2026-12-23T00:00:00Z")
				fx.platform.set(id, "state", tc.state)
			}
			for path, body := range map[string]any{"/refresh-plugins": nil, "/stop": stopBody()} {
				rec := doTodo(t, fx.router, http.MethodPost, "/api/sessions/"+id+path, body, 1)
				if rec.Code != tc.status || decodeSessionBody[coded](t, rec).Code != tc.code {
					t.Errorf("%s: got %d %s, want %d code=%q", path, rec.Code, rec.Body.String(), tc.status, tc.code)
				}
			}
			if n := fx.platform.callCount("POST"); n != 0 {
				t.Errorf("a refused action must not touch the session, got %d POSTs", n)
			}
		})
	}
}

func TestSessionRefreshPluginsTellsRefusalsApart(t *testing.T) {
	fx := newSessionFixture(t)
	id := fx.platform.seed("work", "codex-manager", "2026-12-23T00:00:00Z")
	leaky := `{"error":"refresh plugins in session pod session-x-pod: busy"}`
	for _, tc := range []struct {
		upstream, status int
		code             string
	}{
		{http.StatusConflict, http.StatusConflict, "session_turn_running"},
		{http.StatusBadGateway, http.StatusBadGateway, "plugin_refresh_failed"},
		{http.StatusUnprocessableEntity, http.StatusNotImplemented, "session_action_unsupported"},
		{http.StatusInternalServerError, http.StatusInternalServerError, ""},
	} {
		fx.platform.answer(id, "plugins/refresh", tc.upstream, leaky)
		rec := doTodo(t, fx.router, http.MethodPost, "/api/sessions/"+id+"/refresh-plugins", nil, 1)
		if rec.Code != tc.status || decodeSessionBody[coded](t, rec).Code != tc.code {
			t.Errorf("upstream %d: got %d %s", tc.upstream, rec.Code, rec.Body.String())
		}
		if strings.Contains(rec.Body.String(), "pod") {
			t.Errorf("upstream %d leaks detail: %s", tc.upstream, rec.Body.String())
		}
	}
}

func TestSessionStopKeepsDeliveryApartFromTheTurn(t *testing.T) {
	fx := newSessionFixture(t)
	id := fx.platform.seed("work", "codex-task", "2026-12-23T00:00:00Z")
	for _, tc := range []struct {
		name     string
		upstream int
		body     string
		status   int
		want     string
	}{
		{"replayed", http.StatusOK, `{"status":"applied","replayed":true,"target":{"state":"running"}}`,
			http.StatusOK, `{"delivery":"replayed","turnState":"running"}`},
		{"already ended", http.StatusConflict,
			`{"status":"rejected","reason":"run1 never had it","target":{"state":"done","endStatus":"ok"}}`,
			http.StatusConflict, `{"delivery":"refused","turnState":"done","endStatus":"ok"}`},
		{"pod replaced", http.StatusConflict, `{"status":"rejected","target":{"state":"unknown_run"}}`,
			http.StatusConflict, `{"delivery":"refused","turnState":"unknown_run"}`},
		{"held by a lifecycle operation", http.StatusConflict, `{"error":"session is locked"}`,
			http.StatusConflict, `{"error":"session is busy"}`},
		{"unreadable delivery", http.StatusOK, `applied`,
			http.StatusBadGateway, `{"error":"session platform error"}`},
		{"type refused upstream", http.StatusUnprocessableEntity, `{"error":"codex sessions only"}`,
			http.StatusNotImplemented, `{"code":"session_action_unsupported","error":"this session's workload does not take that action"}`},
	} {
		fx.platform.answer(id, "steer", tc.upstream, tc.body)
		rec := doTodo(t, fx.router, http.MethodPost, "/api/sessions/"+id+"/stop", stopBody(), 1)
		if got := strings.TrimSpace(rec.Body.String()); rec.Code != tc.status || got != tc.want {
			t.Errorf("%s: got %d %s, want %d %s", tc.name, rec.Code, got, tc.status, tc.want)
		}
	}
}

func TestSessionStopRequiresATurnAndWords(t *testing.T) {
	fx := newSessionFixture(t)
	id := fx.platform.seed("work", "codex-task", "2026-12-23T00:00:00Z")
	for name, body := range map[string]any{
		"no ticket":     map[string]any{"text": "그만"},
		"blank ticket":  map[string]any{"ticket": " ", "text": "그만"},
		"blank words":   map[string]any{"ticket": stopTicket, "text": "  "},
		"too long":      map[string]any{"ticket": stopTicket, "text": strings.Repeat("가", 4001)},
		"negative turn": map[string]any{"ticket": stopTicket, "seq": -1, "text": "그만"},
		"not an object": "그만",
	} {
		rec := doTodo(t, fx.router, http.MethodPost, "/api/sessions/"+id+"/stop", body, 1)
		if rec.Code != http.StatusBadRequest || decodeSessionBody[coded](t, rec).Code != "session_stop_invalid" {
			t.Errorf("%s: got %d %s", name, rec.Code, rec.Body.String())
		}
	}
	if n := fx.platform.callCount(""); n != 0 {
		t.Errorf("a malformed stop reached the platform %d times", n)
	}
}
