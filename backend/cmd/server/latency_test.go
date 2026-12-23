//go:build latency

package main

import (
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"slices"
	"sort"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/go-chi/chi/v5"
)

func TestLatencyAPI(t *testing.T) {
	h := startHarness(t)
	scenarios := latencyScenarios()
	report := &latencyReport{Missing: []string{}, Stale: []string{}}
	t.Cleanup(func() {
		if dir := os.Getenv("LATENCY_REPORT_DIR"); dir != "" {
			if err := report.write(dir); err != nil {
				t.Errorf("write the latency report: %v", err)
			}
		}
	})

	t.Run("every registered route has a scenario", func(t *testing.T) {
		registered := registeredRoutes(t, h.routes)
		report.Registered = len(registered)
		report.Missing, report.Stale = compareRoutes(registered, scenarios)
		report.Covered = len(registered) - len(report.Missing)
		if len(registered) == 0 {
			t.Fatal("the router has no routes")
		}
		for _, route := range report.Missing {
			t.Errorf("%s is registered but has no latency scenario; add one to latencyScenarios", route)
		}
		for _, route := range report.Stale {
			t.Errorf("a latency scenario names %s, which the router does not register", route)
		}
	})

	for _, s := range scenarios {
		t.Run(s.Route+"/"+s.Name, func(t *testing.T) {
			v := verdict{Limit: s.Limit}
			defer func() { report.add(s, v, t.Failed() && !v.Exceeded) }()
			v = judge(s.Limit, func(int) measurement { return h.measure(t, s) })
			if v.Exceeded {
				t.Error(v.explain(s.Route, s.Name))
			}
		})
	}
}

func compareRoutes(registered map[string]bool, scenarios []scenario) (missing, stale []string) {
	covered := map[string]bool{}
	for _, s := range scenarios {
		covered[s.Route] = true
	}
	return without(registered, covered), without(covered, registered)
}

func without(all, known map[string]bool) []string {
	out := []string{}
	for name := range all {
		if !known[name] {
			out = append(out, name)
		}
	}
	sort.Strings(out)
	return out
}

func (h *harness) measure(t *testing.T, s scenario) measurement {
	t.Helper()
	w := h.newWorld(t)
	request, check := s.Prepare(w)
	if got := routeOf(h.routes, request); got != s.Route {
		t.Fatalf("the request %s %s is served by %q, not by %q", request.Method, request.Path, got, s.Route)
	}
	h.rec.reset()
	response := h.send(t, request)
	calls, unexpected := h.rec.snapshot()
	m := measurement{Start: response.Start, End: response.End}
	for _, c := range calls {
		if c.Start.Before(m.End) {
			m.Calls = append(m.Calls, c)
		}
	}
	for _, problem := range unexpected {
		t.Error(problem)
	}
	check(response)
	if t.Failed() {
		t.Fatalf("%s %s answered %d: %s", request.Method, request.Path, response.Status, response.Body)
	}
	return m
}

type replayedCall struct{ method, path, body string }

// observedCalls is the call sequence of trace 36447325e78e006ac816a02fb971ab10,
// written out here so the proof below keeps its shape after the API is fixed.
func observedCalls(session string) (platform []replayedCall, pulls [][]replayedCall) {
	platform = []replayedCall{
		{"GET", "/api/v1/sessions/" + session + "/work/tasks?limit=100", ""},
		{"GET", "/api/v1/sessions/" + session + "/work/tasks?limit=100&after_id=" + taskID(100), ""},
		{"GET", "/api/v1/sessions/" + session + "/work/tasks/" + reviewTask + "/turns?limit=100", ""},
	}
	for _, pull := range reviewPulls {
		repo := "/repos/" + pull.repo
		_, name, _ := strings.Cut(pull.repo, "/")
		calls := []replayedCall{
			{"GET", repo + "/installation", ""},
			{"POST", "/app/installations/4242/access_tokens", `{"repositories":["` + name + `"]}`},
			{"GET", fmt.Sprintf("%s/pulls/%d", repo, pull.number), ""},
		}
		if !pull.forbidden {
			calls = append(calls,
				replayedCall{"GET", repo + "/rules/branches/main", ""},
				replayedCall{"GET", repo + "/commits/" + pull.sha() + "/status", ""})
		}
		pulls = append(pulls, append(calls, replayedCall{"DELETE", "/installation/token", ""}))
	}
	return platform, pulls
}

func TestLatencyDetectsAccumulatedCalls(t *testing.T) {
	rec := &recorder{}
	github, platform := newGitHubFake(rec), newPlatformFake(rec)
	githubURL := startBoundary(t, rec, "github", githubLatency, github)
	platformURL := startBoundary(t, rec, "session-platform", fixedLatency(platformLatency), platform)
	session := platform.add("replay", "codex-chat")
	seedReviewTask(platform, github, session, reviewPulls)
	platformCalls, pulls := observedCalls(session.ID)

	replay := func(base string, calls []replayedCall) error {
		token := "a.b.c"
		for _, c := range calls {
			req, err := http.NewRequest(c.method, base+c.path, strings.NewReader(c.body))
			if err != nil {
				return err
			}
			req.Header.Set("Authorization", "Bearer "+token)
			resp, err := http.DefaultClient.Do(req)
			if err != nil {
				return err
			}
			raw, _ := io.ReadAll(resp.Body)
			_ = resp.Body.Close()
			if _, minted, ok := strings.Cut(string(raw), `"token":"`); ok {
				token, _, _ = strings.Cut(minted, `"`)
			}
			if resp.StatusCode >= 400 && resp.StatusCode != http.StatusForbidden {
				return fmt.Errorf("%s %s: %d %s", c.method, c.path, resp.StatusCode, raw)
			}
		}
		return nil
	}
	endpoint := func(overlap bool) http.HandlerFunc {
		return func(w http.ResponseWriter, _ *http.Request) {
			err := replay(platformURL, platformCalls)
			var wg sync.WaitGroup
			errs := make([]error, len(pulls))
			for i, calls := range pulls {
				wg.Add(1)
				work := func() { defer wg.Done(); errs[i] = replay(githubURL, calls) }
				if overlap {
					go work()
				} else {
					work()
				}
			}
			wg.Wait()
			for _, e := range append(errs, err) {
				if e != nil {
					http.Error(w, e.Error(), http.StatusBadGateway)
					return
				}
			}
			w.WriteHeader(http.StatusOK)
		}
	}

	for _, tc := range []struct {
		name     string
		overlap  bool
		exceeded bool
	}{
		{"observed 22 serial GitHub calls exceed the limit", false, true},
		{"the same calls overlapping per pull request stay within it", true, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			srv := httptest.NewServer(endpoint(tc.overlap))
			defer srv.Close()
			v := judge(limitAggregate, func(int) measurement {
				rec.reset()
				start := time.Now()
				resp, err := http.Get(srv.URL)
				if err != nil {
					t.Fatal(err)
				}
				body, _ := io.ReadAll(resp.Body)
				_ = resp.Body.Close()
				end := time.Now()
				if resp.StatusCode != http.StatusOK {
					t.Fatalf("replay: %d %s", resp.StatusCode, body)
				}
				calls, _ := rec.snapshot()
				return measurement{Start: start, End: end, Calls: calls}
			})
			m := v.best()
			byBoundary := map[string]int{}
			for _, c := range m.Calls {
				byBoundary[c.Boundary]++
				if c.Latency >= limitLocal && c.Boundary == "github" || c.Latency >= limitExternal {
					t.Errorf("%s %s takes %s on its own; the proof needs calls that are each fast", c.Method, c.Path, c.Latency)
				}
			}
			if byBoundary["github"] != 22 || byBoundary["session-platform"] != 3 {
				t.Fatalf("replayed %v, want github 22 and session-platform 3", byBoundary)
			}
			if v.Exceeded != tc.exceeded {
				t.Errorf("exceeded = %v after %s, want %v", v.Exceeded, m.elapsed(), tc.exceeded)
			}
			t.Logf("%d ms (상한 %d ms) · 호출 합계 %d ms · 겹침 뺀 대기 %d ms", m.elapsed().Milliseconds(),
				limitAggregate.Milliseconds(), m.serialWait().Milliseconds(), m.externalWait().Milliseconds())
			if tc.exceeded {
				text := v.explain("GET /replay", tc.name)
				for _, want := range []string{"GET /replay", "상한: 5000 ms", "외부 호출: 25회", "4회  github DELETE /installation/token", "→ 403"} {
					if !strings.Contains(text, want) {
						t.Errorf("the failure text lacks %q:\n%s", want, text)
					}
				}
			}
		})
	}
}

func TestLatencyFindsUncoveredRoutes(t *testing.T) {
	handler := func(http.ResponseWriter, *http.Request) {}
	router := chi.NewRouter()
	router.Get("/kept", handler)
	router.Route("/items", func(r chi.Router) {
		r.Get("/{id}", handler)
		r.Put("/{id}", handler)
	})
	missing, stale := compareRoutes(registeredRoutes(t, router), []scenario{
		{Route: "GET /kept"}, {Route: "GET /items/{id}"}, {Route: "PATCH /items/{id}"},
	})
	if want := []string{"PUT /items/{id}"}; !slices.Equal(missing, want) {
		t.Errorf("missing = %v, want %v", missing, want)
	}
	if want := []string{"PATCH /items/{id}"}; !slices.Equal(stale, want) {
		t.Errorf("stale = %v, want %v", stale, want)
	}
}

func TestLatencyJudge(t *testing.T) {
	origin := time.Now()
	at := func(d time.Duration) time.Time { return origin.Add(d) }
	call := func(start, latency time.Duration) boundaryCall {
		return boundaryCall{Start: at(start), End: at(start + latency), Latency: latency}
	}
	took := func(d time.Duration, calls ...boundaryCall) measurement {
		return measurement{Start: origin, End: at(d), Calls: calls}
	}
	const s = time.Second

	if got := took(10*s, call(0, 2*s), call(1*s, 2*s), call(5*s, 1*s)).externalWait(); got != 4*s {
		t.Errorf("overlapping calls wait %s, want 4s", got)
	}
	if got := took(4*s, call(0, 2*s), call(2*s, 2*s)).externalWait(); got != 4*s {
		t.Errorf("serial calls wait %s, want 4s", got)
	}

	for _, tc := range []struct {
		name     string
		attempts []measurement
		used     int
		exceeded bool
	}{
		{"within the limit", []measurement{took(1 * s)}, 1, false},
		{"a passing slowdown is measured again", []measurement{took(9*s, call(0, 1*s)), took(1*s, call(0, 1*s))}, 2, false},
		{"a lasting slowdown fails", []measurement{took(9 * s), took(8 * s), took(7 * s)}, 3, true},
		{"accumulated waits fail without another attempt", []measurement{took(6*s, call(0, 3*s), call(3*s, 3*s))}, 1, true},
	} {
		v := judge(5*s, func(attempt int) measurement { return tc.attempts[attempt-1] })
		if v.Exceeded != tc.exceeded || len(v.Attempts) != tc.used {
			t.Errorf("%s: exceeded=%v after %d attempts, want %v after %d", tc.name, v.Exceeded, len(v.Attempts), tc.exceeded, tc.used)
		}
	}
}
