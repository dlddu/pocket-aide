package handlers

import (
	"encoding/json"
	"io"
	"net/http"

	"github.com/dlddu/pocket-aide/backend/internal/auth"
	"github.com/dlddu/pocket-aide/backend/internal/chat"
)

// What one batch of diagnostic events may weigh. The events carry only enum
// words, buckets and a short digest, so a batch at the cap is a few kilobytes;
// anything larger is not a batch of these. Kept ahead of
// chat.DiagnosticsMaxBatch so the size limit never rejects a batch the count
// limit would have accepted — a rejected batch loses events the trial needs.
const maxChatDiagnosticsBytes = 64 * 1024

// ChatDiagnosticsRecorder takes what the chat screen noticed, for one user.
type ChatDiagnosticsRecorder interface {
	Record(userID int64, events []chat.DiagnosticEvent) int
	Clear(userID int64)
}

// ChatDiagnosticsReader hands back one user's events and how many the cap
// pushed out before they could be read.
type ChatDiagnosticsReader interface {
	Events(userID int64) []chat.DiagnosticEvent
	Dropped(userID int64) int
}

type chatDiagnosticsBody struct {
	Events []chat.DiagnosticEvent `json:"events"`
}

// PostChatDiagnostics handles POST /api/chat/diagnostics: the app says what it
// saw a gesture do on the chat screen.
//
// The subject is the signed-in user, never a parameter, so one device cannot
// write into another person's buffer. The server answers with how many events
// it kept: an event using a word outside the known vocabulary is dropped
// rather than stored, which is what keeps message text and addresses out of
// here even if a future caller tries to put them in.
func PostChatDiagnostics(recorder ChatDiagnosticsRecorder) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		u, ok := auth.FromContext(r.Context())
		if !ok {
			writeError(w, http.StatusUnauthorized, "unauthenticated")
			return
		}
		raw, err := io.ReadAll(http.MaxBytesReader(w, r.Body, maxChatDiagnosticsBytes))
		if err != nil {
			writeError(w, http.StatusRequestEntityTooLarge, "body too large")
			return
		}
		var body chatDiagnosticsBody
		if err := json.Unmarshal(raw, &body); err != nil {
			writeError(w, http.StatusBadRequest, "invalid body")
			return
		}
		kept := recorder.Record(u.ID, body.Events)
		writeJSON(w, http.StatusOK, map[string]int{
			"kept":    kept,
			"dropped": len(body.Events) - kept,
		})
	}
}

// DeleteChatDiagnostics handles DELETE /api/chat/diagnostics: the app forgets
// what it recorded, so the next trial starts from an empty buffer.
func DeleteChatDiagnostics(recorder ChatDiagnosticsRecorder) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		u, ok := auth.FromContext(r.Context())
		if !ok {
			writeError(w, http.StatusUnauthorized, "unauthenticated")
			return
		}
		recorder.Clear(u.ID)
		w.WriteHeader(http.StatusNoContent)
	}
}

// GetExternalChatDiagnostics handles GET /api/external/chat-diagnostics: the
// recent chat-gesture events of the user who registered this caller.
//
// The subject is that registration and not a parameter, exactly as
// chat-presence does it (PRD-12 AC22) — there is no user id to pass, so a
// caller cannot read anybody else's. The answer carries no conversation: only
// which layer saw a pointer, how far it travelled, and whether a handler ran.
func GetExternalChatDiagnostics(reader ChatDiagnosticsReader) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		caller, ok := callerFromContext(r.Context())
		if !ok {
			writeError(w, http.StatusInternalServerError, "no caller in context")
			return
		}
		events := reader.Events(caller.UserID)
		// dropped and capacity are here so a saturated window cannot read as a
		// complete one: without them a trial whose beginning was pushed out
		// looks exactly like a trial that began where the buffer begins.
		writeJSON(w, http.StatusOK, map[string]any{
			"events":            events,
			"count":             len(events),
			"dropped":           reader.Dropped(caller.UserID),
			"capacity":          chat.DiagnosticsPerUserCap,
			"retention_seconds": int(chat.DiagnosticsRetention.Seconds()),
		})
	}
}
