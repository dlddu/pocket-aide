package chat

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"sort"
	"strings"
)

// Where the separate monitor stands, for the chat tab.
//
// The task panel beside this answers about *tasks*: this one is about the thing
// that moves them. A person who sends a request on a task waiting for their
// judgement has it handed to a monitor conversation they cannot see (platform
// AC-N14), so until now the panel could show the task sitting in review and
// nothing about whether anything was looking at it. The platform grew one
// read-only view for that (AC-N16) and this is its app side.
//
// Three distinctions travel through unflattened, because in each of them the
// wrong reading is the reassuring one and the app would otherwise show it:
//
//   - **Not paired** is a session that runs one conversation, not a resting
//     monitor. The app says there is no separate monitor.
//   - **Not observed** is the lane not answering about itself. It is not idle,
//     and a zero here would draw an unreachable monitor as a resting one.
//   - **This run only** is what the activity list covers. The lane keeps its
//     receipts in memory, so an empty list after a restart is not a quiet
//     monitor and the app must not draw it as one.
//
// There is no list of requests owed to the monitor (platform 2026-12-13). The
// platform sends a review answer notice once and does not record it; an answer
// whose notice was missed is an open turn the monitor's standing round finds,
// and the task panel already shows that turn.
//
// Nothing here writes, steers or asks the monitor for anything, and nothing
// here carries another person's work: the session is derived from the
// authenticated user's own conversation row, exactly as the task panel's reads
// are.
const (
	// monitorTurnsShown bounds the activity rows this route answers with. The
	// platform's own page is bounded too and says so; this keeps the smaller of
	// the two bounds honest by passing `truncated` through rather than cutting
	// silently.
	monitorTurnsShown = 20
)

// MonitorView is what the chat tab reads.
type MonitorView struct {
	// SessionID is the platform session this was read from, so an answer that
	// arrives after the conversation moved to another session is discarded
	// rather than shown under the new one — the same guard the task list keeps.
	SessionID string `json:"session_id"`
	// Paired is whether this conversation's session runs a separate monitor at
	// all. False leaves everything below absent rather than empty.
	Paired   bool             `json:"paired"`
	Lane     *MonitorLane     `json:"lane,omitempty"`
	Activity *MonitorActivity `json:"activity,omitempty"`
	// Round is the monitor's regular round — whether it is coming back at all
	// (platform AC-P5, monitor_round.go). The two halves above say what the
	// lane is doing now, which cannot tell a monitor resting between rounds
	// from one with no rounds left; this says which of the two it is.
	Round *MonitorRound `json:"round,omitempty"`
}

// MonitorLane is the monitor's own answer about itself.
type MonitorLane struct {
	// Observed is whether it answered. When false, Unobserved says why and
	// Working means nothing — which is why the app reads this field first.
	Observed   bool   `json:"observed"`
	Unobserved string `json:"unobserved,omitempty"`
	// Run is which run of the monitor this is about. The app keeps it so that
	// two reads naming different runs can be shown as a restart — the only way
	// to learn that from outside, because the monitor's conversation and its
	// receipts both start again and neither says it used to be otherwise.
	Run string `json:"run,omitempty"`
	// Working is a monitor that would not pick up a new prompt right now.
	Working bool `json:"working,omitempty"`
	// Finished is how many turns this run has completed. It resets with the
	// run, like Run, and it is the cheapest evidence that a monitor which looks
	// idle has in fact been doing things.
	Finished int64 `json:"finished,omitempty"`
}

// MonitorActivity is what this run of the monitor has been doing.
//
// ThisRunOnly is always true and is in the answer rather than only in a
// document: the one thing the app must not do is show this list as the
// monitor's history. Observed false is the list not being readable, which is
// again not an empty list.
type MonitorActivity struct {
	ThisRunOnly bool          `json:"this_run_only"`
	Observed    bool          `json:"observed"`
	Unobserved  string        `json:"unobserved,omitempty"`
	Turns       []MonitorTurn `json:"turns"`
	// Kept is how many turns this run still holds, so the app can tell a list
	// that is all of them from a window onto more.
	Kept      int  `json:"kept,omitempty"`
	Truncated bool `json:"truncated,omitempty"`
}

// MonitorTurn is one turn of this run of the monitor: what became of it, not
// what it said.
//
// There is no body and no final answer here. The log of one turn is a separate,
// explicit read (monitor_log.go) because reading the monitor's conversation is
// an access to the session, and a panel that pulled it on open would wake a
// session every time somebody glanced at it.
type MonitorTurn struct {
	// Receipt is the platform's id for this turn of the lane. It is what the
	// log read is asked for, and it is opaque to the app.
	Receipt string `json:"receipt"`
	// State is the lane's own word — queued, running, done and the rest.
	State string `json:"state"`
	// Turn is the turn number in the monitor's conversation, the number its log
	// is shown under.
	Turn int `json:"turn,omitempty"`
	// Ended says the turn is over, and Failed says it ended badly. A turn that
	// ended badly is a result, not a missing one, and the app shows it as one.
	Ended  bool `json:"ended,omitempty"`
	Failed bool `json:"failed,omitempty"`
	// Status is the platform's end status when there is one — ok, error,
	// timeout or canceled. Carried beside Failed so a person can see which kind
	// of bad ending it was.
	Status    string `json:"status,omitempty"`
	QueuedAt  string `json:"queued_at,omitempty"`
	StartedAt string `json:"started_at,omitempty"`
	EndedAt   string `json:"ended_at,omitempty"`
}

// workMonitorView is session-platform's answer, decoded into the fields this
// route reads and no others.
type workMonitorView struct {
	Paired bool `json:"paired"`
	Lane   *struct {
		Observed   bool   `json:"observed"`
		Unobserved string `json:"unobserved"`
		Epoch      string `json:"epoch"`
		Working    bool   `json:"working"`
		Finished   int64  `json:"finished"`
	} `json:"lane"`
	Activity *struct {
		Scope      string `json:"scope"`
		Observed   bool   `json:"observed"`
		Unobserved string `json:"unobserved"`
		Turns      []struct {
			Ticket    string `json:"ticket"`
			State     string `json:"state"`
			Seq       int    `json:"seq"`
			Status    string `json:"status"`
			QueuedAt  string `json:"queued_at"`
			StartedAt string `json:"started_at"`
			EndedAt   string `json:"ended_at"`
		} `json:"turns"`
		Kept      int  `json:"kept"`
		Truncated bool `json:"truncated"`
	} `json:"activity"`
}

// Monitor reads where this user's conversation's monitor stands.
//
// A conversation with no platform session yet answers "not paired" rather than
// an error: there is no monitor because there is no session, and that is a
// state the panel draws rather than a failure it reports.
func (e *Engine) Monitor(ctx context.Context, userID int64) (MonitorView, error) {
	conv, err := e.store.Conversation(ctx, userID)
	if err != nil {
		return MonitorView{}, err
	}
	if conv.PlatformSessionID == "" {
		return MonitorView{SessionID: "", Paired: false}, nil
	}
	return e.monitorOf(ctx, conv.PlatformSessionID)
}

func (e *Engine) monitorOf(ctx context.Context, sessionID string) (MonitorView, error) {
	out, err := e.monitorLanesOf(ctx, sessionID)
	if err != nil || !out.Paired {
		return out, err
	}
	// The round is its own hop and its own half: one that could not be read
	// leaves the two above standing rather than failing the panel (AC-P5).
	out.Round = e.monitorRoundOf(ctx, sessionID)
	return out, nil
}

// monitorLanesOf is the view without the regular round, which costs a second
// hop only the panel shows.
func (e *Engine) monitorLanesOf(ctx context.Context, sessionID string) (MonitorView, error) {
	decoded, err := e.workMonitorPage(ctx, sessionID)
	if err != nil {
		return MonitorView{}, err
	}
	out := MonitorView{SessionID: sessionID, Paired: decoded.Paired}
	if !decoded.Paired {
		// One conversation, so there is no separate monitor. Everything else
		// stays absent rather than drawn as a resting one.
		return out, nil
	}
	if decoded.Lane != nil {
		out.Lane = &MonitorLane{
			Observed:   decoded.Lane.Observed,
			Unobserved: strings.TrimSpace(decoded.Lane.Unobserved),
			Run:        decoded.Lane.Epoch,
			Working:    decoded.Lane.Working,
			Finished:   decoded.Lane.Finished,
		}
	} else {
		// A paired session whose answer carried no lane half is an answer this
		// app cannot read, not an idle monitor.
		out.Lane = &MonitorLane{Observed: false,
			Unobserved: "the platform answered about a paired session without the monitor's own half"}
	}

	activity := MonitorActivity{ThisRunOnly: true, Turns: []MonitorTurn{}}
	if decoded.Activity != nil {
		activity.Observed = decoded.Activity.Observed
		activity.Unobserved = strings.TrimSpace(decoded.Activity.Unobserved)
		activity.Kept = decoded.Activity.Kept
		activity.Truncated = decoded.Activity.Truncated
		for _, turn := range decoded.Activity.Turns {
			if len(activity.Turns) == monitorTurnsShown {
				// This app shows fewer than the platform answered with. Said
				// out loud for the same reason the platform says its own bound.
				activity.Truncated = true
				break
			}
			ended := strings.TrimSpace(turn.EndedAt) != ""
			activity.Turns = append(activity.Turns, MonitorTurn{
				Receipt: turn.Ticket, State: turn.State, Turn: turn.Seq,
				Ended: ended, Failed: ended && turn.Status != "" && turn.Status != "ok",
				Status: turn.Status, QueuedAt: turn.QueuedAt,
				StartedAt: turn.StartedAt, EndedAt: turn.EndedAt,
			})
		}
	} else {
		activity.Unobserved = "the platform answered without the monitor's recent turns"
	}
	// Newest first, which is what a person asking "what is it doing" wants, and
	// stable so two reads of the same state draw the same list.
	sort.SliceStable(activity.Turns, func(i, j int) bool {
		return activity.Turns[i].Turn > activity.Turns[j].Turn
	})
	out.Activity = &activity
	return out, nil
}

// workMonitorPage is the one hop. It classifies the platform's refusals exactly
// as the task reads do, and reuses their two errors rather than inventing a
// second vocabulary: the panel's three answers — no monitor, no work records,
// not awake — are the same three here, and a surface that spelled them
// differently would need a second set of app strings for one fact.
func (e *Engine) workMonitorPage(ctx context.Context, sessionID string) (workMonitorView, error) {
	path := "/sessions/" + url.PathEscape(sessionID) + "/work/monitor"
	status, raw, err := e.platform.Do(ctx, http.MethodGet, path, nil)
	if err != nil {
		return workMonitorView{}, fmt.Errorf("read the monitor view: %w", err)
	}
	switch status {
	case http.StatusOK:
	case http.StatusNotImplemented, http.StatusNotFound:
		// A control plane without the route, or a session type that keeps no
		// work records. Neither is "there is no monitor" — an unpaired answer
		// here would tell a person their monitor is gone when the truth is that
		// this deployment cannot be asked.
		return workMonitorView{}, ErrTasksUnsupported
	case http.StatusConflict:
		// Snapshotted or holding no pod. That is not a resting monitor — and
		// reading must not wake the session to find out.
		return workMonitorView{}, ErrTasksUnavailable
	default:
		return workMonitorView{}, platformError("the monitor view", status, raw)
	}
	var decoded workMonitorView
	if err := json.Unmarshal(raw, &decoded); err != nil {
		return workMonitorView{}, fmt.Errorf("decode the monitor view: %w", err)
	}
	return decoded, nil
}
