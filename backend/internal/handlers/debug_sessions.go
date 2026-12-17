package handlers

import (
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"time"

	"github.com/go-chi/chi/v5"

	"github.com/dlddu/pocket-aide/backend/internal/auth"
	"github.com/dlddu/pocket-aide/backend/internal/debugsession"
)

// What one request to these routes may weigh. An observation is an enum word
// and a short value, so a batch at the cap is a few kilobytes; anything larger
// is not one of these.
const maxDebugSessionBytes = 32 * 1024

// DebugSessionStore is what the debug session routes stand on. The app and a
// caller reach different halves of it, but both halves are scoped the same way:
// the person is the signed-in user or the caller's registration, never a
// parameter.
type DebugSessionStore interface {
	Create(userID int64, opts debugsession.CreateOptions) (*debugsession.Session, error)
	Get(userID int64, id string) (*debugsession.Session, error)
	Poll(userID int64) *debugsession.Session
	Activate(userID int64, id string) (*debugsession.Session, error)
	Record(userID int64, id string, obs []debugsession.Observation) (*debugsession.Session, int, error)
}

type createDebugSessionBody struct {
	Requester  string   `json:"requester"`
	Aspects    []string `json:"aspects"`
	TTLSeconds int      `json:"ttl_seconds"`
}

type debugSessionObservationsBody struct {
	Observations []debugsession.Observation `json:"observations"`
}

// CreateExternalDebugSession handles POST /api/external/debug-sessions: an
// agent opens a debugging session on the app of the person who registered this
// caller.
//
// Creating one does not reach the phone and does not interrupt anybody — it
// leaves a request the app will find on its next poll. So the answer says the
// session exists, not that debugging mode is on; the agent learns that by
// reading the session back and seeing it go active.
func CreateExternalDebugSession(store DebugSessionStore) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		caller, ok := callerFromContext(r.Context())
		if !ok {
			writeError(w, http.StatusInternalServerError, "no caller in context")
			return
		}
		raw, err := io.ReadAll(http.MaxBytesReader(w, r.Body, maxDebugSessionBytes))
		if err != nil {
			writeError(w, http.StatusRequestEntityTooLarge, "body too large")
			return
		}
		var body createDebugSessionBody
		if err := json.Unmarshal(raw, &body); err != nil {
			writeError(w, http.StatusBadRequest, "invalid body")
			return
		}
		sess, err := store.Create(caller.UserID, debugsession.CreateOptions{
			Requester: body.Requester,
			Aspects:   body.Aspects,
			TTL:       time.Duration(body.TTLSeconds) * time.Second,
		})
		if err != nil {
			writeDebugSessionError(w, err)
			return
		}
		writeJSON(w, http.StatusCreated, sess)
	}
}

// GetExternalDebugSession handles GET /api/external/debug-sessions/{id}: what
// the app has written into one debugging session of the person who registered
// this caller.
//
// A session belonging to somebody else is not found rather than forbidden —
// whether an id exists is not a fact this caller is entitled to either.
func GetExternalDebugSession(store DebugSessionStore) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		caller, ok := callerFromContext(r.Context())
		if !ok {
			writeError(w, http.StatusInternalServerError, "no caller in context")
			return
		}
		sess, err := store.Get(caller.UserID, chi.URLParam(r, "id"))
		if err != nil {
			writeDebugSessionError(w, err)
			return
		}
		writeJSON(w, http.StatusOK, sess)
	}
}

// GetActiveDebugSession handles GET /api/debug-sessions/active: the app asking
// whether it should be in debugging mode.
//
// This is the poll. It answers with the session to collect for, or a null one
// when there is nothing to do, and it records that the app asked — which is how
// an agent tells "the app has not run since I asked" from "the app is running
// and has not got to collecting yet".
func GetActiveDebugSession(store DebugSessionStore) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		u, ok := auth.FromContext(r.Context())
		if !ok {
			writeError(w, http.StatusUnauthorized, "unauthenticated")
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{"session": store.Poll(u.ID)})
	}
}

// ActivateDebugSession handles POST /api/debug-sessions/{id}/activate: the app
// says it has turned debugging mode on for this session.
//
// It is its own route rather than a flag on the first batch of observations so
// that the agent can see debugging started even while collecting is still under
// way — the two facts fail separately and are worth reading separately.
func ActivateDebugSession(store DebugSessionStore) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		u, ok := auth.FromContext(r.Context())
		if !ok {
			writeError(w, http.StatusUnauthorized, "unauthenticated")
			return
		}
		sess, err := store.Activate(u.ID, chi.URLParam(r, "id"))
		if err != nil {
			writeDebugSessionError(w, err)
			return
		}
		writeJSON(w, http.StatusOK, sess)
	}
}

// PostDebugSessionObservations handles POST /api/debug-sessions/{id}/
// observations: what the app saw, into the session the agent opened.
//
// The server answers with how many it kept and how many it refused. An
// observation naming an item the server does not know, or one outside the
// aspects the agent asked for, is dropped rather than stored — that refusal is
// what keeps a debugging session from becoming an open channel out of the
// phone, because there is no key the app can invent.
func PostDebugSessionObservations(store DebugSessionStore) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		u, ok := auth.FromContext(r.Context())
		if !ok {
			writeError(w, http.StatusUnauthorized, "unauthenticated")
			return
		}
		raw, err := io.ReadAll(http.MaxBytesReader(w, r.Body, maxDebugSessionBytes))
		if err != nil {
			writeError(w, http.StatusRequestEntityTooLarge, "body too large")
			return
		}
		var body debugSessionObservationsBody
		if err := json.Unmarshal(raw, &body); err != nil {
			writeError(w, http.StatusBadRequest, "invalid body")
			return
		}
		sess, kept, err := store.Record(u.ID, chi.URLParam(r, "id"), body.Observations)
		if err != nil {
			writeDebugSessionError(w, err)
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{
			"kept":    kept,
			"dropped": len(body.Observations) - kept,
			"status":  sess.Status,
		})
	}
}

// writeDebugSessionError gives each refusal its own status, so neither the app
// nor an agent has to read "nothing here" and guess which of these it was.
func writeDebugSessionError(w http.ResponseWriter, err error) {
	switch {
	case errors.Is(err, debugsession.ErrNotFound):
		writeError(w, http.StatusNotFound, "no such debug session")
	case errors.Is(err, debugsession.ErrExpired):
		writeError(w, http.StatusGone, "debug session expired")
	case errors.Is(err, debugsession.ErrNoRequester):
		writeError(w, http.StatusBadRequest, "requester is required")
	case errors.Is(err, debugsession.ErrUnknownAspect):
		writeError(w, http.StatusBadRequest, "unknown aspect")
	case errors.Is(err, debugsession.ErrTTLRange):
		writeError(w, http.StatusBadRequest, "ttl_seconds out of range")
	default:
		writeError(w, http.StatusInternalServerError, "debug session failed")
	}
}
