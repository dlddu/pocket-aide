package handlers

import (
	"bytes"
	"encoding/json"
	"io"
	"net/http"
	"net/url"
	"slices"
	"strings"
	"unicode/utf8"

	"github.com/go-chi/chi/v5"

	"github.com/dlddu/pocket-aide/backend/internal/chat"
	"github.com/dlddu/pocket-aide/backend/internal/sessions"
)

const (
	codeSessionActionUnsupported = "session_action_unsupported"
	codeSessionTurnRunning       = "session_turn_running"
	codePluginRefreshFailed      = "plugin_refresh_failed"
	codeSessionStopInvalid       = "session_stop_invalid"
)

type platformReadResult struct {
	sessions.ReadResult
	Turns []struct {
		Ticket string `json:"ticket"`
		Seq    int    `json:"seq"`
		State  string `json:"state"`
	} `json:"turns"`
}

func (p platformReadResult) result() sessions.ReadResult {
	out := p.ReadResult
	out.RunningTurn = nil
	for _, t := range p.Turns {
		if t.State == chat.RequestRunning && t.Ticket != "" {
			out.RunningTurn = &sessions.RunningTurn{Ticket: t.Ticket, Seq: t.Seq}
		}
	}
	return out
}

// ReadSession handles POST /api/sessions/{id}/read. Of the turns the platform
// reports beside the output, only the running one's name reaches the app.
func ReadSession(client *sessions.Client) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		raw, ok := readSessionBody(w, r)
		if !ok {
			return
		}
		var body []byte
		if len(bytes.TrimSpace(raw)) > 0 {
			body = raw
		}
		status, resp, err := client.Do(r.Context(), http.MethodPost, sessionPath(r, "/read"), body)
		if err != nil {
			writeUnreachable(w)
			return
		}
		if status != http.StatusOK {
			writePlatformError(w, status, resp)
			return
		}
		var out platformReadResult
		if err := json.Unmarshal(resp, &out); err != nil {
			writeSessionError(w, http.StatusBadGateway)
			return
		}
		writeJSON(w, http.StatusOK, out.result())
	}
}

func sessionPath(r *http.Request, suffix string) string {
	return "/sessions/" + url.PathEscape(chi.URLParam(r, "id")) + suffix
}

// admitSessionAction answers the request itself unless the session exists for
// this caller's tenant, its workload takes action and it is not archived.
//
// The state is checked here because the platform's own refresh restores an
// archived session first, and a restore is only ever the person's explicit
// action (PRD-11 AC9). GET is the read that wakes nothing.
func admitSessionAction(w http.ResponseWriter, r *http.Request, client *sessions.Client, action string) bool {
	status, raw, err := client.Do(r.Context(), http.MethodGet, sessionPath(r, ""), nil)
	if err != nil {
		writeUnreachable(w)
		return false
	}
	if status != http.StatusOK {
		writePlatformError(w, status, raw)
		return false
	}
	var s sessions.Session
	if err := json.Unmarshal(raw, &s); err != nil {
		writeSessionError(w, http.StatusBadGateway)
		return false
	}
	if !slices.Contains(s.Supports(), action) {
		writeSessionActionUnsupported(w)
		return false
	}
	if s.State == sessions.StateSnapshot {
		writeSessionError(w, http.StatusUnprocessableEntity)
		return false
	}
	return true
}

func writeSessionActionUnsupported(w http.ResponseWriter) {
	writeJSON(w, http.StatusNotImplemented, map[string]string{
		"error": "this session's workload does not take that action", "code": codeSessionActionUnsupported,
	})
}

// RefreshSessionPlugins handles POST /api/sessions/{id}/refresh-plugins: a
// codex session fetches its plugin skills again between turns, keeping its
// conversation (PRD-11 AC15).
func RefreshSessionPlugins(client *sessions.Client) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if !admitSessionAction(w, r, client, sessions.ActionRefreshPlugins) {
			return
		}
		status, raw, err := client.Do(r.Context(), http.MethodPost, sessionPath(r, "/plugins/refresh"), nil)
		if err != nil {
			writeUnreachable(w)
			return
		}
		switch status {
		case http.StatusOK:
			var out chat.PluginRefresh
			if err := json.Unmarshal(raw, &out); err != nil {
				writeSessionError(w, http.StatusBadGateway)
				return
			}
			writeJSON(w, http.StatusOK, out)
		case http.StatusConflict:
			writeJSON(w, status, map[string]string{
				"error": "a turn is running or queued", "code": codeSessionTurnRunning,
			})
		case http.StatusUnprocessableEntity:
			writeSessionActionUnsupported(w)
		case http.StatusBadGateway:
			writeJSON(w, status, map[string]string{
				"error": "plugin refresh failed", "code": codePluginRefreshFailed,
			})
		default:
			writePlatformError(w, status, raw)
		}
	}
}

type stopSessionTurnPayload struct {
	Ticket string `json:"ticket"`
	Seq    int    `json:"seq,omitempty"`
	Text   string `json:"text"`
}

// sessionStopOutcome keeps the delivery apart from where the turn stands: a
// delivered intent is not a turn that ended.
type sessionStopOutcome struct {
	Delivery  string `json:"delivery"`
	TurnState string `json:"turnState,omitempty"`
	EndStatus string `json:"endStatus,omitempty"`
}

// StopSessionTurn handles POST /api/sessions/{id}/stop: conveys the person's
// words to the one turn the ticket names (PRD-11 AC16).
//
// The ticket is required. Without one the platform delivers to whichever turn
// is running, which by then may be a request nobody asked to stop. A refusal
// is 409 with the outcome, and nothing is queued behind it.
func StopSessionTurn(client *sessions.Client) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		var p stopSessionTurnPayload
		err := json.NewDecoder(io.LimitReader(r.Body, chatRequestBodyLimit)).Decode(&p)
		p.Ticket, p.Text = strings.TrimSpace(p.Ticket), strings.TrimSpace(p.Text)
		if err != nil || p.Ticket == "" || p.Seq < 0 || p.Text == "" ||
			utf8.RuneCountInString(p.Text) > chat.StopIntentTextMax {
			writeJSON(w, http.StatusBadRequest, map[string]string{
				"error": "body must be {ticket, seq, text}", "code": codeSessionStopInvalid,
			})
			return
		}
		if !admitSessionAction(w, r, client, sessions.ActionStopTurn) {
			return
		}
		body, err := json.Marshal(p)
		if err != nil {
			http.Error(w, "encode failed", http.StatusInternalServerError)
			return
		}
		status, raw, err := client.Do(r.Context(), http.MethodPost, sessionPath(r, "/steer"), body)
		if err != nil {
			writeUnreachable(w)
			return
		}
		switch status {
		case http.StatusOK, http.StatusConflict:
			writeStopOutcome(w, status, raw)
		case http.StatusUnprocessableEntity:
			writeSessionActionUnsupported(w)
		default:
			writePlatformError(w, status, raw)
		}
	}
}

func writeStopOutcome(w http.ResponseWriter, status int, raw []byte) {
	var answer struct {
		Status   string `json:"status"`
		Replayed bool   `json:"replayed"`
		Target   struct {
			State     string `json:"state"`
			EndStatus string `json:"endStatus"`
		} `json:"target"`
	}
	if err := json.Unmarshal(raw, &answer); err != nil || answer.Status == "" {
		// The platform's other 409 is a lifecycle operation holding the
		// session. It names no delivery, so it must not read as a refusal.
		if status == http.StatusOK {
			status = http.StatusBadGateway
		}
		writeSessionError(w, status)
		return
	}
	out := sessionStopOutcome{
		Delivery: chat.StopRefused, TurnState: answer.Target.State, EndStatus: answer.Target.EndStatus,
	}
	if status == http.StatusOK && answer.Status == "applied" {
		out.Delivery = chat.StopDelivered
		if answer.Replayed {
			out.Delivery = chat.StopReplayed
		}
		writeJSON(w, http.StatusOK, out)
		return
	}
	writeJSON(w, http.StatusConflict, out)
}
