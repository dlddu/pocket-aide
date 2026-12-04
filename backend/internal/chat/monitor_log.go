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

// One turn of the separate monitor, as a person opens it from the panel.
//
// This is a **deliberately separate, explicit read**, and the reason is that it
// is not the same kind of read as the panel's. Where the monitor stands is
// answered by the platform's passive work view — no restore, no access. One
// turn's own account lives in the monitor's conversation, and reading a
// conversation is an access to the session: it can restore a snapshot. A panel
// that pulled it on open would wake a session every time somebody glanced at
// the chat tab, so it happens only when a person asks for that one turn.
//
// What the answer carries is the monitor's own account of that turn and how it
// ended — nothing else from inside the session. The monitor's conversation is
// the monitor's; the person reading this is the owner of the conversation the
// monitor serves, and the session is derived from their own row, so there is no
// id in the request that could aim this at somebody else's monitor.
//
// What it deliberately does **not** carry: this app never assembles a second
// copy of the task record here. What the monitor decided is in the work records
// the task panel already reads, and the one thing this adds is the turn's own
// ending. A reader that showed both as one would have two accounts of one turn
// and no way to say which is right when they differ.

// ErrMonitorTurnUnknown is a receipt this run of the monitor does not have:
// either the monitor restarted since (its conversation and its receipts both
// start again) or the receipt is from a turn it no longer holds. It is reported
// as its own class because the app's answer is different — the turn is not
// missing from the record, the *log* is gone, and the request it belonged to
// may well still be owed.
var ErrMonitorTurnUnknown = errors.New("this run of the monitor does not have that turn")

// ErrMonitorReceiptInvalid is a request that named no turn at all.
var ErrMonitorReceiptInvalid = errors.New("no monitor turn was named")

// MonitorLog is one monitor turn as the app shows it.
type MonitorLog struct {
	SessionID string `json:"session_id"`
	Receipt   string `json:"receipt"`
	// Run is the monitor run this turn belongs to, so a reader comparing it
	// with the panel's run can see that the monitor restarted in between.
	Run string `json:"run,omitempty"`
	// Turn is the turn number in the monitor's conversation — the same number
	// the panel shows beside a handed-over request, which is what lets a person
	// tell that this log is that request's.
	Turn int `json:"turn,omitempty"`
	// State is the monitor's own word for the turn: queued, running, done and
	// the rest.
	State string `json:"state"`
	// Ended, Failed and Status are the ending, split the way the panel's rows
	// split it: a turn that ended badly is a result, not a missing one.
	Ended  bool   `json:"ended"`
	Failed bool   `json:"failed,omitempty"`
	Status string `json:"status,omitempty"`
	// Answer is what the monitor wrote in that turn. Empty for a turn that has
	// not got there, which the app says as "still working" rather than as an
	// empty answer.
	Answer  string `json:"answer,omitempty"`
	EndedAt string `json:"ended_at,omitempty"`
	// Partial says the turn has not ended, so this account can still change.
	// Carried so the app can mark it rather than presenting a snapshot of a
	// running turn as the final word.
	Partial bool `json:"partial,omitempty"`
	// Steps is what the monitor did in that turn, in the facts the platform
	// publishes: its own sentences and the display names of the tools it
	// called. Nothing else — no tool arguments, no results, no failure text and
	// none of the model's reasoning (platform AC-N16).
	Steps []MonitorStep `json:"steps"`
	// Dropped is how many steps the platform's own bound left out, so the app
	// can say the list is a window rather than the whole turn.
	Dropped int `json:"dropped,omitempty"`
	// Collected says the platform was recording that turn's steps at all.
	// **False is "cannot be determined"**, not "the monitor did nothing": a
	// turn from a previous run of the monitor, or any turn from before the
	// platform published any of this, was never written down. Collapsing the
	// two would tell a person a busy turn was a quiet one.
	Collected bool `json:"collected"`
}

// MonitorStep is one published step of a monitor turn.
type MonitorStep struct {
	// Kind is MonitorStepMessage or MonitorStepTool.
	Kind string `json:"kind"`
	// Text is the monitor's own sentence, on a message step.
	Text string `json:"text,omitempty"`
	// Truncated says the platform cut Text at its own bound.
	Truncated bool `json:"truncated,omitempty"`
	// Tool is the display name, on a tool step. It is the name the monitor's
	// own conversation already shows, which is the surface its permissions
	// allow it to call — so no permission decision is made here.
	Tool string `json:"tool,omitempty"`
	// Status is MonitorToolStarted or MonitorToolFailed.
	Status string `json:"status,omitempty"`
	At     string `json:"at,omitempty"`
}

// The step kinds and tool statuses this route answers with. Keep in step with
// dlddu/session-platform `control-plane/internal/session/manager.go`
// (TurnPublicEvent) — a word this app spelled differently would arrive as an
// empty string and be drawn as neither kind.
const (
	MonitorStepMessage = "message"
	MonitorStepTool    = "tool"
	MonitorToolStarted = "started"
	MonitorToolFailed  = "failed"
)

// monitorReadResp is the platform's lane read, decoded into what this reads.
type monitorReadResp struct {
	Payload string `json:"payload"`
	Turn    *struct {
		Ticket      string `json:"ticket"`
		Epoch       string `json:"epoch"`
		Seq         int    `json:"seq"`
		State       string `json:"state"`
		Status      string `json:"status"`
		EndedAt     string `json:"ended_at"`
		FinalAnswer string `json:"final_answer"`
		Events      []struct {
			Kind      string `json:"kind"`
			Text      string `json:"text"`
			Truncated bool   `json:"truncated"`
			Tool      string `json:"tool"`
			Status    string `json:"status"`
			At        string `json:"at"`
		} `json:"events"`
		EventsDropped   int  `json:"events_dropped"`
		EventsCollected bool `json:"events_collected"`
	} `json:"turn"`
}

// monitorTurnStateUnknownRun is the platform's word for a receipt issued by a
// previous run of the lane. Keep in step with dlddu/session-platform
// `data-plane/cmd/agent/turn_ticket.go` (turnTicketUnknownRun).
const monitorTurnStateUnknownRun = "unknown_run"

// monitorTurnStateAbsent is a receipt this run never issued.
const monitorTurnStateAbsent = "absent"

// MonitorLog reads one turn of this user's monitor.
//
// receipt is opaque to the app and comes from the panel's own activity list, so
// a caller cannot ask about a turn the panel did not already show them.
func (e *Engine) MonitorLog(ctx context.Context, userID int64, receipt string) (MonitorLog, error) {
	receipt = strings.TrimSpace(receipt)
	if receipt == "" {
		return MonitorLog{}, ErrMonitorReceiptInvalid
	}
	conv, err := e.store.Conversation(ctx, userID)
	if err != nil {
		return MonitorLog{}, err
	}
	if conv.platformSessionID == "" {
		// No session, so no monitor and no turn of one. This is the same answer
		// the panel gives for "not paired" rather than an error.
		return MonitorLog{}, ErrMonitorTurnUnknown
	}
	body, _ := json.Marshal(map[string]any{
		"lane": "monitor", "ticket": receipt, "offset": 0,
	})
	path := "/sessions/" + url.PathEscape(conv.platformSessionID) + "/read"
	status, raw, err := e.platform.Do(ctx, http.MethodPost, path, body)
	if err != nil {
		return MonitorLog{}, fmt.Errorf("read a monitor turn: %w", err)
	}
	switch status {
	case http.StatusOK:
	case http.StatusNotImplemented, http.StatusBadRequest:
		// A session with no monitor lane refuses the lane rather than answering
		// about the person's own chat — which is the refusal we want, because
		// answering from the wrong conversation would show the person their own
		// words as the monitor's account.
		return MonitorLog{}, ErrTasksUnsupported
	case http.StatusNotFound:
		return MonitorLog{}, ErrMonitorTurnUnknown
	default:
		return MonitorLog{}, platformError("a monitor turn", status, raw)
	}
	var decoded monitorReadResp
	if err := json.Unmarshal(raw, &decoded); err != nil {
		return MonitorLog{}, fmt.Errorf("decode a monitor turn: %w", err)
	}
	if decoded.Turn == nil {
		// The lane answered its scrollback but said nothing about the receipt.
		// That is a platform that does not resolve receipts on this path, and
		// showing the whole conversation instead would hand the person every
		// turn of the monitor when they asked about one.
		return MonitorLog{}, ErrMonitorTurnUnknown
	}
	turn := decoded.Turn
	if turn.State == monitorTurnStateUnknownRun || turn.State == monitorTurnStateAbsent {
		return MonitorLog{}, ErrMonitorTurnUnknown
	}
	ended := strings.TrimSpace(turn.EndedAt) != "" || turn.State == "done"
	out := MonitorLog{
		SessionID: conv.platformSessionID,
		Receipt:   turn.Ticket,
		Run:       turn.Epoch,
		Turn:      turn.Seq,
		State:     turn.State,
		Ended:     ended,
		Failed:    ended && turn.Status != "" && turn.Status != turnStatusOK,
		Status:    turn.Status,
		EndedAt:   turn.EndedAt,
		Partial:   !ended,
	}
	// The turn's own final answer when the platform resolved one; otherwise
	// what the lane's scrollback carried for it. The receipt's answer is
	// preferred because it is scoped to this turn, where the payload is the
	// lane's output from the offset asked for.
	if answer := strings.TrimSpace(turn.FinalAnswer); answer != "" {
		out.Answer = answer
	} else {
		out.Answer = strings.TrimSpace(stripTurnMarkers(decoded.Payload))
	}
	// What the monitor did, step by step. Only the two kinds the platform
	// publishes are relayed: a step this app does not recognise is dropped
	// rather than shown as a blank row, because a row a person cannot read
	// invites them to guess what it was.
	out.Collected = turn.EventsCollected
	out.Dropped = turn.EventsDropped
	out.Steps = []MonitorStep{}
	for _, event := range turn.Events {
		switch event.Kind {
		case MonitorStepMessage:
			if text := strings.TrimSpace(event.Text); text != "" {
				out.Steps = append(out.Steps, MonitorStep{
					Kind: MonitorStepMessage, Text: text,
					Truncated: event.Truncated, At: event.At,
				})
			}
		case MonitorStepTool:
			if tool := strings.TrimSpace(event.Tool); tool != "" {
				status := event.Status
				if status != MonitorToolFailed {
					status = MonitorToolStarted
				}
				out.Steps = append(out.Steps, MonitorStep{
					Kind: MonitorStepTool, Tool: tool, Status: status, At: event.At,
				})
			}
		}
	}
	return out, nil
}

// stripTurnMarkers drops the transcript's own framing from a payload.
//
// The markers are the platform's bookkeeping, not anybody's words. Leaving them
// in would put internal framing in front of a person as if the monitor had
// said it, and the markers are also how this app's own chat reader finds turn
// boundaries — two readers disagreeing about what is content is how one of them
// starts showing the other's scaffolding.
func stripTurnMarkers(payload string) string {
	if payload == "" {
		return ""
	}
	sentinel := string(rune(turnSentinel))
	var kept []string
	for _, line := range strings.Split(payload, "\n") {
		if strings.Contains(line, sentinel) &&
			strings.HasPrefix(strings.TrimLeft(line, sentinel), turnLead) {
			continue
		}
		kept = append(kept, line)
	}
	return strings.Join(kept, "\n")
}
