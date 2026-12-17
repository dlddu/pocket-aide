package handlers_test

import (
	"net/http"
	"path/filepath"
	"testing"
	"time"

	"github.com/go-chi/chi/v5"

	"github.com/dlddu/pocket-aide/backend/internal/approvals"
	"github.com/dlddu/pocket-aide/backend/internal/auth"
	"github.com/dlddu/pocket-aide/backend/internal/db"
	"github.com/dlddu/pocket-aide/backend/internal/debugsession"
	"github.com/dlddu/pocket-aide/backend/internal/handlers"
)

type debugEnv struct {
	*approvalEnv
	now time.Time
}

// newDebugEnv wires the agent's half and the app's half onto one router, so a
// test can walk the whole loop: the agent opens a session with its caller
// credential, the app finds it on its own poll with its sign-in, writes what it
// sees, and the agent reads the same id back.
func newDebugEnv(t *testing.T) *debugEnv {
	t.Helper()
	conn, err := db.Open(filepath.Join(t.TempDir(), "debug.db"))
	if err != nil {
		t.Fatalf("db open: %v", err)
	}
	t.Cleanup(func() { _ = conn.Close() })
	base := &approvalEnv{t: t, conn: conn, reviewer: &fakeReviewer{tokens: map[string]string{}}, now: time.Unix(1_800_000_000, 0)}
	env := &debugEnv{approvalEnv: base, now: time.Unix(1_800_000_000, 0)}
	keys := approvals.NewWithClock(conn, base.clock)
	store := debugsession.NewWithClock(func() time.Time { return env.now })

	r := chi.NewRouter()
	r.Group(func(p chi.Router) {
		p.Use(auth.Middleware(subVerifier{}, conn))
		p.Post("/api/approval-keys", handlers.IssueApprovalKey(keys))
		p.Get("/api/debug-sessions/active", handlers.GetActiveDebugSession(store))
		p.Post("/api/debug-sessions/{id}/activate", handlers.ActivateDebugSession(store))
		p.Post("/api/debug-sessions/{id}/observations", handlers.PostDebugSessionObservations(store))
	})
	r.Group(func(x chi.Router) {
		x.Use(handlers.CallerKeyMiddleware(keys, base.reviewer))
		x.Post("/api/external/debug-sessions", handlers.CreateExternalDebugSession(store))
		x.Get("/api/external/debug-sessions/{id}", handlers.GetExternalDebugSession(store))
	})
	base.router = r
	return env
}

type debugSessionBody struct {
	ID           string                     `json:"id"`
	Requester    string                     `json:"requester"`
	Aspects      []string                   `json:"aspects"`
	Status       string                     `json:"status"`
	PolledAt     *time.Time                 `json:"polled_at"`
	ActivatedAt  *time.Time                 `json:"activated_at"`
	Observations []debugsession.Observation `json:"observations"`
	Dropped      int                        `json:"dropped"`
}

type debugPollBody struct {
	Session *debugSessionBody `json:"session"`
}

type debugWriteBody struct {
	Kept    int    `json:"kept"`
	Dropped int    `json:"dropped"`
	Status  string `json:"status"`
}

func (e *debugEnv) open(key string, body map[string]any) debugSessionBody {
	e.t.Helper()
	rec := e.do(http.MethodPost, "/api/external/debug-sessions", key, body)
	expectCode(e.t, rec, http.StatusCreated, "open debug session")
	return decodeApproval[debugSessionBody](e.t, rec)
}

func (e *debugEnv) pollApp(sub string) debugPollBody {
	e.t.Helper()
	rec := e.do(http.MethodGet, "/api/debug-sessions/active", "oidc-"+sub, nil)
	expectCode(e.t, rec, http.StatusOK, "app poll by "+sub)
	return decodeApproval[debugPollBody](e.t, rec)
}

func (e *debugEnv) readAgent(key, id string) debugSessionBody {
	e.t.Helper()
	rec := e.do(http.MethodGet, "/api/external/debug-sessions/"+id, key, nil)
	expectCode(e.t, rec, http.StatusOK, "agent reads "+id)
	return decodeApproval[debugSessionBody](e.t, rec)
}

// One pass of what the app can answer about the build and the screen it is
// actually running — the reading an agent cannot get any other way.
func (e *debugEnv) pass(at int64) []debugsession.Observation {
	return []debugsession.Observation{
		{At: at, Item: "platform", Value: "android"},
		{At: at, Item: "app_version", Value: "1.42.0"},
		{At: at, Item: "app_build", Value: "4210"},
		{At: at, Item: "os_version", Value: "35"},
		{At: at, Item: "device_model", Value: "Pixel-8"},
		{At: at, Item: "screen_height_dp", Value: "852"},
		{At: at, Item: "font_scale", Value: "1.3"},
		{At: at, Item: "dark_mode", Value: "true"},
		{At: at, Item: "backend_reachable", Value: "true"},
		{At: at, Item: "chat_tab_visible", Value: "true"},
	}
}

// The whole loop, end to end and in the order it actually happens: the agent
// opens a session without touching the phone, the app finds it on its own poll,
// turns debugging mode on, writes what it sees, and the agent reads that same
// id and gets the answer. Each step is checked for what the step before it
// could not have told the agent.
func TestDebugSessionLoopFromAgentToAppAndBack(t *testing.T) {
	env := newDebugEnv(t)
	key := env.issue("alice", "homelab-k3s-mcp")

	// Nothing to do before an agent asks — the app's poll is cheap and says so.
	if idle := env.pollApp("alice"); idle.Session != nil {
		t.Fatalf("poll before any session = %+v, want none", idle.Session)
	}

	opened := env.open(key.Key, map[string]any{"requester": "Claude Code 세션 — 채팅 탭 조사"})
	if opened.ID == "" || opened.Status != debugsession.StatusPending {
		t.Fatalf("opened = %+v, want an id and %q", opened, debugsession.StatusPending)
	}
	// Opening one does not reach the phone, so the agent must not read it as
	// debugging being on.
	if opened.ActivatedAt != nil || opened.PolledAt != nil {
		t.Fatalf("opened = %+v, want neither polled nor activated", opened)
	}

	env.now = env.now.Add(20 * time.Second)
	found := env.pollApp("alice")
	if found.Session == nil || found.Session.ID != opened.ID {
		t.Fatalf("app poll = %+v, want session %s", found.Session, opened.ID)
	}
	if found.Session.Status != debugsession.StatusPending {
		t.Fatalf("poll status = %q, want still pending until the app says it turned debugging on", found.Session.Status)
	}
	// The agent can now tell "the app is running" from "the app has not run".
	if seen := env.readAgent(key.Key, opened.ID); seen.PolledAt == nil || seen.ActivatedAt != nil {
		t.Fatalf("after the poll the agent sees %+v, want polled but not yet active", seen)
	}

	expectCode(t, env.do(http.MethodPost, "/api/debug-sessions/"+opened.ID+"/activate", "oidc-alice", nil), http.StatusOK, "app activates")
	active := env.readAgent(key.Key, opened.ID)
	if active.Status != debugsession.StatusActive || active.ActivatedAt == nil {
		t.Fatalf("after activate the agent sees %+v, want %q", active, debugsession.StatusActive)
	}
	if len(active.Observations) != 0 {
		t.Fatalf("observations = %+v, want none yet — debugging mode is on, collecting has not finished", active.Observations)
	}

	at := env.now.UnixMilli()
	rec := env.do(http.MethodPost, "/api/debug-sessions/"+opened.ID+"/observations", "oidc-alice", map[string]any{"observations": env.pass(at)})
	expectCode(t, rec, http.StatusOK, "app records a pass")
	if wrote := decodeApproval[debugWriteBody](t, rec); wrote.Kept != 10 || wrote.Dropped != 0 {
		t.Fatalf("record = %+v, want 10 kept", wrote)
	}

	got := env.readAgent(key.Key, opened.ID)
	if len(got.Observations) != 10 {
		t.Fatalf("agent reads %d observations, want 10", len(got.Observations))
	}
	byItem := map[string]debugsession.Observation{}
	for _, o := range got.Observations {
		byItem[o.Item] = o
	}
	if byItem["app_version"].Value != "1.42.0" {
		t.Errorf("app_version = %q, want the build the phone is actually on", byItem["app_version"].Value)
	}
	// The aspect is the server's own classification, not something the app
	// said, so an agent can group the answer without trusting the device.
	if byItem["font_scale"].Aspect != debugsession.AspectDisplay {
		t.Errorf("font_scale aspect = %q, want %q", byItem["font_scale"].Aspect, debugsession.AspectDisplay)
	}
	if byItem["backend_reachable"].Aspect != debugsession.AspectConnectivity {
		t.Errorf("backend_reachable aspect = %q, want %q", byItem["backend_reachable"].Aspect, debugsession.AspectConnectivity)
	}
}

// A session belongs to the person whose app it debugs. Another person's app
// never sees it on a poll, and another person's caller cannot read it — it is
// not found rather than forbidden, because whether the id exists is not theirs
// to learn either.
func TestDebugSessionsFollowTheirOwner(t *testing.T) {
	env := newDebugEnv(t)
	aliceKey := env.issue("alice", "homelab-k3s-mcp")
	bobKey := env.issue("bob", "bob-ci")

	opened := env.open(aliceKey.Key, map[string]any{"requester": "agent"})

	if other := env.pollApp("bob"); other.Session != nil {
		t.Fatalf("bob's app poll = %+v, want nothing — the session is alice's", other.Session)
	}
	expectCode(t, env.do(http.MethodGet, "/api/external/debug-sessions/"+opened.ID, bobKey.Key, nil), http.StatusNotFound, "bob's caller reads alice's session")
	expectCode(t, env.do(http.MethodPost, "/api/debug-sessions/"+opened.ID+"/activate", "oidc-bob", nil), http.StatusNotFound, "bob's app activates alice's session")
	expectCode(t, env.do(http.MethodPost, "/api/debug-sessions/"+opened.ID+"/observations", "oidc-bob",
		map[string]any{"observations": env.pass(env.now.UnixMilli())}), http.StatusNotFound, "bob's app writes into alice's session")

	// And alice's session is untouched by any of that.
	if still := env.readAgent(aliceKey.Key, opened.ID); still.Status != debugsession.StatusPending || len(still.Observations) != 0 {
		t.Fatalf("alice's session = %+v, want untouched", still)
	}
}

// What the app may write is the server's list, not the app's. An item the
// server does not know, and an item outside the aspects the agent asked for,
// are both dropped and counted — that refusal is what keeps the session from
// becoming a way to carry the conversation off the phone.
func TestDebugSessionRefusesItemsOutsideWhatWasAsked(t *testing.T) {
	env := newDebugEnv(t)
	key := env.issue("alice", "homelab-k3s-mcp")
	opened := env.open(key.Key, map[string]any{
		"requester": "agent",
		"aspects":   []string{debugsession.AspectAppBuild, debugsession.AspectConnectivity},
	})

	at := env.now.UnixMilli()
	rec := env.do(http.MethodPost, "/api/debug-sessions/"+opened.ID+"/observations", "oidc-alice", map[string]any{
		"observations": []debugsession.Observation{
			{At: at, Item: "app_version", Value: "1.42.0"},
			{At: at, Item: "backend_latency_ms", Value: "184"},
			{At: at, Item: "dark_mode", Value: "true"},                       // display was not asked for
			{At: at, Item: "last_message", Value: "hello"},                   // not an item at all
			{At: at, Item: "app_version", Value: "안녕하세요 오늘 날씨가"},             // outside the value set
			{At: at, Item: "device_model", Value: "https://example.com/x?y"}, // ditto, and not asked for
			// An app that names the aspect itself does not get to choose it.
			{At: at, Aspect: debugsession.AspectDisplay, Item: "app_build", Value: "4210"},
		},
	})
	expectCode(t, rec, http.StatusOK, "record a mixed batch")
	wrote := decodeApproval[debugWriteBody](t, rec)
	if wrote.Kept != 3 || wrote.Dropped != 4 {
		t.Fatalf("record = %+v, want 3 kept and 4 dropped", wrote)
	}

	got := env.readAgent(key.Key, opened.ID)
	if len(got.Observations) != 3 || got.Dropped != 4 {
		t.Fatalf("session = %+v, want the 3 it could keep and a count of 4 refused", got)
	}
	for _, o := range got.Observations {
		if o.Aspect != debugsession.AspectAppBuild && o.Aspect != debugsession.AspectConnectivity {
			t.Errorf("observation %+v sits outside the asked-for aspects", o)
		}
	}
}

// An agent that asks for something this app cannot collect is told so, rather
// than left reading an answer that looks complete.
func TestDebugSessionCreateRefusalsAreDistinguished(t *testing.T) {
	env := newDebugEnv(t)
	key := env.issue("alice", "homelab-k3s-mcp")

	for name, body := range map[string]any{
		"no requester":    map[string]any{"requester": "   "},
		"unknown aspect":  map[string]any{"requester": "agent", "aspects": []string{"messages"}},
		"ttl under floor": map[string]any{"requester": "agent", "ttl_seconds": 5},
		"ttl over cap":    map[string]any{"requester": "agent", "ttl_seconds": 10800},
		"not a body":      "not json",
	} {
		rec := env.do(http.MethodPost, "/api/external/debug-sessions", key.Key, body)
		expectCode(t, rec, http.StatusBadRequest, "open with "+name)
	}
	if idle := env.pollApp("alice"); idle.Session != nil {
		t.Fatalf("a refused create left %+v behind", idle.Session)
	}
}

// Debugging mode does not stay on because an agent forgot. Past the ttl the
// app is told the session is gone rather than being left collecting, and the
// agent reads the session as expired rather than as empty.
func TestDebugSessionExpiryStopsCollecting(t *testing.T) {
	env := newDebugEnv(t)
	key := env.issue("alice", "homelab-k3s-mcp")
	opened := env.open(key.Key, map[string]any{"requester": "agent", "ttl_seconds": 60})

	env.now = env.now.Add(61 * time.Second)
	if expired := env.readAgent(key.Key, opened.ID); expired.Status != debugsession.StatusExpired {
		t.Fatalf("status = %q, want %q", expired.Status, debugsession.StatusExpired)
	}
	expectCode(t, env.do(http.MethodPost, "/api/debug-sessions/"+opened.ID+"/activate", "oidc-alice", nil), http.StatusGone, "activate an expired session")
	expectCode(t, env.do(http.MethodPost, "/api/debug-sessions/"+opened.ID+"/observations", "oidc-alice",
		map[string]any{"observations": env.pass(env.now.UnixMilli())}), http.StatusGone, "record into an expired session")
	if idle := env.pollApp("alice"); idle.Session != nil {
		t.Fatalf("poll = %+v, want nothing once it expired", idle.Session)
	}
}

// The agent's half sits behind the caller middleware and the app's half behind
// the app's own sign-in, and the two credentials do not cross over.
func TestDebugSessionAccessIsLimited(t *testing.T) {
	env := newDebugEnv(t)
	key := env.issue("alice", "homelab-k3s-mcp")
	opened := env.open(key.Key, map[string]any{"requester": "agent"})

	for _, c := range []struct{ name, bearer string }{
		{"no credential", ""},
		{"unknown key", "nope"},
		{"the app's own token", "oidc-alice"},
	} {
		expectCode(t, env.do(http.MethodPost, "/api/external/debug-sessions", c.bearer, map[string]any{"requester": "agent"}), http.StatusUnauthorized, "open with "+c.name)
		expectCode(t, env.do(http.MethodGet, "/api/external/debug-sessions/"+opened.ID, c.bearer, nil), http.StatusUnauthorized, "read with "+c.name)
	}
	expectCode(t, env.do(http.MethodGet, "/api/debug-sessions/active", key.Key, nil), http.StatusUnauthorized, "poll with a caller key")
	expectCode(t, env.do(http.MethodPost, "/api/debug-sessions/"+opened.ID+"/observations", key.Key,
		map[string]any{"observations": []any{}}), http.StatusUnauthorized, "record with a caller key")
}

// homelab-k3s-mcp reaches the agent's half with its projected ServiceAccount
// token, the same credential as the presence and diagnostics routes.
func TestDebugSessionAcceptsServiceAccountCaller(t *testing.T) {
	env := newDebugEnv(t)
	env.reviewer.tokens["sa-token-mcp"] = "homelab-k3s-mcp/homelab-k3s-mcp"
	expectCode(t, env.registerSA("alice", "homelab-k3s-mcp", "homelab-k3s-mcp/homelab-k3s-mcp"), http.StatusCreated, "register SA")

	opened := env.open("sa-token-mcp", map[string]any{"requester": "Claude Code 세션"})
	if found := env.pollApp("alice"); found.Session == nil || found.Session.ID != opened.ID {
		t.Fatalf("app poll = %+v, want session %s", found.Session, opened.ID)
	}
	if got := env.readAgent("sa-token-mcp", opened.ID); got.ID != opened.ID {
		t.Fatalf("read = %+v, want session %s", got, opened.ID)
	}
}
