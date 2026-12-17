package chat

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"strings"
)

// The separate monitor's regular round, as the chat tab shows and switches it
// (platform AC-P5).
//
// The monitor view beside this answers what the lane is doing *now* — working
// or resting, and its recent turns. That cannot tell a monitor resting between
// rounds from one with no rounds left, and of those two readings the wrong one
// is the reassuring one. So this is about the schedule instead: is it on, how
// often, when next.
//
// Why it is a second hop rather than a field the platform already sends: the
// platform keeps the two apart for the same reason (AC-N16 is the lane, AC-P5
// is the schedule), and folding them here would make one unreachable half hide
// the other. A round hop that fails leaves the panel its lane half and says the
// round is **unobserved** — not off. "Off" is a fact a person acts on by
// pressing the switch, and showing it for "nobody could ask" would have them
// turn on a round that was already running.
//
// Nothing here is derived from the request: the session comes from the
// authenticated user's own conversation row, exactly as the monitor view's read
// does.

// ErrMonitorRoundUnavailable is a session with no separate monitor to run a
// round in — the platform's own refusal, kept apart from "not awake" because a
// person's next move differs: there is nothing here to turn on.
var ErrMonitorRoundUnavailable = errors.New("this conversation's session runs no separate monitor, so it has no regular round")

// ErrMonitorRoundInvalid is an interval the platform's scheduler will not take.
// It is the caller's to correct, so it is kept apart from the refusals above —
// the round is switchable, this request just named a period outside the range.
var ErrMonitorRoundInvalid = errors.New("that interval is not one the monitor's round can run on")

// MonitorRound is the round as the panel draws it.
//
// Observed false means nobody could ask, and Unobserved says why. It is
// deliberately not folded into Enabled: a round nobody could ask about is not a
// round that is off.
type MonitorRound struct {
	Observed   bool   `json:"observed"`
	Unobserved string `json:"unobserved,omitempty"`
	// Enabled is the fact the switch shows, read from the platform's answer
	// rather than remembered from the last press.
	Enabled bool `json:"enabled"`
	// Interval and NextRunAt are absent while the round is off — a "30분마다"
	// printed beside an off switch reads as a round that is merely paused.
	Interval  string `json:"interval,omitempty"`
	NextRunAt string `json:"next_run_at,omitempty"`
	// Running is a round in flight at this moment, which is not what Enabled
	// means: an enabled round is usually between runs.
	Running bool `json:"running,omitempty"`
	// Runs counts the rounds this schedule has started; it restarts when the
	// round is turned off and on again.
	Runs int `json:"runs,omitempty"`
}

// platformRound is the platform's own shape (session.WorkMonitorRound).
type platformRound struct {
	Paired    bool   `json:"paired"`
	Enabled   bool   `json:"enabled"`
	ID        string `json:"id"`
	Interval  string `json:"interval"`
	NextRunAt string `json:"nextRunAt"`
	Running   bool   `json:"running"`
	Runs      int    `json:"runs"`
}

// monitorRoundOf reads the round for one platform session.
//
// It never returns an error for a round it could not read: the panel is drawn
// from the monitor view, and a round half that failed is a line on that panel
// rather than a page that will not load. The errors the caller does care about
// — this platform cannot be asked at all, the session is not awake — already
// came from the monitor view's own hop.
func (e *Engine) monitorRoundOf(ctx context.Context, sessionID string) *MonitorRound {
	decoded, err := e.workMonitorRound(ctx, sessionID)
	if err != nil {
		return &MonitorRound{Observed: false, Unobserved: roundUnobserved(err)}
	}
	if !decoded.Paired {
		// The monitor view's own `paired` already said this; the round half
		// agreeing with it is not a failure to report.
		return &MonitorRound{Observed: true}
	}
	round := &MonitorRound{Observed: true, Enabled: decoded.Enabled, Running: decoded.Running, Runs: decoded.Runs}
	if decoded.Enabled {
		round.Interval = strings.TrimSpace(decoded.Interval)
		round.NextRunAt = strings.TrimSpace(decoded.NextRunAt)
	}
	return round
}

// roundUnobserved turns one hop's failure into the sentence the panel shows. It
// names the kind, never the platform's own wording, so a changed message
// upstream cannot become app copy.
func roundUnobserved(err error) string {
	switch {
	case errors.Is(err, ErrTasksUnsupported):
		return "this platform cannot be asked about the monitor's regular round"
	case errors.Is(err, ErrTasksUnavailable):
		return "the session is not awake, so its regular round could not be read"
	default:
		return "the monitor's regular round could not be read"
	}
}

// SetMonitorRound turns this user's monitor's regular round on or off.
//
// interval is optional and only read when on; the platform picks its own
// default when it is empty. The answer is the platform's read-back, so what the
// panel draws after a press is what the scheduler actually holds — including an
// interval the platform chose.
//
// This writes no prompt and starts no turn. What it changes is the schedule;
// the round's first pass is queued by the platform's own timer, in the monitor's
// conversation, so turning the round on never puts anything in the person's
// chat.
func (e *Engine) SetMonitorRound(ctx context.Context, userID int64, enabled bool, interval string) (MonitorView, error) {
	conv, err := e.store.Conversation(ctx, userID)
	if err != nil {
		return MonitorView{}, err
	}
	if conv.platformSessionID == "" {
		// No session has answered this conversation yet, so there is no monitor
		// and nothing to switch. It is the same answer the read gives.
		return MonitorView{}, ErrNoConversation
	}
	body, err := json.Marshal(map[string]any{"enabled": enabled, "interval": strings.TrimSpace(interval)})
	if err != nil {
		return MonitorView{}, err
	}
	path := "/sessions/" + url.PathEscape(conv.platformSessionID) + "/work/monitor/round"
	status, raw, err := e.platform.Do(ctx, http.MethodPut, path, body)
	if err != nil {
		return MonitorView{}, fmt.Errorf("switch the monitor's regular round: %w", err)
	}
	switch status {
	case http.StatusOK:
	case http.StatusNotImplemented, http.StatusNotFound, http.StatusMethodNotAllowed:
		return MonitorView{}, ErrTasksUnsupported
	case http.StatusConflict:
		// The platform folds two things into 409 here: a session holding no pod
		// and a session with no monitoring lane. They are told apart by the
		// platform's own sentence, because a person's next move differs — wake
		// the session, or accept that there is nothing to turn on.
		if strings.Contains(strings.ToLower(string(raw)), "one conversation") {
			return MonitorView{}, ErrMonitorRoundUnavailable
		}
		return MonitorView{}, ErrTasksUnavailable
	case http.StatusBadRequest:
		return MonitorView{}, ErrMonitorRoundInvalid
	default:
		return MonitorView{}, platformError("the monitor's regular round", status, raw)
	}
	// Answer with the whole panel, re-read, rather than with the round alone.
	// The switch changes what the lane will be doing, so a screen that updated
	// only its own switch would sit beside a stale lane half.
	return e.monitorOf(ctx, conv.platformSessionID)
}

// workMonitorRound is the one read hop. It classifies refusals exactly as the
// monitor view's hop does and reuses the same two errors, so the panel needs no
// second vocabulary for one fact.
func (e *Engine) workMonitorRound(ctx context.Context, sessionID string) (platformRound, error) {
	path := "/sessions/" + url.PathEscape(sessionID) + "/work/monitor/round"
	status, raw, err := e.platform.Do(ctx, http.MethodGet, path, nil)
	if err != nil {
		return platformRound{}, fmt.Errorf("read the monitor's regular round: %w", err)
	}
	switch status {
	case http.StatusOK:
	case http.StatusNotImplemented, http.StatusNotFound:
		return platformRound{}, ErrTasksUnsupported
	case http.StatusConflict:
		return platformRound{}, ErrTasksUnavailable
	default:
		return platformRound{}, platformError("the monitor's regular round", status, raw)
	}
	var decoded platformRound
	if err := json.Unmarshal(raw, &decoded); err != nil {
		return platformRound{}, fmt.Errorf("decode the monitor's regular round: %w", err)
	}
	return decoded, nil
}
