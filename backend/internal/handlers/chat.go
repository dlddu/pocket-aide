package handlers

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/dlddu/pocket-aide/backend/internal/auth"
	"github.com/dlddu/pocket-aide/backend/internal/chat"
)

const maxChatMessageBytes = 16 * 1024

// chatArchiveBodyLimit bounds the archive request's body. It carries one
// session id, so anything larger is not a body this route has to read.
const chatArchiveBodyLimit = 4 << 10

// catchUpBudget bounds the platform calls a chat re-read makes before it
// answers (Engine.CatchUp): a slow platform delays the poll by at most this
// much, and the turns it could not read are read by a later poll.
const catchUpBudget = 5 * time.Second

// GetChat handles GET /api/chat: the user's one conversation, its messages,
// and the reply still being written, if any — the apps poll this while a
// reply is pending (PRD-1 AC1·AC4).
//
// Only the chat screen polls this route, and only while it is visible, so the
// read doubles as the presence signal (PRD-1 AC8). Recorded before the store
// is read: a DB failure does not mean the user stopped looking.
//
// ?after=<message id> returns only the messages after it, and If-None-Match
// with the last ETag gets an empty 304 — one conversation grows without end
// and the apps poll it every 1.5 s during a reply, so a full read per poll
// cost gigabytes a day of mobile data (PRD-1 AC1, 2026-11-27 개정).
//
// Without ?after this is the conversation's *newest page* — ?limit=<n> names
// its size — and never the whole conversation (PRD-1 AC1, 2026-11-28 개정).
// `has_more`/`prev_cursor` then say whether there is a page before it and what
// to ask for it by, which GET /api/chat/messages answers. An ?after read
// leaves both out: it is about what arrived since the last read and says
// nothing about the far past, so a reader must not take its silence there for
// "the conversation starts here".
//
// Before the store is read, the session's own turns — a scheduled loop's
// report, say — are brought into it (Engine.CatchUp), so a re-read shows what
// the session did since and not only replies to sends (PRD-1 AC1, 2026-12-03
// 개정). That step is bounded by catchUpBudget and its failure is not this
// read's: the history is answered either way.
func GetChat(store *chat.Store, engine *chat.Engine, presence *chat.Presence) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		u, ok := auth.FromContext(r.Context())
		if !ok {
			http.Error(w, "no user in context", http.StatusInternalServerError)
			return
		}
		presence.Touch(u.ID)
		// The 24-hour ceiling on a transfer copy (chat.AttachmentRetention) is
		// held by sweeping on upload and here. The poll is what makes it hold
		// for somebody who attached a photo once and never came back: an upload
		// may not happen again for days, and this runs about once a second
		// while the screen is open.
		if attachments := engine.Attachments(); attachments != nil {
			_ = attachments.Prune(r.Context())
		}
		after, ok := chatIDParam(r, "after")
		if !ok {
			http.Error(w, "after must be a non-negative message id", http.StatusBadRequest)
			return
		}
		limit, ok := chatLimitParam(r)
		if !ok {
			http.Error(w, chatLimitError, http.StatusBadRequest)
			return
		}
		// After the arguments are checked, so a malformed ?limit answers 400
		// without spending the catch-up budget first.
		catchUpCtx, cancel := context.WithTimeout(r.Context(), catchUpBudget)
		engine.CatchUp(catchUpCtx, u.ID)
		cancel()
		conv, err := store.Conversation(r.Context(), u.ID)
		if err != nil {
			http.Error(w, "get failed", http.StatusInternalServerError)
			return
		}
		var page chat.MessagePage
		if after > 0 {
			page.Messages, err = store.MessagesAfter(r.Context(), u.ID, conv.ID, after, limit)
		} else {
			page, err = store.LatestMessages(r.Context(), u.ID, conv.ID, limit)
		}
		if err != nil {
			http.Error(w, "get failed", http.StatusInternalServerError)
			return
		}
		queued, err := store.GetQueued(r.Context(), u.ID, conv.ID)
		if err != nil {
			http.Error(w, "get failed", http.StatusInternalServerError)
			return
		}
		// A restart kills the turn that would have sent a waiting message, so
		// this poll is what gets it moving again (PRD-1 AC1 2026-11-09 개정).
		if queued != nil {
			engine.ResumeQueued(r.Context(), u.ID, conv.ID)
		}
		engine.ResumeInvestigations(r.Context(), u.ID)
		topics, err := store.TopicStatus(r.Context(), u.ID)
		if err != nil {
			http.Error(w, "get failed", http.StatusInternalServerError)
			return
		}
		view := map[string]any{
			"topics":       topics,
			"conversation": conv,
			"messages":     page.Messages,
			"pending":      engine.Pending(u.ID),
			"queued":       queued,
		}
		if page.HasMore {
			view["has_more"] = true
			view["prev_cursor"] = page.PrevCursor
		}
		writeJSONWithETag(w, r, view)
	}
}

// GetChatMessages handles GET /api/chat/messages?before=<id>: the page of the
// current conversation right before <id>, oldest first, ?limit=<n> long
// (PRD-1 AC1, 2026-11-28 개정).
//
// Apart from GET /api/chat on purpose. That route is the conversation as it
// stands — its newest page, the reply being written, the message waiting — and
// reading it is itself the signal that the user is looking (AC8). This one is
// the past, fetched because somebody scrolled back to it. Keeping them apart
// means a page of the past carries no pending/queued to overwrite what the
// screen is showing, cannot nudge the waiting message the way a poll does, and
// a read of it is not mistaken for presence. It does not catch the session's
// own turns up either (Engine.CatchUp, which GET /api/chat does): catching up
// only ever appends messages newer than everything stored, and a page bounded
// by `before=<id>` cannot contain one — the work would change nothing.
//
// ?around=<id> is the page with that message in it, 404 when it is gone, and
// ?after=<id> the one right after it; both say `has_newer`. They are for going
// back to where a reading was left without reading everything in between.
//
// The conversation is the caller's own, so no reader can name someone else's.
func GetChatMessages(store *chat.Store) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		u, ok := auth.FromContext(r.Context())
		if !ok {
			http.Error(w, "no user in context", http.StatusInternalServerError)
			return
		}
		at, ok := chatPageParam(r)
		if !ok || at == (chatPageAt{}) {
			http.Error(w, chatPageError, http.StatusBadRequest)
			return
		}
		limit, ok := chatLimitParam(r)
		if !ok {
			http.Error(w, chatLimitError, http.StatusBadRequest)
			return
		}
		conv, err := store.Conversation(r.Context(), u.ID)
		if err != nil {
			http.Error(w, "get failed", http.StatusInternalServerError)
			return
		}
		page, err := at.read(r.Context(), store, u.ID, conv.ID, 0, limit)
		if errors.Is(err, chat.ErrNotFound) {
			http.Error(w, "message not found", http.StatusNotFound)
			return
		}
		if err != nil {
			http.Error(w, "get failed", http.StatusInternalServerError)
			return
		}
		writeJSON(w, http.StatusOK, page)
	}
}

const chatPageError = "name one of before, after and around, a message id"

// chatPageAt is where a page of the past is: before or after a message, or
// around one a reading was left at, which has to be there still.
type chatPageAt struct{ before, after, around int64 }

func chatPageParam(r *http.Request) (at chatPageAt, ok bool) {
	named := 0
	for name, id := range map[string]*int64{"before": &at.before, "after": &at.after, "around": &at.around} {
		if *id, ok = chatIDParam(r, name); !ok {
			return at, false
		}
		if *id > 0 {
			named++
		}
	}
	return at, named <= 1
}

func (at chatPageAt) read(ctx context.Context, store *chat.Store, userID, sessionID, topicID int64, limit int) (chat.MessagePage, error) {
	switch {
	case at.around > 0:
		return store.MessagesAround(ctx, userID, sessionID, topicID, at.around, limit)
	case at.after > 0:
		return store.MessagesFollowing(ctx, userID, sessionID, topicID, at.after, limit)
	case topicID > 0:
		return store.TopicMessages(ctx, userID, topicID, at.before, limit)
	default:
		return store.MessagesBefore(ctx, userID, sessionID, at.before, limit)
	}
}

func chatIDParam(r *http.Request, name string) (int64, bool) {
	raw := r.URL.Query().Get(name)
	if raw == "" {
		return 0, true
	}
	n, err := strconv.ParseInt(raw, 10, 64)
	if err != nil || n < 0 {
		return 0, false
	}
	return n, true
}

const chatLimitError = "limit must be a number from 1 to 200"

// chatLimitParam reads the page size a read asks for. Absent is not an error
// and not "everything": the store's own page is what an unnamed size gets.
func chatLimitParam(r *http.Request) (int, bool) {
	raw := strings.TrimSpace(r.URL.Query().Get("limit"))
	if raw == "" {
		return 0, true
	}
	n, err := strconv.Atoi(raw)
	if err != nil || n < 1 || n > chat.MessagePageLimitMax {
		return 0, false
	}
	return n, true
}

// writeJSONWithETag tags the body with a hash of itself, so the tag changes
// exactly when the response would, and answers a matching If-None-Match with
// an empty 304. no-cache keeps clients from reusing a stored copy without
// asking — the conversation can change on every poll.
func writeJSONWithETag(w http.ResponseWriter, r *http.Request, v any) {
	body, err := json.Marshal(v)
	if err != nil {
		http.Error(w, "encode failed", http.StatusInternalServerError)
		return
	}
	sum := sha256.Sum256(body)
	etag := `"` + hex.EncodeToString(sum[:16]) + `"`
	w.Header().Set("ETag", etag)
	w.Header().Set("Cache-Control", "private, no-cache")
	if etagMatches(r.Header.Get("If-None-Match"), etag) {
		w.WriteHeader(http.StatusNotModified)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write(append(body, '\n'))
}

func etagMatches(header, etag string) bool {
	for _, candidate := range strings.Split(header, ",") {
		candidate = strings.TrimPrefix(strings.TrimSpace(candidate), "W/")
		if candidate == etag || candidate == "*" {
			return true
		}
	}
	return false
}

type chatMessagePayload struct {
	Content string `json:"content"`
	// AttachmentIDs are photos already uploaded to POST /api/chat/attachments
	// that this message carries. Raw so an app that predates attachments, which
	// sends no such field, is told apart from one that sends an empty list.
	AttachmentIDs json.RawMessage `json:"attachment_ids"`
	// TopicID is the active topic this message belongs to. Absent, as from an
	// app that predates topics, is a general message.
	TopicID int64 `json:"topic_id"`
	// ClientKey is the app's own name for this send, the same on every try of
	// it. Absent, as from an app that predates it, every request is a new send.
	ClientKey string `json:"client_key"`
}

// sendKeyPattern keeps a key to what an app generates, so nothing a person
// wrote ends up in one.
var sendKeyPattern = regexp.MustCompile(`^[A-Za-z0-9_-]{1,128}$`)

// SendChatMessage handles POST /api/chat/messages. It stores the message and
// hands it to the user's codex session at once, or — if a reply is already
// in progress — holds it to send right after (PRD-1 AC1, 2026-11-09 개정),
// answering 202 either way; the reply arrives through GET /api/chat. The
// first message of a codex session asks for a ChatGPT sign-in, and that
// request is the reply.
//
// With a client_key the answer also has "send": the key, the state the send is
// in and whether an earlier request made it. Repeating the request then never
// sends twice; the same key with other content is a 409 client_key_reused.
func SendChatMessage(store *chat.Store, engine *chat.Engine) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		u, ok := auth.FromContext(r.Context())
		if !ok {
			http.Error(w, "no user in context", http.StatusInternalServerError)
			return
		}
		var body chatMessagePayload
		r.Body = http.MaxBytesReader(w, r.Body, 2*maxChatMessageBytes)
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			http.Error(w, "invalid body", http.StatusBadRequest)
			return
		}
		content := strings.TrimSpace(body.Content)
		ids, idErr := decodeAttachmentIDs(body.AttachmentIDs)
		if idErr != nil {
			http.Error(w, "invalid attachment ids", http.StatusBadRequest)
			return
		}
		// A message may be photos with no words — the composer allows sending
		// an attachment on its own — so empty text is only an error when there
		// is nothing attached either.
		if content == "" && len(ids) == 0 {
			http.Error(w, "content is required", http.StatusBadRequest)
			return
		}
		if len(content) > maxChatMessageBytes {
			http.Error(w, "content too long", http.StatusRequestEntityTooLarge)
			return
		}
		if !validClientKey(w, body.ClientKey) {
			return
		}
		var filesErr error
		out, err := engine.SendOnce(r.Context(), u.ID,
			chat.SendInput{Key: body.ClientKey, TopicID: body.TopicID, Content: content, AttachmentIDs: ids},
			func() (files []chat.Attachment, err error) {
				files, filesErr = resolveSendAttachments(r.Context(), store, engine, u.ID, ids)
				return files, filesErr
			})
		if filesErr != nil {
			writeAttachmentError(w, filesErr)
			return
		}
		if err != nil {
			writeChatError(w, err)
			return
		}
		view := map[string]any{}
		if out.Message != nil {
			view["message"] = out.Message
		}
		if out.Queued != nil {
			view["queued"] = out.Queued
		}
		if body.ClientKey != "" {
			view["send"] = map[string]any{"client_key": body.ClientKey, "state": out.State, "replayed": out.Replayed}
		}
		writeJSON(w, http.StatusAccepted, view)
	}
}

// CancelQueuedChatMessage handles DELETE /api/chat/queue?id=<id>: drops the
// message held for after the reply in progress, if that message is still the
// one waiting. The id is required so a cancel that arrives just after its
// message went out answers 404 instead of dropping the next one.
func CancelQueuedChatMessage(engine *chat.Engine) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		u, ok := auth.FromContext(r.Context())
		if !ok {
			http.Error(w, "no user in context", http.StatusInternalServerError)
			return
		}
		id := strings.TrimSpace(r.URL.Query().Get("id"))
		if id == "" {
			http.Error(w, "id is required", http.StatusBadRequest)
			return
		}
		if err := engine.CancelQueued(r.Context(), u.ID, id); err != nil {
			writeChatError(w, err)
			return
		}
		w.WriteHeader(http.StatusNoContent)
	}
}

// RefreshChatPlugins handles POST /api/chat/refresh-plugins: the codex
// session fetches its plugin skills again without losing the conversation.
func RefreshChatPlugins(engine *chat.Engine) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		u, ok := auth.FromContext(r.Context())
		if !ok {
			http.Error(w, "no user in context", http.StatusInternalServerError)
			return
		}
		result, err := engine.RefreshPlugins(r.Context(), u.ID)
		if err != nil {
			writeChatError(w, err)
			return
		}
		writeJSON(w, http.StatusOK, result)
	}
}

// chatArchivePayload names the session the person confirmed. There is no user
// field: the server derives whose conversation it is from the signed in user,
// and the session from that conversation's own row.
type chatArchivePayload struct {
	SessionID string `json:"session_id"`
}

// ArchiveChatSession handles POST /api/chat/archive: hands back the
// environment of the codex session answering the caller's own conversation and
// has the platform keep its work (PRD-1 AC15).
//
// The chat history is not touched — it is this server's, not the session's —
// and the conversation keeps pointing at the same session, so the next message
// restores it and carries on. The body names the session so an archive cannot
// land on one that took over between the confirmation and the tap; that
// refusal is its own code, told apart from the others the app explains
// differently: no session yet, a reply in progress, a message already waiting,
// a session already gone, and archiving turned off on the platform — which is
// not a failure and loses nothing.
func ArchiveChatSession(engine *chat.Engine) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		u, ok := auth.FromContext(r.Context())
		if !ok {
			http.Error(w, "no user in context", http.StatusInternalServerError)
			return
		}
		var body chatArchivePayload
		if err := json.NewDecoder(io.LimitReader(r.Body, chatArchiveBodyLimit)).Decode(&body); err != nil {
			writeJSON(w, http.StatusBadRequest, map[string]string{
				"error": "body must be {session_id}", "code": "chat_archive_session_unnamed",
			})
			return
		}
		result, err := engine.ArchiveSession(r.Context(), u.ID, body.SessionID)
		if err != nil {
			writeChatArchiveError(w, err)
			return
		}
		writeJSON(w, http.StatusOK, result)
	}
}

func writeChatArchiveError(w http.ResponseWriter, err error) {
	switch {
	case errors.Is(err, chat.ErrArchiveSessionUnnamed):
		writeJSON(w, http.StatusBadRequest, map[string]string{
			"error": err.Error(), "code": "chat_archive_session_unnamed",
		})
	case errors.Is(err, chat.ErrNoConversation):
		writeJSON(w, http.StatusConflict, map[string]string{
			"error": "send a message first", "code": "chat_archive_no_session",
		})
	case errors.Is(err, chat.ErrArchiveSessionChanged):
		writeJSON(w, http.StatusConflict, map[string]string{
			"error": err.Error(), "code": "chat_archive_session_changed",
		})
	case errors.Is(err, chat.ErrArchiveQueued):
		writeJSON(w, http.StatusConflict, map[string]string{
			"error": err.Error(), "code": "chat_archive_queued",
		})
	case errors.Is(err, chat.ErrBusy):
		writeJSON(w, http.StatusConflict, map[string]string{
			"error": err.Error(), "code": "chat_archive_busy",
		})
	case errors.Is(err, chat.ErrArchiveSessionGone):
		writeJSON(w, http.StatusNotFound, map[string]string{
			"error": err.Error(), "code": "chat_archive_session_gone",
		})
	case errors.Is(err, chat.ErrArchiveDisabled):
		// Its own 503 code, so the app reads it as "this environment does not
		// archive" and not as the platform being out of login slots.
		writeJSON(w, http.StatusServiceUnavailable, map[string]string{
			"error": err.Error(), "code": "chat_archive_disabled",
		})
	default:
		writeChatError(w, err)
	}
}

func writeChatError(w http.ResponseWriter, err error) {
	var platformErr *chat.PlatformError
	switch {
	case writeTopicError(w, err):
	case errors.Is(err, chat.ErrQueueFull):
		writeJSON(w, http.StatusConflict, map[string]string{"error": "a message is already queued", "code": "queue_full"})
	case errors.Is(err, chat.ErrNoQueuedMessage):
		writeJSON(w, http.StatusNotFound, map[string]string{"error": "no message queued"})
	case errors.Is(err, chat.ErrBusy):
		writeJSON(w, http.StatusConflict, map[string]string{"error": "a reply is still in progress"})
	case errors.Is(err, chat.ErrNoConversation):
		writeJSON(w, http.StatusConflict, map[string]string{"error": "send a message first"})
	case errors.As(err, &platformErr) && (platformErr.Status == http.StatusUnauthorized || platformErr.Status == http.StatusForbidden):
		// The platform refused the chat tab's tenant; that is not the app user's credential.
		writeJSON(w, http.StatusBadGateway, map[string]string{"error": "session platform refused the chat tenant"})
	case errors.As(err, &platformErr) && platformErr.AuthPoolExhausted:
		writeAuthPoolExhausted(w)
	case errors.As(err, &platformErr):
		writeSessionError(w, platformErr.Status)
	default:
		writeUnreachable(w)
	}
}
