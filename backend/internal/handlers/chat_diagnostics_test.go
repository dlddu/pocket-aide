package handlers_test

import (
	"net/http"
	"path/filepath"
	"strconv"
	"testing"
	"time"

	"github.com/go-chi/chi/v5"

	"github.com/dlddu/pocket-aide/backend/internal/approvals"
	"github.com/dlddu/pocket-aide/backend/internal/auth"
	"github.com/dlddu/pocket-aide/backend/internal/chat"
	"github.com/dlddu/pocket-aide/backend/internal/db"
	"github.com/dlddu/pocket-aide/backend/internal/handlers"
)

type diagEnv struct {
	*approvalEnv
	now time.Time
}

// newDiagEnv wires the app's write and the caller's read onto one router, so a
// test can record as the phone does and then read as homelab-k3s-mcp does.
func newDiagEnv(t *testing.T) *diagEnv {
	t.Helper()
	conn, err := db.Open(filepath.Join(t.TempDir(), "diag.db"))
	if err != nil {
		t.Fatalf("db open: %v", err)
	}
	t.Cleanup(func() { _ = conn.Close() })
	base := &approvalEnv{t: t, conn: conn, reviewer: &fakeReviewer{tokens: map[string]string{}}, now: time.Unix(1_800_000_000, 0)}
	env := &diagEnv{approvalEnv: base, now: time.Unix(1_800_000_000, 0)}
	store := approvals.NewWithClock(conn, base.clock)
	diags := chat.NewDiagnosticsWithClock(func() time.Time { return env.now })

	r := chi.NewRouter()
	r.Group(func(p chi.Router) {
		p.Use(auth.Middleware(subVerifier{}, conn))
		p.Post("/api/approval-keys", handlers.IssueApprovalKey(store))
		p.Post("/api/approval-keys/{id}/revoke", handlers.RevokeApprovalKey(store))
		p.Post("/api/chat/diagnostics", handlers.PostChatDiagnostics(diags))
		p.Delete("/api/chat/diagnostics", handlers.DeleteChatDiagnostics(diags))
	})
	r.Group(func(x chi.Router) {
		x.Use(handlers.CallerKeyMiddleware(store, base.reviewer))
		x.Get("/api/external/chat-diagnostics", handlers.GetExternalChatDiagnostics(diags))
	})
	base.router = r
	return env
}

type diagReadBody struct {
	Events           []chat.DiagnosticEvent `json:"events"`
	Count            int                    `json:"count"`
	Dropped          int                    `json:"dropped"`
	Capacity         int                    `json:"capacity"`
	RetentionSeconds int                    `json:"retention_seconds"`
}

type diagWriteBody struct {
	Kept    int `json:"kept"`
	Dropped int `json:"dropped"`
}

func boolp(b bool) *bool { return &b }

// A tap on a long bubble that the text never saw: the list and the bubble see
// the pointer, the text does not, and nothing is cancelled. This is the shape
// the fault report needs told apart from a cancelled tap.
func (e *diagEnv) tallBubbleTapEvents(at int64) []chat.DiagnosticEvent {
	return []chat.DiagnosticEvent{
		{At: at, Kind: "pointer_down", Surface: "list", BubbleHeight: "gt_2vp", Scrolling: boolp(false), Streaming: boolp(false)},
		{At: at + 2, Kind: "pointer_down", Surface: "bubble", BubbleHeight: "gt_2vp", Scrolling: boolp(false)},
		{At: at + 120, Kind: "pointer_up", Surface: "bubble", Travel: "le_8dp", Duration: "le_200ms"},
	}
}

func (e *diagEnv) record(sub string, events []chat.DiagnosticEvent) diagWriteBody {
	e.t.Helper()
	rec := e.do(http.MethodPost, "/api/chat/diagnostics", "oidc-"+sub, map[string]any{"events": events})
	expectCode(e.t, rec, http.StatusOK, "record by "+sub)
	return decodeApproval[diagWriteBody](e.t, rec)
}

func (e *diagEnv) read(key string) diagReadBody {
	e.t.Helper()
	rec := e.do(http.MethodGet, "/api/external/chat-diagnostics", key, nil)
	expectCode(e.t, rec, http.StatusOK, "read diagnostics")
	return decodeApproval[diagReadBody](e.t, rec)
}

// The caller reads the events of the user who registered it, and of nobody
// else — the same attribution as chat-presence. There is no user parameter to
// pass, so another person's buffer is not addressable.
func TestChatDiagnosticsFollowCallerOwnersRecords(t *testing.T) {
	env := newDiagEnv(t)
	aliceKey := env.issue("alice", "homelab-k3s-mcp")
	bobKey := env.issue("bob", "bob-ci")

	if before := env.read(aliceKey.Key); before.Count != 0 || len(before.Events) != 0 {
		t.Fatalf("before any record = %+v, want empty", before)
	}

	at := env.now.UnixMilli()
	if got := env.record("alice", env.tallBubbleTapEvents(at)); got.Kept != 3 || got.Dropped != 0 {
		t.Fatalf("record = %+v, want 3 kept", got)
	}

	got := env.read(aliceKey.Key)
	if got.Count != 3 || len(got.Events) != 3 {
		t.Fatalf("alice's caller = %+v, want 3 events", got)
	}
	// Oldest first, so the chain reads in the order the finger made it.
	if got.Events[0].Surface != "list" || got.Events[1].Surface != "bubble" || got.Events[2].Kind != "pointer_up" {
		t.Fatalf("order = %+v, want list → bubble → up", got.Events)
	}
	if got.Events[0].BubbleHeight != "gt_2vp" {
		t.Fatalf("bubble height = %q, want gt_2vp", got.Events[0].BubbleHeight)
	}
	if got.RetentionSeconds != int(chat.DiagnosticsRetention.Seconds()) {
		t.Fatalf("retention = %d", got.RetentionSeconds)
	}
	if got.Capacity != chat.DiagnosticsPerUserCap || got.Dropped != 0 {
		t.Fatalf("capacity/dropped = %d/%d, want %d/0", got.Capacity, got.Dropped, chat.DiagnosticsPerUserCap)
	}

	if other := env.read(bobKey.Key); other.Count != 0 {
		t.Fatalf("bob's caller = %+v, want empty — alice's records are not bob's", other)
	}

	// The app can wipe its own buffer so the next trial starts clean, and that
	// wipe is scoped the same way.
	expectCode(t, env.do(http.MethodDelete, "/api/chat/diagnostics", "oidc-bob", nil), http.StatusNoContent, "bob clears")
	if still := env.read(aliceKey.Key); still.Count != 3 {
		t.Fatalf("after bob cleared = %+v, want alice's 3 untouched", still)
	}
	expectCode(t, env.do(http.MethodDelete, "/api/chat/diagnostics", "oidc-alice", nil), http.StatusNoContent, "alice clears")
	if cleared := env.read(aliceKey.Key); cleared.Count != 0 {
		t.Fatalf("after alice cleared = %+v, want empty", cleared)
	}
}

// Only the words the server knows are stored. This is what keeps message
// text, addresses and clipboard contents out of the buffer: there is no free
// string field to put them in, and an event that tries is dropped on its own
// without losing the batch around it.
func TestChatDiagnosticsRefusesWordsOutsideTheVocabulary(t *testing.T) {
	env := newDiagEnv(t)
	key := env.issue("alice", "homelab-k3s-mcp")
	at := env.now.UnixMilli()

	good := chat.DiagnosticEvent{At: at, Kind: "pointer_down", Surface: "text", BubbleHeight: "le_1vp"}
	bad := []chat.DiagnosticEvent{
		{At: at, Kind: "https://github.com/dlddu/pocket-aide", Surface: "text"},
		{At: at, Kind: "pointer_down", Surface: "그 긴 답변의 본문"},
		{At: at, Kind: "pointer_down", Surface: "text", BubbleHeight: "답의 3번째 줄"},
		{At: at, Kind: "pointer_down", Surface: "text", Reason: "user said hello"},
		{At: at, Kind: "pointer_down", Surface: "text", Target: "https://github.com/dlddu/pocket-aide"},
		{At: at, Kind: "pointer_down", Surface: "text", Target: "NOTHEX!!"},
		{At: at, Kind: "pointer_down", Surface: "text", Target: "ab"},
		{At: at, Kind: "", Surface: ""},
	}

	batch := append([]chat.DiagnosticEvent{good}, bad...)
	got := env.record("alice", batch)
	if got.Kept != 1 || got.Dropped != len(bad) {
		t.Fatalf("record = %+v, want 1 kept and %d dropped", got, len(bad))
	}

	read := env.read(key.Key)
	if read.Count != 1 {
		t.Fatalf("stored = %+v, want only the valid event", read.Events)
	}
	if read.Events[0].Target != "" || read.Events[0].Reason != "" {
		t.Fatalf("stored event = %+v, want no target or reason", read.Events[0])
	}

	// A digest the device computed is fine — it is what tells two trials apart
	// without the address ever leaving the phone.
	if hashed := env.record("alice", []chat.DiagnosticEvent{
		{At: at, Kind: "link_handler", Surface: "link", Target: "9f2c41ab", Ok: boolp(true)},
		{At: at, Kind: "system_open", Surface: "link", Target: "9f2c41ab", Ok: boolp(false), Reason: "activity_not_found"},
	}); hashed.Kept != 2 {
		t.Fatalf("digest events = %+v, want both kept", hashed)
	}
	if after := env.read(key.Key); after.Count != 3 {
		t.Fatalf("after digest events = %d, want 3", after.Count)
	}
}

// The read sits behind the same caller middleware as every other
// /api/external route, and the write behind the app's own sign-in.
func TestChatDiagnosticsAccessIsLimited(t *testing.T) {
	env := newDiagEnv(t)
	key := env.issue("alice", "homelab-k3s-mcp")
	env.record("alice", env.tallBubbleTapEvents(env.now.UnixMilli()))

	for _, c := range []struct{ name, bearer string }{
		{"no credential", ""},
		{"unknown key", "nope"},
		{"oidc token", "oidc-alice"},
	} {
		rec := env.do(http.MethodGet, "/api/external/chat-diagnostics", c.bearer, nil)
		expectCode(t, rec, http.StatusUnauthorized, "read with "+c.name)
	}
	// And the app's write refuses a caller key, so the two credentials do not
	// cross over.
	expectCode(t, env.do(http.MethodPost, "/api/chat/diagnostics", key.Key, map[string]any{"events": []any{}}), http.StatusUnauthorized, "write with caller key")
	expectCode(t, env.do(http.MethodPost, "/api/chat/diagnostics", "", map[string]any{"events": []any{}}), http.StatusUnauthorized, "write with no credential")

	expectCode(t, env.do(http.MethodPost, "/api/approval-keys/"+strconv.FormatInt(key.ID, 10)+"/revoke", "oidc-alice", nil), http.StatusOK, "revoke")
	expectCode(t, env.do(http.MethodGet, "/api/external/chat-diagnostics", key.Key, nil), http.StatusUnauthorized, "revoked key")
}

// homelab-k3s-mcp reaches the read with its projected ServiceAccount token,
// the same credential as the presence and notification routes.
func TestChatDiagnosticsAcceptsServiceAccountCaller(t *testing.T) {
	env := newDiagEnv(t)
	env.reviewer.tokens["sa-token-mcp"] = "homelab-k3s-mcp/homelab-k3s-mcp"
	expectCode(t, env.registerSA("alice", "homelab-k3s-mcp", "homelab-k3s-mcp/homelab-k3s-mcp"), http.StatusCreated, "register SA")

	if got := env.read("sa-token-mcp"); got.Count != 0 {
		t.Fatalf("before any record = %+v, want empty", got)
	}
	env.record("alice", env.tallBubbleTapEvents(env.now.UnixMilli()))
	if got := env.read("sa-token-mcp"); got.Count != 3 {
		t.Fatalf("after alice recorded = %+v, want 3", got)
	}
}

// A batch larger than the cap is trimmed rather than refused, and a body that
// is not a batch of these is refused outright.
func TestChatDiagnosticsBoundsTheBatch(t *testing.T) {
	env := newDiagEnv(t)
	key := env.issue("alice", "homelab-k3s-mcp")

	at := env.now.UnixMilli()
	big := make([]chat.DiagnosticEvent, chat.DiagnosticsMaxBatch+20)
	for i := range big {
		big[i] = chat.DiagnosticEvent{At: at + int64(i), Kind: "pointer_down", Surface: "text"}
	}
	if got := env.record("alice", big); got.Kept != chat.DiagnosticsMaxBatch {
		t.Fatalf("oversize batch = %+v, want %d kept", got, chat.DiagnosticsMaxBatch)
	}
	if read := env.read(key.Key); read.Count != chat.DiagnosticsMaxBatch {
		t.Fatalf("stored = %d, want %d", read.Count, chat.DiagnosticsMaxBatch)
	}

	expectCode(t, env.do(http.MethodPost, "/api/chat/diagnostics", "oidc-alice", "not json"), http.StatusBadRequest, "invalid body")
}

// A press that landed a few pixels under the bubble, on the rule, or on the
// button floating over the list's corner reaches the reader as the zone and
// the surface it happened on — the four cases the first round of this could
// not tell apart, because it recorded the layer and not the place.
func TestChatDiagnosticsCarryTheZoneAndTheNewSurfaces(t *testing.T) {
	env := newDiagEnv(t)
	key := env.issue("alice", "homelab-k3s-mcp")
	at := env.now.UnixMilli()

	if got := env.record("alice", []chat.DiagnosticEvent{
		{At: at, Kind: "pointer_down", Surface: "list", Zone: "below_8dp", BubbleHeight: "gt_2vp"},
		{At: at + 1, Kind: "pointer_down", Surface: "bubble", Zone: "rule", BubbleHeight: "gt_2vp"},
		{At: at + 2, Kind: "pointer_down", Surface: "list_end_button", Zone: "chip"},
		{At: at + 3, Kind: "pointer_down", Surface: "my_bubble", Zone: "text"},
		{At: at + 4, Kind: "pointer_down", Surface: "queued_bubble", Zone: "inside"},
		{At: at + 5, Kind: "pointer_down", Surface: "avatar", Zone: "outside"},
		{At: at + 6, Kind: "pointer_down", Surface: "link", Zone: "text", Target: "9f2c41ab"},
	}); got.Kept != 7 {
		t.Fatalf("record = %+v, want all 7 kept", got)
	}

	read := env.read(key.Key)
	if read.Count != 7 {
		t.Fatalf("stored = %d, want 7", read.Count)
	}
	for i, want := range []struct{ surface, zone string }{
		{"list", "below_8dp"},
		{"bubble", "rule"},
		{"list_end_button", "chip"},
		{"my_bubble", "text"},
		{"queued_bubble", "inside"},
		{"avatar", "outside"},
		{"link", "text"},
	} {
		if read.Events[i].Surface != want.surface || read.Events[i].Zone != want.zone {
			t.Fatalf("event %d = %s/%s, want %s/%s", i, read.Events[i].Surface, read.Events[i].Zone, want.surface, want.zone)
		}
	}

	// A zone outside the vocabulary is still refused — a coordinate must not
	// reach the buffer through the new field.
	if got := env.record("alice", []chat.DiagnosticEvent{
		{At: at + 7, Kind: "pointer_down", Surface: "bubble", Zone: "x=412,y=908"},
	}); got.Kept != 0 || got.Dropped != 1 {
		t.Fatalf("coordinate zone = %+v, want refused", got)
	}
}

// Filling the window past the cap says so rather than looking like a trial
// that simply began later. Not knowing that is why the first trial could not
// be read: its beginning had been pushed out in silence.
func TestChatDiagnosticsReportSaturation(t *testing.T) {
	env := newDiagEnv(t)
	key := env.issue("alice", "homelab-k3s-mcp")
	at := env.now.UnixMilli()

	over := 20
	for sent := 0; sent < chat.DiagnosticsPerUserCap+over; sent += chat.DiagnosticsMaxBatch {
		batch := make([]chat.DiagnosticEvent, chat.DiagnosticsMaxBatch)
		for i := range batch {
			batch[i] = chat.DiagnosticEvent{At: at + int64(sent+i), Kind: "pointer_down", Surface: "text", Zone: "text"}
		}
		env.record("alice", batch)
	}

	read := env.read(key.Key)
	if read.Count != chat.DiagnosticsPerUserCap {
		t.Fatalf("count = %d, want the cap %d", read.Count, chat.DiagnosticsPerUserCap)
	}
	if read.Dropped <= 0 {
		t.Fatalf("dropped = %d, want the saturation to be reported", read.Dropped)
	}

	// Clearing is how a trial starts from nothing — the events and the count of
	// what was pushed out go together.
	expectCode(t, env.do(http.MethodDelete, "/api/chat/diagnostics", "oidc-alice", nil), http.StatusNoContent, "alice clears")
	if cleared := env.read(key.Key); cleared.Count != 0 || cleared.Dropped != 0 {
		t.Fatalf("after clearing = %+v, want an empty buffer and no drops", cleared)
	}
}
