package handlers_test

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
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
	"github.com/dlddu/pocket-aide/backend/internal/appupdate"
	"github.com/dlddu/pocket-aide/backend/internal/auth"
	"github.com/dlddu/pocket-aide/backend/internal/db"
	"github.com/dlddu/pocket-aide/backend/internal/handlers"
)

const (
	alicePhone = "a0000000000000000000000000000001"
	bobPhone   = "b0000000000000000000000000000002"
)

type fakePublisher struct{}

func (fakePublisher) Authenticate(r *http.Request) (auth.ReleaseBuild, error) {
	if r.Header.Get("Authorization") != "Bearer ci" {
		return auth.ReleaseBuild{}, errors.New("not the workflow")
	}
	return auth.ReleaseBuild{CommitSHA: "c0ffee", RunID: "42"}, nil
}

type updateEnv struct {
	*approvalEnv
	store *appupdate.Store
}

func newUpdateEnv(t *testing.T) *updateEnv {
	t.Helper()
	path := filepath.Join(t.TempDir(), "update.db")
	conn, err := db.Open(path)
	if err != nil {
		t.Fatalf("db open: %v", err)
	}
	t.Cleanup(func() { _ = conn.Close() })
	base := &approvalEnv{t: t, conn: conn, reviewer: &fakeReviewer{tokens: map[string]string{}}, now: time.Unix(1_800_000_000, 0)}
	keys := approvals.NewWithClock(conn, base.clock)
	store := appupdate.NewWithClock(conn, base.clock)
	files := appupdate.NewFiles(path)
	r := chi.NewRouter()
	r.Put("/api/app-releases/{version}", handlers.PublishAppRelease(store, files, fakePublisher{}))
	r.Group(func(p chi.Router) {
		p.Use(auth.Middleware(subVerifier{}, conn))
		p.Post("/api/approval-keys", handlers.IssueApprovalKey(keys))
		p.Post("/api/approval-keys/{id}/revoke", handlers.RevokeApprovalKey(keys))
		p.Put("/api/app-update/installation", handlers.ReportAppInstallation(store))
		p.Post("/api/app-update/requests", handlers.StartAppUpdate(store))
		p.Post("/api/app-update/requests/{id}/progress", handlers.AdvanceAppUpdate(store))
		p.Get("/api/app-update/releases/{version}/apk", handlers.DownloadAppRelease(store, files))
	})
	r.Group(func(x chi.Router) {
		x.Use(handlers.CallerKeyMiddleware(keys, base.reviewer))
		x.Get("/api/external/app-updates", handlers.ListExternalAppUpdates(store))
		x.Post("/api/external/app-updates", handlers.StartExternalAppUpdate(store))
		x.Get("/api/external/app-updates/{id}", handlers.GetExternalAppUpdate(store))
	})
	base.router = r
	return &updateEnv{approvalEnv: base, store: store}
}

func (e *updateEnv) publish(token string, version int, apk, sum string) *httptest.ResponseRecorder {
	e.t.Helper()
	url := fmt.Sprintf("/api/app-releases/%d?version_name=1.0&min_sdk=26&sha256=%s", version, sum)
	req := httptest.NewRequestWithContext(context.Background(), http.MethodPut, url, bytes.NewReader([]byte(apk)))
	req.Header.Set("Authorization", "Bearer "+token)
	rec := httptest.NewRecorder()
	e.router.ServeHTTP(rec, req)
	return rec
}

func digest(s string) string {
	sum := sha256.Sum256([]byte(s))
	return hex.EncodeToString(sum[:])
}

func (e *updateEnv) release(version int) {
	e.t.Helper()
	apk := fmt.Sprintf("apk-%d", version)
	expectCode(e.t, e.publish("ci", version, apk, digest(apk)), http.StatusCreated, "publish")
}

type reportBody struct {
	Available *appupdate.Release `json:"available"`
	Request   *appupdate.Request `json:"request"`
	Target    *appupdate.Release `json:"target"`
}

func (e *updateEnv) report(sub, phone string, version int, direct bool) reportBody {
	e.t.Helper()
	rec := e.do(http.MethodPut, "/api/app-update/installation", "oidc-"+sub, map[string]any{
		"installation_id": phone, "name": sub + " phone", "version_code": version, "version_name": "1.0", "sdk_int": 34, "direct_update": direct,
	})
	expectCode(e.t, rec, http.StatusOK, "report")
	return decodeApproval[reportBody](e.t, rec)
}

type startBody struct {
	Created bool              `json:"created"`
	Request appupdate.Request `json:"request"`
}

func ask(phone string, version int) map[string]any {
	return map[string]any{"installation_id": phone, "version_code": version, "requester": "chat"}
}

func (e *updateEnv) progress(sub, id, phone, state, reason string) *httptest.ResponseRecorder {
	e.t.Helper()
	return e.do(http.MethodPost, "/api/app-update/requests/"+id+"/progress", "oidc-"+sub,
		map[string]any{"installation_id": phone, "state": state, "reason": reason})
}

func TestAppReleasePublishing(t *testing.T) {
	env := newUpdateEnv(t)
	expectCode(t, env.publish("someone", 2, "apk", digest("apk")), http.StatusUnauthorized, "publish without the workflow's token")
	expectCode(t, env.publish("ci", 2, "tampered", digest("apk")), http.StatusBadRequest, "publish with a wrong digest")
	expectCode(t, env.publish("ci", 0, "apk", digest("apk")), http.StatusBadRequest, "version zero")
	if got := env.report("alice", alicePhone, 1, true); got.Available != nil {
		t.Fatalf("available after refused publishes = %+v", got.Available)
	}
	env.release(2)
	env.release(2)
	expectCode(t, env.publish("ci", 2, "different", digest("different")), http.StatusConflict, "same version, other bytes")

	expectCode(t, env.do(http.MethodGet, "/api/app-update/releases/2/apk", "", nil), http.StatusUnauthorized, "anonymous download")
	rec := env.do(http.MethodGet, "/api/app-update/releases/2/apk", "oidc-alice", nil)
	expectCode(t, rec, http.StatusOK, "download")
	if rec.Body.String() != "apk-2" {
		t.Fatalf("downloaded %q", rec.Body.String())
	}
	expectCode(t, env.do(http.MethodGet, "/api/app-update/releases/3/apk", "oidc-alice", nil), http.StatusNotFound, "unpublished version")

	for v := 3; v <= 7; v++ {
		env.release(v)
	}
	expectCode(t, env.do(http.MethodGet, "/api/app-update/releases/2/apk", "oidc-alice", nil), http.StatusNotFound, "retired version")
	expectCode(t, env.do(http.MethodGet, "/api/app-update/releases/3/apk", "oidc-alice", nil), http.StatusOK, "fifth newest version")
}

func TestAgentStartsTheSameUpdateOnceAndSeesTheRealVersion(t *testing.T) {
	env := newUpdateEnv(t)
	key := env.issue("alice", "mcp").Key
	env.release(5)
	if got := env.report("alice", alicePhone, 4, true); got.Available == nil || got.Available.VersionCode != 5 || got.Request != nil {
		t.Fatalf("first report = %+v", got)
	}

	rec := env.do(http.MethodPost, "/api/external/app-updates", key, ask(alicePhone, 5))
	expectCode(t, rec, http.StatusCreated, "agent start")
	started := decodeApproval[startBody](t, rec)
	if !started.Created || started.Request.State != appupdate.StateRequested || started.Request.Source != "agent" {
		t.Fatalf("started = %+v", started)
	}
	id := started.Request.ID

	rec = env.do(http.MethodPost, "/api/external/app-updates", key, ask(alicePhone, 5))
	expectCode(t, rec, http.StatusOK, "agent repeats")
	if again := decodeApproval[startBody](t, rec); again.Created || again.Request.ID != id {
		t.Fatalf("repeat = %+v, want the same request", again)
	}
	rec = env.do(http.MethodPost, "/api/app-update/requests", "oidc-alice", ask(alicePhone, 5))
	expectCode(t, rec, http.StatusOK, "app joins")
	if joined := decodeApproval[startBody](t, rec); joined.Created || joined.Request.ID != id {
		t.Fatalf("app start = %+v, want the same request", joined)
	}
	env.release(6)
	expectCode(t, env.do(http.MethodPost, "/api/external/app-updates", key, ask(alicePhone, 6)), http.StatusConflict, "another version meanwhile")

	seen := env.report("alice", alicePhone, 4, true)
	if seen.Request == nil || seen.Request.ID != id || seen.Target == nil || seen.Target.VersionCode != 5 {
		t.Fatalf("app sees %+v", seen)
	}
	expectCode(t, env.progress("alice", id, alicePhone, "INSTALLED", ""), http.StatusBadRequest, "claiming installed")
	expectCode(t, env.progress("alice", id, alicePhone, "FAILED", "free text"), http.StatusBadRequest, "unknown reason")
	expectCode(t, env.progress("alice", id, alicePhone, "DOWNLOADING", ""), http.StatusOK, "downloading")
	expectCode(t, env.progress("alice", id, alicePhone, "AWAITING_USER", ""), http.StatusOK, "awaiting")

	poll := func() appupdate.Request {
		t.Helper()
		rec := env.do(http.MethodGet, "/api/external/app-updates/"+id, key, nil)
		expectCode(t, rec, http.StatusOK, "agent poll")
		return decodeApproval[appupdate.Request](t, rec)
	}
	if got := poll(); got.State != appupdate.StateAwaitingUser || got.CurrentVersion != 4 {
		t.Fatalf("while asking = %+v", got)
	}
	env.report("alice", alicePhone, 5, true)
	if got := poll(); got.State != appupdate.StateInstalled || got.CurrentVersion != 5 || got.FromVersion != 4 {
		t.Fatalf("after restart = %+v", got)
	}
	expectCode(t, env.progress("alice", id, alicePhone, "FAILED", "offline"), http.StatusConflict, "late failure")
}

func TestAppUpdateRefusals(t *testing.T) {
	env := newUpdateEnv(t)
	aliceKey, bobKey := env.issue("alice", "mcp").Key, env.issue("bob", "bob-ci").Key
	env.release(5)
	env.report("alice", alicePhone, 4, true)
	env.report("bob", bobPhone, 4, false)
	start := func(key string, body map[string]any) *httptest.ResponseRecorder {
		return env.do(http.MethodPost, "/api/external/app-updates", key, body)
	}
	expectCode(t, start("", ask(alicePhone, 5)), http.StatusUnauthorized, "no caller")
	expectCode(t, start("oidc-alice", ask(alicePhone, 5)), http.StatusUnauthorized, "a person's token on the caller route")
	expectCode(t, start(bobKey, ask(alicePhone, 5)), http.StatusNotFound, "another person's device")
	expectCode(t, start(bobKey, ask(bobPhone, 5)), http.StatusConflict, "installation without direct update")
	expectCode(t, start(aliceKey, ask(alicePhone, 9)), http.StatusNotFound, "unpublished release")
	withURL := ask(alicePhone, 5)
	withURL["url"] = "https://evil.example/app.apk"
	expectCode(t, start(aliceKey, withURL), http.StatusBadRequest, "a url")
	anonymous := ask(alicePhone, 5)
	anonymous["requester"] = " "
	expectCode(t, start(aliceKey, anonymous), http.StatusBadRequest, "no requester")
	env.report("alice", alicePhone, 5, true)
	expectCode(t, start(aliceKey, ask(alicePhone, 5)), http.StatusConflict, "same version")
	env.report("alice", alicePhone, 6, true)
	expectCode(t, start(aliceKey, ask(alicePhone, 5)), http.StatusConflict, "downgrade")

	env.report("alice", alicePhone, 4, true)
	started := decodeApproval[startBody](t, start(aliceKey, ask(alicePhone, 5)))
	expectCode(t, env.do(http.MethodGet, "/api/external/app-updates/"+started.Request.ID, bobKey, nil), http.StatusNotFound, "another person's request")
	expectCode(t, env.progress("bob", started.Request.ID, alicePhone, "CANCELLED", "user_declined"), http.StatusNotFound, "another person's progress")
	expectCode(t, env.progress("alice", started.Request.ID, bobPhone, "CANCELLED", "user_declined"), http.StatusNotFound, "another device's progress")
	if body := env.do(http.MethodGet, "/api/external/app-updates", bobKey, nil).Body.String(); strings.Contains(body, alicePhone) {
		t.Fatalf("bob's list shows alice's phone: %s", body)
	}
}

func TestAppUpdateRetriesAfterEndingAndExpires(t *testing.T) {
	env := newUpdateEnv(t)
	key := env.issue("alice", "mcp").Key
	env.release(5)
	env.report("alice", alicePhone, 4, true)
	start := func() startBody {
		t.Helper()
		rec := env.do(http.MethodPost, "/api/external/app-updates", key, ask(alicePhone, 5))
		expectCode(t, rec, http.StatusCreated, "start")
		return decodeApproval[startBody](t, rec)
	}
	first := start()
	expectCode(t, env.progress("alice", first.Request.ID, alicePhone, "CANCELLED", "user_declined"), http.StatusOK, "decline")
	second := start()
	expectCode(t, env.progress("alice", second.Request.ID, alicePhone, "FAILED", "offline"), http.StatusOK, "offline")
	third := start()
	env.now = env.now.Add(appupdate.RequestTTL + time.Second)
	rec := env.do(http.MethodGet, "/api/external/app-updates/"+third.Request.ID, key, nil)
	if got := decodeApproval[appupdate.Request](t, rec); got.State != appupdate.StateExpired {
		t.Fatalf("after the ttl = %+v", got)
	}
	if got := env.report("alice", alicePhone, 4, true); got.Request != nil {
		t.Fatalf("app still offered %+v", got.Request)
	}
	start()
}

func TestConcurrentStartsCreateOneRequest(t *testing.T) {
	env := newUpdateEnv(t)
	env.release(5)
	env.report("alice", alicePhone, 4, true)
	var userID int64
	if err := env.conn.QueryRow(`SELECT id FROM users WHERE oidc_sub = 'alice'`).Scan(&userID); err != nil {
		t.Fatal(err)
	}
	const callers = 12
	var (
		wg      sync.WaitGroup
		mu      sync.Mutex
		created int
		ids     = map[string]bool{}
	)
	for range callers {
		wg.Add(1)
		go func() {
			defer wg.Done()
			req, isNew, err := env.store.Start(context.Background(), userID, alicePhone, 5, appupdate.SourceAgent, "chat")
			if err != nil {
				t.Errorf("start: %v", err)
				return
			}
			mu.Lock()
			defer mu.Unlock()
			ids[req.ID] = true
			if isNew {
				created++
			}
		}()
	}
	wg.Wait()
	if created != 1 || len(ids) != 1 {
		t.Fatalf("created %d requests with ids %v, want one", created, ids)
	}
}
