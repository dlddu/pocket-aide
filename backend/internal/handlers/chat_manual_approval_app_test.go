package handlers_test

import (
	"crypto/rand"
	"crypto/rsa"
	"crypto/x509"
	"encoding/json"
	"encoding/pem"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"sync"
	"testing"

	"github.com/dlddu/pocket-aide/backend/internal/commitstatus"
)

// scopedGitHub is GitHub with token permissions enforced: a token opens only
// what it was minted for, and nothing once it is revoked.
type scopedGitHub struct {
	mu     sync.Mutex
	calls  []string
	mints  []map[string]string
	live   map[string]map[string]string
	refuse map[string]int
}

func newScopedApp(t *testing.T) (*commitstatus.App, *scopedGitHub) {
	t.Helper()
	gh := &scopedGitHub{live: map[string]map[string]string{}, refuse: map[string]int{}}
	srv := httptest.NewServer(gh)
	t.Cleanup(srv.Close)
	key, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatal(err)
	}
	app, err := commitstatus.NewApp("Iv1.test",
		pem.EncodeToMemory(&pem.Block{Type: "RSA PRIVATE KEY", Bytes: x509.MarshalPKCS1PrivateKey(key)}), srv.URL)
	if err != nil {
		t.Fatal(err)
	}
	return app, gh
}

func (g *scopedGitHub) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	g.mu.Lock()
	defer g.mu.Unlock()
	const repo = "/repos/dlddu/pocket-aide"
	call := r.Method + " " + strings.TrimPrefix(r.URL.Path, repo)
	g.calls = append(g.calls, call)
	answer := func(status int, v any) {
		w.WriteHeader(status)
		_ = json.NewEncoder(w).Encode(v)
	}
	if status := g.refuse[call]; status != 0 {
		answer(status, map[string]string{"message": "Resource not accessible by integration"})
		return
	}
	token := strings.TrimPrefix(r.Header.Get("Authorization"), "Bearer ")
	needs := func(name, level string) bool {
		if g.live[token][name] == level {
			return true
		}
		answer(http.StatusForbidden, map[string]string{"message": "the token lacks " + name + ": " + level})
		return false
	}
	switch call {
	case "GET /installation":
		answer(http.StatusOK, map[string]any{"id": 77, "permissions": map[string]string{
			"metadata": "read", "pull_requests": "read", "statuses": "write"}})
	case "POST /app/installations/77/access_tokens":
		var in struct {
			Repositories []string          `json:"repositories"`
			Permissions  map[string]string `json:"permissions"`
		}
		_ = json.NewDecoder(r.Body).Decode(&in)
		if !slices.Equal(in.Repositories, []string{"pocket-aide"}) {
			answer(http.StatusUnprocessableEntity, map[string]string{"message": "one repository only"})
			return
		}
		g.mints = append(g.mints, in.Permissions)
		minted := "token-" + string(rune('a'+len(g.mints)))
		g.live[minted] = in.Permissions
		answer(http.StatusCreated, map[string]string{"token": minted})
	case "DELETE /installation/token":
		delete(g.live, token)
		w.WriteHeader(http.StatusNoContent)
	case "GET /pulls/411":
		if needs("pull_requests", "read") {
			answer(http.StatusOK, map[string]any{"number": 411, "state": "open",
				"head": map[string]string{"sha": manualHeadSHA}, "base": map[string]string{"ref": "main"}})
		}
	case "GET /rules/branches/main":
		if needs("metadata", "read") {
			answer(http.StatusOK, []any{map[string]any{"type": "required_status_checks", "parameters": map[string]any{
				"required_status_checks": []any{map[string]string{"context": manualContext}}}}})
		}
	case "GET /commits/" + manualHeadSHA + "/status":
		if needs("statuses", "read") {
			answer(http.StatusOK, map[string]any{"statuses": []any{}})
		}
	case "POST /statuses/" + manualHeadSHA:
		if needs("statuses", "write") {
			answer(http.StatusCreated, map[string]any{"id": 990001})
		}
	default:
		answer(http.StatusNotFound, map[string]string{"message": "Not Found"})
	}
}

func (g *scopedGitHub) count(call string) int {
	g.mu.Lock()
	defer g.mu.Unlock()
	n := 0
	for _, c := range g.calls {
		if c == call {
			n++
		}
	}
	return n
}

func TestManualApprovalApproveLooksTheInstallationUpOnceAndKeepsTwoTokens(t *testing.T) {
	env := manualApprovalRouter(t, manualApprovalTurnsPage, true)
	id := fileManualApproval(t, env)
	app, gh := newScopedApp(t)
	env.route(app, app)

	code, out := decideManualApproval(t, env, "approve", id, requestBody(411, manualHeadSHA), 1)
	if code != http.StatusOK || out.Request.Status != "APPROVED" {
		t.Fatalf("approve = %d %+v, calls %v", code, out, gh.calls)
	}
	for call, want := range map[string]int{
		"GET /installation": 1, "POST /app/installations/77/access_tokens": 2, "DELETE /installation/token": 2,
		"GET /pulls/411": 1, "GET /rules/branches/main": 1, "GET /commits/" + manualHeadSHA + "/status": 1,
		"POST /statuses/" + manualHeadSHA: 1,
	} {
		if n := gh.count(call); n != want {
			t.Errorf("%s called %d times, want %d", call, n, want)
		}
	}
	if len(gh.calls) != 9 {
		t.Errorf("GitHub calls = %v, want 9", gh.calls)
	}
	mints, _ := json.Marshal(gh.mints)
	if string(mints) != `[{"metadata":"read","pull_requests":"read","statuses":"read"},{"statuses":"write"}]` {
		t.Errorf("minted %s, want a read-only token and a separate one for the write alone", mints)
	}
	if len(gh.live) != 0 {
		t.Errorf("tokens left alive: %d", len(gh.live))
	}
}

func TestManualApprovalDecisionNeverMintsAWriteTokenItShouldNot(t *testing.T) {
	for _, tc := range []struct {
		name, verb string
		refuse     string
		mints      int
		code       int
		reason     string
		status     string
	}{
		{"reject", "reject", "", 1, http.StatusOK, "", "REJECTED"},
		{"pull request forbidden", "approve", "GET /pulls/411", 1, http.StatusServiceUnavailable, "manual_approval_forbidden", "PENDING"},
		{"app not allowed on the repository", "approve", "GET /installation", 0, http.StatusServiceUnavailable, "manual_approval_forbidden", "PENDING"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			env := manualApprovalRouter(t, manualApprovalTurnsPage, true)
			id := fileManualApproval(t, env)
			app, gh := newScopedApp(t)
			if tc.refuse != "" {
				gh.refuse[tc.refuse] = http.StatusForbidden
			}
			env.route(app, app)

			code, out := decideManualApproval(t, env, tc.verb, id, requestBody(411, manualHeadSHA), 1)
			if code != tc.code || out.Code != tc.reason {
				t.Errorf("%s = %d %q, want %d %q", tc.verb, code, out.Code, tc.code, tc.reason)
			}
			if got := requestStatus(t, env, id); got != tc.status {
				t.Errorf("request = %s, want %s", got, tc.status)
			}
			if len(gh.mints) != tc.mints || gh.count("POST /statuses/"+manualHeadSHA) != 0 {
				t.Errorf("mints %v, calls %v: want %d read token and no write", gh.mints, gh.calls, tc.mints)
			}
			for _, minted := range gh.mints {
				if minted["statuses"] != "read" {
					t.Errorf("minted %v, want read access only", minted)
				}
			}
			if len(gh.live) != 0 {
				t.Errorf("tokens left alive: %d", len(gh.live))
			}
		})
	}
}

func TestManualApprovalForbiddenWriteStaysPending(t *testing.T) {
	env := manualApprovalRouter(t, manualApprovalTurnsPage, true)
	id := fileManualApproval(t, env)
	app, gh := newScopedApp(t)
	gh.refuse["POST /statuses/"+manualHeadSHA] = http.StatusForbidden
	env.route(app, app)

	code, out := decideManualApproval(t, env, "approve", id, requestBody(411, manualHeadSHA), 1)
	if code != http.StatusBadGateway || out.Code != "manual_approval_write_failed" || out.Request.Status != "PENDING" {
		t.Errorf("forbidden write = %d %s %s, want it kept pending", code, out.Code, out.Request.Status)
	}
	if len(gh.live) != 0 {
		t.Errorf("tokens left alive: %d", len(gh.live))
	}
}

func TestInboxApprovalStillLooksTheInstallationUp(t *testing.T) {
	env := manualApprovalRouter(t, manualApprovalTurnsPage, true)
	id := fileManualApproval(t, env)
	app, gh := newScopedApp(t)
	env.route(app, app)

	rec := chatDo(t, env.router, http.MethodPost, "/api/commit-status-requests/"+id+"/approve", map[string]any{}, 1)
	if rec.Code != http.StatusOK {
		t.Fatalf("approve = %d %s", rec.Code, rec.Body.String())
	}
	want := []string{"GET /installation", "POST /app/installations/77/access_tokens", "POST /statuses/" + manualHeadSHA, "DELETE /installation/token"}
	if !slices.Equal(gh.calls, want) {
		t.Errorf("GitHub calls = %v, want %v", gh.calls, want)
	}
}
