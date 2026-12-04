package handlers

import (
	"errors"
	"net/http"

	"github.com/dlddu/pocket-aide/backend/internal/auth"
	"github.com/dlddu/pocket-aide/backend/internal/chat"
	"github.com/go-chi/chi/v5"
)

// GetChatMonitor handles GET /api/chat/monitor: where the separate monitor of
// the caller's own conversation stands.
//
// Read-only and passive in the platform's sense — it restores nothing, writes
// nothing and queues the monitor nothing, so opening the panel cannot be a
// second way to ask for work. The session is derived from the authenticated
// user's row rather than taken from the request, so one user cannot read
// another's monitor.
//
// The answers the panel has to tell apart are separate: a `paired: false` body
// is "this conversation has no separate monitor", 501 is "this session keeps no
// work records or this platform cannot be asked", and 409 is "the session is
// not awake, so it cannot be read" — never an unpaired body, which would tell
// a person their monitor is gone when the truth is that nobody asked it.
func GetChatMonitor(engine *chat.Engine) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		u, ok := auth.FromContext(r.Context())
		if !ok {
			http.Error(w, "no user in context", http.StatusInternalServerError)
			return
		}
		view, err := engine.Monitor(r.Context(), u.ID)
		if err != nil {
			writeChatMonitorError(w, err)
			return
		}
		writeJSON(w, http.StatusOK, view)
	}
}

// GetChatMonitorTurn handles GET /api/chat/monitor/turns/{receipt}: one turn of
// that monitor, as a person opens it from the panel.
//
// Unlike the view above this is **not** passive: one turn's own account lives in
// the monitor's conversation, and reading a conversation is an access to the
// session that can restore a snapshot. That is why it is its own route and its
// own gesture — a person asking for one turn — rather than something the panel
// pulls while it is merely on screen.
//
// A receipt this run of the monitor no longer has is 404 with its own code: the
// log is gone with the monitor's restart, which is a different thing from the
// request being gone, and the app says so rather than implying the work
// vanished.
func GetChatMonitorTurn(engine *chat.Engine) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		u, ok := auth.FromContext(r.Context())
		if !ok {
			http.Error(w, "no user in context", http.StatusInternalServerError)
			return
		}
		log, err := engine.MonitorLog(r.Context(), u.ID, chi.URLParam(r, "receipt"))
		if err != nil {
			switch {
			case errors.Is(err, chat.ErrMonitorReceiptInvalid):
				writeJSON(w, http.StatusBadRequest, map[string]string{
					"error": chat.ErrMonitorReceiptInvalid.Error(),
					"code":  "monitor_receipt_invalid",
				})
			case errors.Is(err, chat.ErrMonitorTurnUnknown):
				writeJSON(w, http.StatusNotFound, map[string]string{
					"error": chat.ErrMonitorTurnUnknown.Error(),
					"code":  "monitor_turn_unknown",
				})
			default:
				writeChatMonitorError(w, err)
			}
			return
		}
		writeJSON(w, http.StatusOK, log)
	}
}

// writeChatMonitorError maps the two shared refusals the task reads already
// use. They are deliberately the same errors with the same codes: the panel's
// "this session keeps no work records" and "the session is not awake" are one
// fact each, and a second vocabulary for them would need a second set of app
// strings that could drift from the first.
func writeChatMonitorError(w http.ResponseWriter, err error) {
	switch {
	case errors.Is(err, chat.ErrTasksUnsupported):
		writeJSON(w, http.StatusNotImplemented, map[string]string{
			"error": chat.ErrTasksUnsupported.Error(),
			"code":  "task_ledger_unsupported",
		})
	case errors.Is(err, chat.ErrTasksUnavailable):
		writeJSON(w, http.StatusConflict, map[string]string{
			"error": chat.ErrTasksUnavailable.Error(),
			"code":  "task_ledger_unavailable",
		})
	default:
		writeChatError(w, err)
	}
}
