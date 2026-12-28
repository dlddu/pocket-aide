package handlers

import (
	"context"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"strconv"

	"github.com/dlddu/pocket-aide/backend/internal/auth"
	"github.com/dlddu/pocket-aide/backend/internal/chat"
)

const (
	// A batch of chat.TaskPinMaxBatch events with every list full stays under
	// this, so the size limit never refuses what the count limit accepts.
	maxTaskPinDiagnosticsBytes = 512 * 1024

	defaultTaskPinPage = 200
	maxTaskPinPage     = 500
)

// TaskPinRecorder takes what one user's app noticed about its pins.
type TaskPinRecorder interface {
	Record(ctx context.Context, userID int64, events []chat.TaskPinEvent) (int, error)
}

// TaskPinReader hands back one user's pin history.
type TaskPinReader interface {
	List(ctx context.Context, userID int64) ([]chat.TaskPinRow, error)
}

type taskPinDiagnosticsBody struct {
	Events []chat.TaskPinEvent `json:"events"`
}

// PostChatTaskPinDiagnostics handles POST /api/chat/task-pin-diagnostics. The
// subject is the signed-in user, never a parameter. The pins themselves are
// not sent: this is a record of what happened to them, in digests.
func PostChatTaskPinDiagnostics(recorder TaskPinRecorder) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		u, ok := auth.FromContext(r.Context())
		if !ok {
			writeError(w, http.StatusUnauthorized, "unauthenticated")
			return
		}
		raw, err := io.ReadAll(http.MaxBytesReader(w, r.Body, maxTaskPinDiagnosticsBytes))
		if err != nil {
			writeError(w, http.StatusRequestEntityTooLarge, "body too large")
			return
		}
		var body taskPinDiagnosticsBody
		if err := json.Unmarshal(raw, &body); err != nil {
			writeError(w, http.StatusBadRequest, "invalid body")
			return
		}
		kept, err := recorder.Record(r.Context(), u.ID, body.Events)
		if err != nil {
			slog.ErrorContext(r.Context(), "record task pin diagnostics", "error", err)
			writeError(w, http.StatusInternalServerError, "could not record")
			return
		}
		writeJSON(w, http.StatusOK, map[string]int{"kept": kept, "dropped": len(body.Events) - kept})
	}
}

// GetExternalTaskPinDiagnostics handles GET /api/external/task-pin-diagnostics:
// the pin history of the user who registered this caller, and what it shows.
//
// Events are paged from the newest backwards and each page reads oldest first.
// The findings are always drawn from the whole history, so a short page cannot
// hide one.
func GetExternalTaskPinDiagnostics(reader TaskPinReader) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		caller, ok := callerFromContext(r.Context())
		if !ok {
			writeError(w, http.StatusInternalServerError, "no caller in context")
			return
		}
		limit, ok := positiveQuery(r, "limit", defaultTaskPinPage)
		if !ok || limit > maxTaskPinPage {
			writeError(w, http.StatusBadRequest, "limit must be 1 to 500")
			return
		}
		before, ok := positiveQuery(r, "before", 0)
		if !ok {
			writeError(w, http.StatusBadRequest, "before must be a cursor from next_before")
			return
		}
		rows, err := reader.List(r.Context(), caller.UserID)
		if err != nil {
			slog.ErrorContext(r.Context(), "read task pin diagnostics", "error", err)
			writeError(w, http.StatusInternalServerError, "could not read")
			return
		}

		all := make([]chat.TaskPinEvent, 0, len(rows))
		end := 0
		for _, row := range rows {
			all = append(all, row.Event)
			if before == 0 || row.ID < before {
				end++
			}
		}
		start := max(0, end-int(limit))
		var next *int64
		if start > 0 {
			next = &rows[start].ID
		}
		findings := chat.TaskPinFindings(all)
		levels := map[string]int{chat.TaskPinSuspectedLoss: 0, chat.TaskPinDifference: 0, chat.TaskPinExplained: 0}
		for _, f := range findings {
			levels[f.Level]++
		}
		writeJSON(w, http.StatusOK, map[string]any{
			"events":            all[start:end],
			"count":             end - start,
			"total":             len(all),
			"next_before":       next,
			"findings":          findings,
			"finding_counts":    levels,
			"capacity":          chat.TaskPinPerUserCap,
			"retention_seconds": int(chat.TaskPinRetention.Seconds()),
		})
	}
}

func positiveQuery(r *http.Request, name string, fallback int64) (int64, bool) {
	raw := r.URL.Query().Get(name)
	if raw == "" {
		return fallback, true
	}
	n, err := strconv.ParseInt(raw, 10, 64)
	return n, err == nil && n > 0
}
