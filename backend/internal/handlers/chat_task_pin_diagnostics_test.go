package handlers_test

import (
	"context"
	"errors"
	"net/http"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/go-chi/chi/v5"

	"github.com/dlddu/pocket-aide/backend/internal/approvals"
	"github.com/dlddu/pocket-aide/backend/internal/auth"
	"github.com/dlddu/pocket-aide/backend/internal/chat"
	"github.com/dlddu/pocket-aide/backend/internal/db"
	"github.com/dlddu/pocket-aide/backend/internal/handlers"
)

type pinReadBody struct {
	Events           []chat.TaskPinEvent   `json:"events"`
	Count            int                   `json:"count"`
	Total            int                   `json:"total"`
	NextBefore       *int64                `json:"next_before"`
	Findings         []chat.TaskPinFinding `json:"findings"`
	FindingCounts    map[string]int        `json:"finding_counts"`
	Capacity         int                   `json:"capacity"`
	RetentionSeconds int                   `json:"retention_seconds"`
}

func newPinEnv(t *testing.T) *approvalEnv {
	t.Helper()
	conn, err := db.Open(filepath.Join(t.TempDir(), "pins.db"))
	if err != nil {
		t.Fatalf("db open: %v", err)
	}
	t.Cleanup(func() { _ = conn.Close() })
	env := &approvalEnv{t: t, conn: conn, reviewer: &fakeReviewer{tokens: map[string]string{}}, now: time.Unix(1_800_000_000, 0)}
	store := approvals.NewWithClock(conn, env.clock)
	pins := chat.NewTaskPinEventsWithClock(conn, env.clock)

	r := chi.NewRouter()
	r.Group(func(p chi.Router) {
		p.Use(auth.Middleware(subVerifier{}, conn))
		p.Post("/api/approval-keys", handlers.IssueApprovalKey(store))
		p.Post("/api/chat/task-pin-diagnostics", handlers.PostChatTaskPinDiagnostics(pins))
	})
	r.Group(func(x chi.Router) {
		x.Use(handlers.CallerKeyMiddleware(store, env.reviewer))
		x.Get("/api/external/task-pin-diagnostics", handlers.GetExternalTaskPinDiagnostics(pins))
	})
	env.router = r
	return env
}

func pinEvent(seq int64, at time.Time, kind string, stored, shown []string) map[string]any {
	return map[string]any{
		"install": "00000000000000aa", "seq": seq, "at": at.UnixMilli(), "process": "cccccccc", "vm": "aaaaaaaa",
		"kind": kind, "session": "000000000a01", "stored": stored, "shown": shown,
	}
}

func readPins(t *testing.T, env *approvalEnv, key, query string) pinReadBody {
	t.Helper()
	rec := env.do(http.MethodGet, "/api/external/task-pin-diagnostics"+query, key, nil)
	expectCode(t, rec, http.StatusOK, "read pins"+query)
	return decodeApproval[pinReadBody](t, rec)
}

// The app writes as whoever is signed in, and a caller reads the history of
// whoever registered it. Neither can name anybody else.
func TestTaskPinDiagnosticsFollowTheirOwner(t *testing.T) {
	env := newPinEnv(t)
	alice, bob := env.issue("alice", "homelab-k3s-mcp"), env.issue("bob", "bob-ci")

	rec := env.do(http.MethodPost, "/api/chat/task-pin-diagnostics", "oidc-alice", map[string]any{"events": []any{
		pinEvent(1, env.now, "list_refreshed", []string{"000000000001", "000000000002"}, []string{"000000000001", "000000000002"}),
		pinEvent(2, env.now, "list_refreshed", []string{"000000000001"}, []string{"000000000001"}),
		pinEvent(3, env.now, "작업 본문", nil, nil),
	}})
	expectCode(t, rec, http.StatusOK, "record")
	if got := decodeApproval[map[string]int](t, rec); got["kept"] != 2 || got["dropped"] != 1 {
		t.Fatalf("record = %v, want the unknown kind dropped on its own", got)
	}

	got := readPins(t, env, alice.Key, "")
	if got.Total != 2 || got.Events[0].Seq != 1 || got.RetentionSeconds != 30*24*3600 || got.Capacity != chat.TaskPinPerUserCap {
		t.Fatalf("alice = %+v", got)
	}
	if len(got.Findings) != 1 || got.Findings[0].Kind != "stored_pins_missing" || got.FindingCounts["suspected_loss"] != 1 {
		t.Fatalf("findings = %+v / %v, want the lost pin", got.Findings, got.FindingCounts)
	}
	for _, query := range []string{"", "?user_id=1", "?user=alice"} {
		if other := readPins(t, env, bob.Key, query); other.Total != 0 || len(other.Findings) != 0 {
			t.Fatalf("bob%s = %+v, want nothing of alice's", query, other)
		}
	}

	// The app's login does not read, and a caller key does not write.
	expectCode(t, env.do(http.MethodGet, "/api/external/task-pin-diagnostics", "oidc-alice", nil), http.StatusUnauthorized, "login reads")
	expectCode(t, env.do(http.MethodPost, "/api/chat/task-pin-diagnostics", alice.Key, map[string]any{"events": []any{}}), http.StatusUnauthorized, "caller writes")
	expectCode(t, env.do(http.MethodGet, "/api/external/task-pin-diagnostics", "", nil), http.StatusUnauthorized, "nobody reads")

	env.now = env.now.Add(chat.TaskPinRetention)
	if late := readPins(t, env, alice.Key, ""); late.Total != 0 || late.Events == nil {
		t.Fatalf("after 30 days = %+v, want an empty list", late)
	}
}

// Pages walk backwards without a hole or a repeat, and every page carries the
// findings of the whole history.
func TestTaskPinDiagnosticsPageBackwards(t *testing.T) {
	env := newPinEnv(t)
	key := env.issue("alice", "homelab-k3s-mcp").Key
	events := []any{}
	for seq := int64(1); seq <= 5; seq++ {
		stored := []string{"000000000001"}
		if seq > 1 {
			stored = []string{}
		}
		events = append(events, pinEvent(seq, env.now, "list_refreshed", stored, stored))
	}
	expectCode(t, env.do(http.MethodPost, "/api/chat/task-pin-diagnostics", "oidc-alice", map[string]any{"events": events}), http.StatusOK, "record")

	seqs := []int64{}
	query := "?limit=2"
	for range 3 {
		page := readPins(t, env, key, query)
		if len(page.Findings) != 1 || page.Total != 5 {
			t.Fatalf("page %s = %+v, want the one finding on every page", query, page)
		}
		own := []int64{}
		for _, e := range page.Events {
			own = append(own, e.Seq)
		}
		seqs = append(own, seqs...)
		if page.NextBefore == nil {
			break
		}
		query = "?limit=2&before=" + itoa(*page.NextBefore)
	}
	if len(seqs) != 5 || seqs[0] != 1 || seqs[4] != 5 {
		t.Fatalf("walked %v, want 1..5", seqs)
	}
	for _, bad := range []string{"?limit=0", "?limit=501", "?limit=x", "?before=-1"} {
		expectCode(t, env.do(http.MethodGet, "/api/external/task-pin-diagnostics"+bad, key, nil), http.StatusBadRequest, bad)
	}
}

type brokenPins struct{}

func (brokenPins) Record(context.Context, int64, []chat.TaskPinEvent) (int, error) {
	return 0, errors.New("disk path /data/pocket-aide.db")
}

func (brokenPins) List(context.Context, int64) ([]chat.TaskPinRow, error) {
	return nil, errors.New("disk path /data/pocket-aide.db")
}

// A failure is said as a failure — never as an empty history — and does not
// carry the server's own words out.
func TestTaskPinDiagnosticsFailuresAreNotEmptyHistories(t *testing.T) {
	env := newPinEnv(t)
	key := env.issue("alice", "homelab-k3s-mcp").Key
	store := approvals.NewWithClock(env.conn, env.clock)
	r := chi.NewRouter()
	r.With(auth.Middleware(subVerifier{}, env.conn)).Post("/w", handlers.PostChatTaskPinDiagnostics(brokenPins{}))
	r.With(handlers.CallerKeyMiddleware(store, env.reviewer)).Get("/r", handlers.GetExternalTaskPinDiagnostics(brokenPins{}))
	env.router = r

	write := env.do(http.MethodPost, "/w", "oidc-alice", map[string]any{"events": []any{}})
	expectCode(t, write, http.StatusInternalServerError, "write")
	read := env.do(http.MethodGet, "/r", key, nil)
	expectCode(t, read, http.StatusInternalServerError, "read")
	if strings.Contains(write.Body.String()+read.Body.String(), "/data") {
		t.Fatal("the answer leaked the server's error")
	}
}
