package chat

import (
	"context"
	"errors"
	"net/http"
	"net/url"
	"strings"
)

// Deleting the codex session answering the conversation (PRD-1 AC17). Only
// the session goes: chat_messages, the message waiting to be sent and the
// conversation row are this server's and stay as they are. The row merely
// stops pointing at a session, so the next message opens a new one (AC4).

var (
	// ErrDeleteSessionUnnamed means the request did not say which session it
	// means. Like the archive, "whatever is current" is not an answer.
	ErrDeleteSessionUnnamed = errors.New("say which session to delete")
	// ErrDeleteSessionChanged means the named session is no longer the one
	// answering this conversation, so the one the person confirmed is not the
	// one a delete would reach.
	ErrDeleteSessionChanged = errors.New("another session answers this conversation now")
)

// DeleteSessionResult says which session went. AlreadyGone is true when the
// platform had none by that name, which leaves the conversation in the same
// place: unlinked, with its history.
type DeleteSessionResult struct {
	SessionID   string `json:"session_id"`
	AlreadyGone bool   `json:"already_gone"`
}

// DeleteSession deletes the codex session answering userID's conversation and
// unlinks it, keeping everything this server stores.
//
// The session is taken from the signed in user's own row and only compared
// with expectedSessionID, so a request can never name somebody else's.
//
// A turn still running is refused rather than cut off, including one this
// server is not following (a scheduled turn, or one it lost in a restart).
// Finished turns not read yet are stored first, because the transcript they
// are in goes with the session; if they cannot be read, nothing is deleted.
func (e *Engine) DeleteSession(ctx context.Context, userID int64, expectedSessionID string) (DeleteSessionResult, error) {
	expected := strings.TrimSpace(expectedSessionID)
	if expected == "" {
		return DeleteSessionResult{}, ErrDeleteSessionUnnamed
	}
	if !e.claimQuiet(userID) {
		return DeleteSessionResult{}, ErrBusy
	}
	handedOff := false
	defer func() {
		if !handedOff {
			e.release(userID)
		}
	}()
	// Read under the hold: a turn that just ended may have moved the offset.
	conv, err := e.store.Conversation(ctx, userID)
	if err != nil {
		return DeleteSessionResult{}, err
	}
	sessionID := conv.PlatformSessionID
	if sessionID == "" {
		return DeleteSessionResult{}, ErrNoConversation
	}
	if sessionID != expected {
		return DeleteSessionResult{}, ErrDeleteSessionChanged
	}
	if e.readable(ctx, sessionID) {
		_, err := e.catchUp(ctx, userID, conv.ID, sessionID, conv.transcriptOffset, conv.transcriptDelivered)
		if errors.Is(err, errBusyHandedOff) {
			handedOff = true // the background follower releases the hold
			e.showPending(userID)
			return DeleteSessionResult{}, ErrBusy
		}
		if err != nil {
			return DeleteSessionResult{}, err
		}
	}
	// From here on a caller going away must not leave the session deleted and
	// the conversation still pointing at it.
	ctx = context.WithoutCancel(ctx)
	alreadyGone, err := e.deletePlatformSession(ctx, sessionID)
	if err != nil {
		return DeleteSessionResult{}, err
	}
	e.markDeleted(sessionID)
	if err := e.store.SetPlatform(ctx, userID, conv.ID, "", 0); err != nil {
		return DeleteSessionResult{}, err
	}
	// A waiting message was held back for the session that just went.
	e.forgetRetry(userID)
	return DeleteSessionResult{SessionID: sessionID, AlreadyGone: alreadyGone}, nil
}

// deletePlatformSession deletes sessionID and reports whether it was already
// gone. An answer that leaves the outcome open (none at all, or a 5xx such as
// a gateway timing out on a slow teardown) is settled by looking the session
// up: the platform removes the record last, so a 404 means it is deleted.
func (e *Engine) deletePlatformSession(ctx context.Context, sessionID string) (alreadyGone bool, err error) {
	path := "/sessions/" + url.PathEscape(sessionID)
	status, raw, err := e.platform.Do(ctx, http.MethodDelete, path, nil)
	if err == nil {
		switch status {
		case http.StatusOK, http.StatusNoContent:
			return false, nil
		case http.StatusNotFound:
			return true, nil
		case http.StatusConflict:
			return false, ErrBusy
		}
		err = platformError("delete", status, raw)
	}
	if status == 0 || status >= http.StatusInternalServerError {
		if now, _, getErr := e.platform.Do(ctx, http.MethodGet, path, nil); getErr == nil && now == http.StatusNotFound {
			return false, nil
		}
	}
	return false, err
}

// showPending turns a quiet hold into the reply it was handed to, so the apps
// show the turn that made the delete wait.
func (e *Engine) showPending(userID int64) {
	e.mu.Lock()
	if p, ok := e.turns[userID]; ok {
		p.quiet = false
	}
	e.mu.Unlock()
}

func (e *Engine) markDeleted(sessionID string) {
	e.mu.Lock()
	e.deleted[sessionID] = true
	e.mu.Unlock()
}

func (e *Engine) wasDeleted(sessionID string) bool {
	e.mu.Lock()
	defer e.mu.Unlock()
	return e.deleted[sessionID]
}
