package handlers

import (
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"strings"

	"github.com/dlddu/pocket-aide/backend/internal/auth"
	"github.com/dlddu/pocket-aide/backend/internal/chat"
	"github.com/go-chi/chi/v5"
)

// GetChatRequests handles GET /api/chat/requests: which of the caller's own
// recent requests this conversation's session is running, queued behind it, or
// finished with — the picker a person opens before naming one (AC12).
//
// Read-only, and it does not wake a sleeping session: a session holding no pod
// is running nothing, and restoring it to find that out would make the read
// change what it reports on. That case is 409, not an empty list — an empty
// list would say "nothing of yours is running", which is a claim this read
// cannot make about a session it never asked.
func GetChatRequests(engine *chat.Engine) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		u, ok := auth.FromContext(r.Context())
		if !ok {
			http.Error(w, "no user in context", http.StatusInternalServerError)
			return
		}
		list, err := engine.Requests(r.Context(), u.ID)
		if err != nil {
			writeChatStopError(w, err)
			return
		}
		writeJSON(w, http.StatusOK, list)
	}
}

// postChatStopBody is what the app sends: the words the person typed and the id
// that makes a retry one intent. The request is named in the path, so the body
// cannot aim the intent at another request, and there is no session field — the
// server derives the session from the authenticated user's own conversation.
type postChatStopBody struct {
	ID   string `json:"id"`
	Text string `json:"text"`
}

// PostChatStopRequest handles POST /api/chat/requests/{messageID}/stop: one
// intent to wind down the single request {messageID} names (AC12, platform
// AC-J9's targeted mid-turn message).
//
// The status says what became of the **delivery** and nothing more:
//
//   - 200 the running turn was handed the words (`delivered`), or an identical
//     intent under the same id already was (`replayed`). Neither says the turn
//     ended — only the body's `target.state` and `end_status` report that.
//   - 409 the words never reached a turn (`refused`), **with the same body**, so
//     the screen has the request's own state and the platform's reason. A
//     refusal is not queued: the ordinary send falls back to the queue so a
//     message is never lost, but an intent to stop that arrives after the thing
//     it meant to stop is a new instruction nobody gave.
//   - 422 this server has no receipt for that request, so it cannot be named at
//     all. Its own status because the answer is neither "not yours" (404) nor
//     "it has finished" (409 with a done target).
//
// Other requests of the conversation are untouched in every one of those: this
// route names one receipt and the platform resolves it before writing anything.
func PostChatStopRequest(engine *chat.Engine) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		u, ok := auth.FromContext(r.Context())
		if !ok {
			http.Error(w, "no user in context", http.StatusInternalServerError)
			return
		}
		// The key names a request of either conversation of this session: a bare
		// message id for one this chat sent, or `monitor:<digest>` for one
		// already handed over (AC12). It stays in the same path segment the
		// route always had, so a client that only knows message ids is
		// unchanged.
		key := strings.TrimSpace(chi.URLParam(r, "messageID"))
		if key == "" {
			writeJSON(w, http.StatusBadRequest, map[string]string{
				"error": "a request is named by its key", "code": "stop_invalid",
			})
			return
		}
		var body postChatStopBody
		if err := json.NewDecoder(io.LimitReader(r.Body, chatRequestBodyLimit)).Decode(&body); err != nil {
			writeJSON(w, http.StatusBadRequest, map[string]string{
				"error": "body must be {id, text}", "code": "stop_invalid",
			})
			return
		}
		outcome, err := engine.StopRequest(r.Context(), u.ID, key, body.ID, body.Text)
		if err != nil {
			switch {
			case errors.Is(err, chat.ErrStopInvalid):
				writeJSON(w, http.StatusBadRequest, map[string]string{
					"error": err.Error(), "code": "stop_invalid",
				})
			case errors.Is(err, chat.ErrRequestUnidentified):
				writeJSON(w, http.StatusUnprocessableEntity, map[string]string{
					"error": err.Error(), "code": "request_unidentified",
				})
			case errors.Is(err, chat.ErrRequestNotNamed):
				// A key that names nothing this user owns right now — a stale
				// monitor generation, or a key that was never theirs. The same
				// answer for both, so a guessed digest learns nothing.
				writeJSON(w, http.StatusNotFound, map[string]string{
					"error": chat.ErrRequestNotNamed.Error(), "code": "request_not_found",
				})
			case errors.Is(err, chat.ErrNotFound):
				// The id is not a request of the signed-in user's own
				// conversation. Naming another person's message lands here too,
				// which is the point: the lookup is scoped, so there is no answer
				// that distinguishes "not yours" from "not a message".
				writeJSON(w, http.StatusNotFound, map[string]string{
					"error": "that request is not in this conversation", "code": "request_not_found",
				})
			case errors.Is(err, chat.ErrStopConflict):
				writeJSON(w, http.StatusConflict, map[string]string{
					"error": err.Error(), "code": "stop_conflict",
				})
			default:
				writeChatStopError(w, err)
			}
			return
		}
		// A refusal carries the whole outcome, not an error string: the reason and
		// the request's own state are what a person acts on, and a 409 with only a
		// sentence would make the screen guess which of the six states it was.
		if outcome.Delivery == chat.StopRefused {
			writeJSON(w, http.StatusConflict, outcome)
			return
		}
		writeJSON(w, http.StatusOK, outcome)
	}
}

// writeChatStopError maps the two refusals that are about the session rather
// than about one request. They keep the task panel's own statuses — 501 "this
// session has no such path", 409 "it is not awake" — because those are one fact
// each and a second vocabulary for them would need app strings that could drift
// from the first.
func writeChatStopError(w http.ResponseWriter, err error) {
	switch {
	case errors.Is(err, chat.ErrStopUnsupported):
		writeJSON(w, http.StatusNotImplemented, map[string]string{
			"error": chat.ErrStopUnsupported.Error(), "code": "stop_unsupported",
		})
	case errors.Is(err, chat.ErrStopUnavailable), errors.Is(err, chat.ErrNoConversation):
		// No conversation yet means no session, so nothing of this person's is
		// running — the same sentence as a sleeping session, and never an empty
		// list of requests.
		writeJSON(w, http.StatusConflict, map[string]string{
			"error": chat.ErrStopUnavailable.Error(), "code": "stop_unavailable",
		})
	default:
		writeChatError(w, err)
	}
}
