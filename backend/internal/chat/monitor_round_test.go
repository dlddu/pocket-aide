package chat_test

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/url"
	"path/filepath"
	"strings"
	"testing"

	"github.com/dlddu/pocket-aide/backend/internal/chat"
	"github.com/dlddu/pocket-aide/backend/internal/db"
)

// The separate monitor's regular round, as the chat tab reads and switches it
// (platform AC-P5).
//
// The property every test here is about is the one the switch exists for: what
// the panel shows is what the platform actually holds. So none of them assert
// on a value the app remembered — each reads the panel back after the platform's
// own state changed, including the case where it changed underneath the app.

// roundPlatform serves the monitor view and the round on their real paths, with
// the real shapes. It records every call so a test can show that switching the
// round wrote no prompt and started no turn.
type roundPlatform struct {
	view  map[string]string
	round map[string]string
	// roundStatus is answered instead of a round body, by session.
	roundStatus map[string]int
	roundBody   map[string]string
	calls       []string
	// puts is every switch body the platform was sent.
	puts []string
}

func newRoundPlatform() *roundPlatform {
	return &roundPlatform{
		view: map[string]string{}, round: map[string]string{},
		roundStatus: map[string]int{}, roundBody: map[string]string{},
	}
}

func (p *roundPlatform) sessionOf(path, suffix string) string {
	id, _ := url.PathUnescape(strings.TrimSuffix(strings.TrimPrefix(path, "/sessions/"), suffix))
	return id
}

// Upload is unused by these tests: they drive paths that carry no attachment.
// It is here because chat.Platform has it, and a fake that answers 501 makes
// an accidental upload from one of these paths visible.
func (p *roundPlatform) Upload(context.Context, string, io.Reader) (int, []byte, error) {
	return 501, nil, nil
}

func (p *roundPlatform) Do(_ context.Context, method, path string, body []byte) (int, []byte, error) {
	p.calls = append(p.calls, method+" "+path)
	switch {
	case strings.HasSuffix(path, "/work/monitor/round"):
		id := p.sessionOf(path, "/work/monitor/round")
		if method == http.MethodPut {
			p.puts = append(p.puts, string(body))
			if s, ok := p.roundStatus[id]; ok {
				return s, []byte(p.roundBody[id]), nil
			}
			// The platform answers with what it now holds, which is what a real
			// scheduler does: the request is applied and then read back.
			var req struct {
				Enabled  bool   `json:"enabled"`
				Interval string `json:"interval"`
			}
			_ = json.Unmarshal(body, &req)
			if !req.Enabled {
				p.round[id] = `{"paired":true,"enabled":false}`
			} else {
				every := req.Interval
				if every == "" {
					every = "PT30M"
				}
				p.round[id] = `{"paired":true,"enabled":true,"id":"sch_1","interval":"` + every +
					`","nextRunAt":"2026-12-17T03:00:00Z"}`
			}
		}
		if s, ok := p.roundStatus[id]; ok && method == http.MethodGet {
			return s, []byte(p.roundBody[id]), nil
		}
		answer, ok := p.round[id]
		if !ok {
			return http.StatusNotFound, []byte(`{"error":"no such session"}`), nil
		}
		return http.StatusOK, []byte(answer), nil
	case strings.HasSuffix(path, "/work/monitor"):
		id := p.sessionOf(path, "/work/monitor")
		answer, ok := p.view[id]
		if !ok {
			return http.StatusNotFound, []byte(`{"error":"no such session"}`), nil
		}
		return http.StatusOK, []byte(answer), nil
	}
	return http.StatusNotFound, nil, nil
}

func roundEngine(t *testing.T) (*chat.Store, *chat.Engine, *roundPlatform) {
	t.Helper()
	conn, err := db.Open(filepath.Join(t.TempDir(), "chat.db"))
	if err != nil {
		t.Fatalf("db open: %v", err)
	}
	t.Cleanup(func() { _ = conn.Close() })
	if _, err := conn.Exec(`INSERT INTO users (id, oidc_sub) VALUES (1, 'u1')`); err != nil {
		t.Fatalf("seed users: %v", err)
	}
	store := chat.New(conn)
	platform := newRoundPlatform()
	engine := chat.NewEngine(store, platform, nil)
	t.Cleanup(engine.Wait)
	return store, engine, platform
}

// pairedLaneView is a paired monitor whose lane half is fine, so the tests can
// change only the round half underneath it.
const pairedLaneView = `{
  "paired": true,
  "lane": {"observed": true, "epoch": "e1", "working": false, "finished": 3},
  "activity": {"scope": "this_lane_run", "observed": true, "turns": [], "kept": 0}
}`

func TestMonitorRound_ThePanelShowsWhetherTheRoundIsOn(t *testing.T) {
	store, engine, platform := roundEngine(t)
	bindSession(t, store, 1, "s-1")
	platform.view["s-1"] = pairedLaneView
	platform.round["s-1"] = `{"paired":true,"enabled":true,"id":"sch_7","interval":"PT30M","nextRunAt":"2026-12-17T03:00:00Z"}`

	view, err := engine.Monitor(context.Background(), 1)
	if err != nil {
		t.Fatalf("read the monitor: %v", err)
	}
	if view.Round == nil {
		t.Fatal("the panel carries no round half at all")
	}
	if !view.Round.Observed || !view.Round.Enabled {
		t.Fatalf("round = %+v; want observed and enabled", view.Round)
	}
	if view.Round.Interval != "PT30M" || view.Round.NextRunAt != "2026-12-17T03:00:00Z" {
		t.Errorf("round interval/next = %q/%q; want PT30M and the platform's time",
			view.Round.Interval, view.Round.NextRunAt)
	}
	// The round half must not swallow the lane half beside it.
	if view.Lane == nil || !view.Lane.Observed {
		t.Errorf("lane = %+v; want the lane half still observed", view.Lane)
	}
}

func TestMonitorRound_AnOffRoundCarriesNoIntervalOrNextRun(t *testing.T) {
	store, engine, platform := roundEngine(t)
	bindSession(t, store, 1, "s-1")
	platform.view["s-1"] = pairedLaneView
	platform.round["s-1"] = `{"paired":true,"enabled":false}`

	view, err := engine.Monitor(context.Background(), 1)
	if err != nil {
		t.Fatalf("read the monitor: %v", err)
	}
	if view.Round.Enabled {
		t.Fatal("the round reads as on while the platform says off")
	}
	// A remembered "every 30 minutes" beside an off switch reads as a round
	// that is merely paused.
	if view.Round.Interval != "" || view.Round.NextRunAt != "" {
		t.Errorf("an off round carried interval=%q next=%q; want both empty",
			view.Round.Interval, view.Round.NextRunAt)
	}
}

func TestMonitorRound_TurningItOnAndOffChangesWhatThePlatformHolds(t *testing.T) {
	store, engine, platform := roundEngine(t)
	bindSession(t, store, 1, "s-1")
	platform.view["s-1"] = pairedLaneView
	platform.round["s-1"] = `{"paired":true,"enabled":false}`

	on, err := engine.SetMonitorRound(context.Background(), 1, true, "PT15M")
	if err != nil {
		t.Fatalf("turn the round on: %v", err)
	}
	if !on.Round.Enabled || on.Round.Interval != "PT15M" {
		t.Errorf("after turning on: %+v; want enabled every PT15M", on.Round)
	}
	// What the panel showed has to be what the platform now holds, so read it
	// again through the ordinary path rather than trusting the switch's answer.
	again, err := engine.Monitor(context.Background(), 1)
	if err != nil {
		t.Fatalf("re-read the monitor: %v", err)
	}
	if !again.Round.Enabled || again.Round.Interval != "PT15M" {
		t.Errorf("a fresh read says %+v; the switch said enabled every PT15M", again.Round)
	}

	off, err := engine.SetMonitorRound(context.Background(), 1, false, "")
	if err != nil {
		t.Fatalf("turn the round off: %v", err)
	}
	if off.Round.Enabled {
		t.Errorf("after turning off: %+v; want off", off.Round)
	}
	again, err = engine.Monitor(context.Background(), 1)
	if err != nil {
		t.Fatalf("re-read the monitor: %v", err)
	}
	if again.Round.Enabled || again.Round.Interval != "" {
		t.Errorf("a fresh read after off says %+v; want off and empty", again.Round)
	}

	if len(platform.puts) != 2 {
		t.Fatalf("the platform was sent %d switches; want 2", len(platform.puts))
	}
	if !strings.Contains(platform.puts[0], `"enabled":true`) || !strings.Contains(platform.puts[0], "PT15M") {
		t.Errorf("the first switch body was %q", platform.puts[0])
	}
	if !strings.Contains(platform.puts[1], `"enabled":false`) {
		t.Errorf("the second switch body was %q", platform.puts[1])
	}
}

// The display must follow the platform even when it changed for a reason the
// app never saw — a new pod drops the schedule (platform AC-P1), and the panel
// then has to say "off" rather than the "on" it last showed.
func TestMonitorRound_TheDisplayFollowsThePlatformNotTheLastPress(t *testing.T) {
	store, engine, platform := roundEngine(t)
	bindSession(t, store, 1, "s-1")
	platform.view["s-1"] = pairedLaneView

	if _, err := engine.SetMonitorRound(context.Background(), 1, true, "PT30M"); err != nil {
		t.Fatalf("turn the round on: %v", err)
	}
	// The pod went away and came back with no schedules.
	platform.round["s-1"] = `{"paired":true,"enabled":false}`

	view, err := engine.Monitor(context.Background(), 1)
	if err != nil {
		t.Fatalf("read the monitor: %v", err)
	}
	if view.Round.Enabled {
		t.Error("the panel still shows the round on after the platform lost it")
	}
	if !view.Round.Observed {
		t.Error("a round the platform answered about reads as unobserved")
	}
}

// Switching the round is a schedule change, not a conversation. Nothing may be
// written to a lane and no turn may be started.
func TestMonitorRound_SwitchingWritesNoPromptAndStartsNoTurn(t *testing.T) {
	store, engine, platform := roundEngine(t)
	bindSession(t, store, 1, "s-1")
	platform.view["s-1"] = pairedLaneView
	platform.round["s-1"] = `{"paired":true,"enabled":false}`

	if _, err := engine.SetMonitorRound(context.Background(), 1, true, ""); err != nil {
		t.Fatalf("turn the round on: %v", err)
	}
	for _, call := range platform.calls {
		for _, forbidden := range []string{"/write", "/steer", "/switch", "/read"} {
			if strings.HasSuffix(call, forbidden) {
				t.Errorf("switching the round made %q", call)
			}
		}
	}
	// And an empty interval is the platform's default rather than a refusal.
	view, err := engine.Monitor(context.Background(), 1)
	if err != nil {
		t.Fatalf("read the monitor: %v", err)
	}
	if view.Round.Interval != "PT30M" {
		t.Errorf("default interval came back as %q; want the platform's PT30M", view.Round.Interval)
	}
}

// A round half nobody could read is "unobserved", never "off" — "off" is a
// fact a person acts on by pressing the switch, and showing it here would have
// them turn on a round that is already running.
func TestMonitorRound_AnUnreadableRoundIsUnobservedNotOff(t *testing.T) {
	for _, tc := range []struct {
		name   string
		status int
	}{
		{"a platform without the route", http.StatusNotImplemented},
		{"a session that is not awake", http.StatusConflict},
		{"a platform fault", http.StatusInternalServerError},
	} {
		t.Run(tc.name, func(t *testing.T) {
			store, engine, platform := roundEngine(t)
			bindSession(t, store, 1, "s-1")
			platform.view["s-1"] = pairedLaneView
			platform.roundStatus["s-1"] = tc.status
			platform.roundBody["s-1"] = `{"error":"no"}`

			view, err := engine.Monitor(context.Background(), 1)
			if err != nil {
				t.Fatalf("the whole panel failed for one unreadable half: %v", err)
			}
			if view.Round == nil || view.Round.Observed {
				t.Fatalf("round = %+v; want an unobserved half", view.Round)
			}
			if view.Round.Enabled {
				t.Error("an unreadable round reads as on")
			}
			if strings.TrimSpace(view.Round.Unobserved) == "" {
				t.Error("the unobserved half does not say why")
			}
			// The lane half the platform did answer must survive.
			if view.Lane == nil || !view.Lane.Observed {
				t.Errorf("lane = %+v; want it still observed", view.Lane)
			}
		})
	}
}

func TestMonitorRound_TheSwitchTellsItsRefusalsApart(t *testing.T) {
	for _, tc := range []struct {
		name   string
		status int
		body   string
		want   error
	}{
		{"no separate monitor", http.StatusConflict,
			`{"error":"this session runs one conversation, so it has no monitoring lane to run a regular round in"}`,
			chat.ErrMonitorRoundUnavailable},
		{"not awake", http.StatusConflict, `{"error":"the session holds no pod"}`, chat.ErrTasksUnavailable},
		{"platform cannot be asked", http.StatusNotImplemented, `{"error":"no scheduler"}`, chat.ErrTasksUnsupported},
		{"an interval it will not take", http.StatusBadRequest,
			`{"error":"interval must be between PT1M and PT24H"}`, chat.ErrMonitorRoundInvalid},
	} {
		t.Run(tc.name, func(t *testing.T) {
			store, engine, platform := roundEngine(t)
			bindSession(t, store, 1, "s-1")
			platform.view["s-1"] = pairedLaneView
			platform.roundStatus["s-1"] = tc.status
			platform.roundBody["s-1"] = tc.body

			_, err := engine.SetMonitorRound(context.Background(), 1, true, "PT30M")
			if !errors.Is(err, tc.want) {
				t.Fatalf("switch error = %v; want %v", err, tc.want)
			}
		})
	}
}

// A conversation no session has answered yet has no monitor, so there is
// nothing to switch — and that is the read's answer too, not an error class of
// its own.
func TestMonitorRound_AConversationWithNoSessionHasNothingToSwitch(t *testing.T) {
	_, engine, _ := roundEngine(t)

	if _, err := engine.SetMonitorRound(context.Background(), 1, true, ""); !errors.Is(err, chat.ErrNoConversation) {
		t.Fatalf("switch error = %v; want ErrNoConversation", err)
	}
}

// A session that runs one conversation has no separate monitor; the round half
// agrees with the view's own `paired: false` rather than reporting a failure.
func TestMonitorRound_ASingleLaneSessionHasAnObservedEmptyRound(t *testing.T) {
	store, engine, platform := roundEngine(t)
	bindSession(t, store, 1, "s-1")
	platform.view["s-1"] = `{"paired": false}`
	platform.round["s-1"] = `{"paired": false}`

	view, err := engine.Monitor(context.Background(), 1)
	if err != nil {
		t.Fatalf("read the monitor: %v", err)
	}
	if view.Paired {
		t.Fatal("a single-lane session read as paired")
	}
	// The view returns early for an unpaired session, so there is no round half
	// to draw — and the panel has the view's own `paired` to go on.
	if view.Round != nil && view.Round.Enabled {
		t.Errorf("round = %+v; want nothing enabled for a session with no monitor", view.Round)
	}
}
