package handlers

import (
	"encoding/json"
	"errors"
	"net/http"
	"strconv"
	"strings"

	"github.com/go-chi/chi/v5"

	"github.com/dlddu/pocket-aide/backend/internal/auth"
	"github.com/dlddu/pocket-aide/backend/internal/chat"
)

const maxTopicKeyBytes = 128

// topicRoute runs fn for the signed in user and the topic the path names.
func topicRoute(fn func(w http.ResponseWriter, r *http.Request, userID, topicID int64)) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		u, ok := auth.FromContext(r.Context())
		if !ok {
			http.Error(w, "no user in context", http.StatusInternalServerError)
			return
		}
		id, err := strconv.ParseInt(chi.URLParam(r, "topicID"), 10, 64)
		if err != nil || id <= 0 {
			http.Error(w, "invalid topic id", http.StatusBadRequest)
			return
		}
		fn(w, r, u.ID, id)
	}
}

func decodeTopicBody(w http.ResponseWriter, r *http.Request, into any) bool {
	r.Body = http.MaxBytesReader(w, r.Body, 2*maxChatMessageBytes)
	if err := json.NewDecoder(r.Body).Decode(into); err != nil {
		http.Error(w, "invalid body", http.StatusBadRequest)
		return false
	}
	return true
}

// writeTopicError answers an error of the topic queue and reports whether err
// was one. Each refusal has its own code: the app says something different for
// a list that moved on than for a topic that is gone.
func writeTopicError(w http.ResponseWriter, err error) bool {
	status, code := http.StatusConflict, ""
	switch {
	case errors.Is(err, chat.ErrTopicNotFound):
		status, code = http.StatusNotFound, "topic_not_found"
	case errors.Is(err, chat.ErrTopicEmpty):
		status, code = http.StatusBadRequest, "topic_empty"
	case errors.Is(err, chat.ErrTopicNotActive):
		code = "topic_not_active"
	case errors.Is(err, chat.ErrTopicActiveChanged):
		code = "topic_active_changed"
	case errors.Is(err, chat.ErrTopicResolution):
		code = "topic_resolution_required"
	case errors.Is(err, chat.ErrTopicOrderChanged):
		code = "topic_order_changed"
	case errors.Is(err, chat.ErrTopicState):
		code = "topic_state"
	case errors.Is(err, chat.ErrInvestigationActive):
		code = "topic_investigation_active"
	default:
		return false
	}
	writeJSON(w, status, map[string]string{"error": err.Error(), "code": code})
	return true
}

func answerTopic(w http.ResponseWriter, status int, topic chat.Topic, err error) {
	switch {
	case err == nil:
		writeJSON(w, status, topic)
	case !writeTopicError(w, err):
		http.Error(w, "topic request failed", http.StatusInternalServerError)
	}
}

// GetChatTopics handles GET /api/chat/topics: every topic of the caller, and
// with ?q= the ones whose title, notes or summary contain it.
func GetChatTopics(store *chat.Store) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		u, ok := auth.FromContext(r.Context())
		if !ok {
			http.Error(w, "no user in context", http.StatusInternalServerError)
			return
		}
		topics, err := store.Topics(r.Context(), u.ID, r.URL.Query().Get("q"))
		if err != nil {
			http.Error(w, "list failed", http.StatusInternalServerError)
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{"topics": topics})
	}
}

type topicPayload struct {
	Title         string          `json:"title"`
	Note          string          `json:"note"`
	AttachmentIDs json.RawMessage `json:"attachment_ids"`
	Front         bool            `json:"front"`
	Investigate   bool            `json:"investigate"`
	ClientKey     string          `json:"client_key"`
}

// PostChatTopic handles POST /api/chat/topics. It answers as soon as the topic
// is stored; an investigation asked for with it starts on its own.
func PostChatTopic(store *chat.Store, engine *chat.Engine) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		u, ok := auth.FromContext(r.Context())
		if !ok {
			http.Error(w, "no user in context", http.StatusInternalServerError)
			return
		}
		var body topicPayload
		if !decodeTopicBody(w, r, &body) {
			return
		}
		ids, err := decodeAttachmentIDs(body.AttachmentIDs)
		if err != nil || len(body.ClientKey) > maxTopicKeyBytes {
			http.Error(w, "invalid body", http.StatusBadRequest)
			return
		}
		if len(body.Note) > maxChatMessageBytes {
			http.Error(w, "note too long", http.StatusRequestEntityTooLarge)
			return
		}
		files, err := resolveSendAttachments(r.Context(), store, engine, u.ID, ids)
		if err != nil {
			writeAttachmentError(w, err)
			return
		}
		conv, err := store.Conversation(r.Context(), u.ID)
		if err != nil {
			http.Error(w, "topic request failed", http.StatusInternalServerError)
			return
		}
		topic, err := store.CreateTopic(r.Context(), u.ID, conv.ID, chat.NewTopic{
			Title: body.Title, Note: body.Note, Attachments: files,
			Front: body.Front, Investigate: body.Investigate, ClientKey: body.ClientKey,
		})
		if err == nil && body.Investigate {
			engine.ResumeInvestigations(r.Context(), u.ID)
		}
		answerTopic(w, http.StatusCreated, topic, err)
	}
}

func GetChatTopic(store *chat.Store) http.HandlerFunc {
	return topicRoute(func(w http.ResponseWriter, r *http.Request, userID, topicID int64) {
		topic, err := store.Topic(r.Context(), userID, topicID)
		answerTopic(w, http.StatusOK, topic, err)
	})
}

// PatchChatTopic handles PATCH /api/chat/topics/{topicID}: one of a new title,
// a state other than active, or dismissing the session's suggestion to finish.
func PatchChatTopic(store *chat.Store) http.HandlerFunc {
	return topicRoute(func(w http.ResponseWriter, r *http.Request, userID, topicID int64) {
		var body struct {
			Title           *string `json:"title"`
			State           *string `json:"state"`
			DismissProposal bool    `json:"dismiss_proposal"`
		}
		if !decodeTopicBody(w, r, &body) {
			return
		}
		var topic chat.Topic
		var err error
		switch {
		case body.Title != nil && body.State == nil && !body.DismissProposal:
			topic, err = store.RenameTopic(r.Context(), userID, topicID, *body.Title)
		case body.State != nil && body.Title == nil && !body.DismissProposal:
			topic, err = store.SetTopicState(r.Context(), userID, topicID, *body.State)
		case body.DismissProposal && body.Title == nil && body.State == nil:
			topic, err = store.DismissTopicProposal(r.Context(), userID, topicID)
		default:
			http.Error(w, "name exactly one change", http.StatusBadRequest)
			return
		}
		answerTopic(w, http.StatusOK, topic, err)
	})
}

func GetChatTopicMessages(store *chat.Store) http.HandlerFunc {
	return topicRoute(func(w http.ResponseWriter, r *http.Request, userID, topicID int64) {
		before, ok := chatIDParam(r, "before")
		if !ok {
			http.Error(w, "before must be a message id", http.StatusBadRequest)
			return
		}
		limit, ok := chatLimitParam(r)
		if !ok {
			http.Error(w, chatLimitError, http.StatusBadRequest)
			return
		}
		page, err := store.TopicMessages(r.Context(), userID, topicID, before, limit)
		if err != nil {
			if !writeTopicError(w, err) {
				http.Error(w, "get failed", http.StatusInternalServerError)
			}
			return
		}
		writeJSON(w, http.StatusOK, page)
	})
}

func PostChatTopicNote(store *chat.Store, engine *chat.Engine) http.HandlerFunc {
	return topicRoute(func(w http.ResponseWriter, r *http.Request, userID, topicID int64) {
		var body struct {
			Content       string          `json:"content"`
			AttachmentIDs json.RawMessage `json:"attachment_ids"`
			ClientKey     string          `json:"client_key"`
		}
		if !decodeTopicBody(w, r, &body) {
			return
		}
		ids, err := decodeAttachmentIDs(body.AttachmentIDs)
		if err != nil || len(body.ClientKey) > maxTopicKeyBytes {
			http.Error(w, "invalid body", http.StatusBadRequest)
			return
		}
		if len(body.Content) > maxChatMessageBytes {
			http.Error(w, "note too long", http.StatusRequestEntityTooLarge)
			return
		}
		files, err := resolveSendAttachments(r.Context(), store, engine, userID, ids)
		if err != nil {
			writeAttachmentError(w, err)
			return
		}
		topic, err := store.AddTopicNote(r.Context(), userID, topicID, body.Content, body.ClientKey, files)
		answerTopic(w, http.StatusCreated, topic, err)
	})
}

// ActivateChatTopic handles POST /api/chat/topics/{topicID}/activate. The body
// carries the active topic the person saw and what they chose for it.
func ActivateChatTopic(store *chat.Store) http.HandlerFunc {
	return topicRoute(func(w http.ResponseWriter, r *http.Request, userID, topicID int64) {
		var body struct {
			ExpectedActiveID int64  `json:"expected_active_id"`
			Resolution       string `json:"resolution"`
		}
		if !decodeTopicBody(w, r, &body) {
			return
		}
		topic, err := store.ActivateTopic(r.Context(), userID, topicID, body.ExpectedActiveID, body.Resolution)
		answerTopic(w, http.StatusOK, topic, err)
	})
}

func InvestigateChatTopic(engine *chat.Engine) http.HandlerFunc {
	return topicRoute(func(w http.ResponseWriter, r *http.Request, userID, topicID int64) {
		var body struct {
			Question string `json:"question"`
		}
		if !decodeTopicBody(w, r, &body) {
			return
		}
		topic, err := engine.Investigate(r.Context(), userID, topicID, body.Question)
		answerTopic(w, http.StatusAccepted, topic, err)
	})
}

func PutChatTopicOrder(store *chat.Store) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		u, ok := auth.FromContext(r.Context())
		if !ok {
			http.Error(w, "no user in context", http.StatusInternalServerError)
			return
		}
		var body struct {
			IDs []int64 `json:"ids"`
		}
		if !decodeTopicBody(w, r, &body) {
			return
		}
		if err := store.ReorderTopics(r.Context(), u.ID, body.IDs); err != nil {
			if !writeTopicError(w, err) {
				http.Error(w, "reorder failed", http.StatusInternalServerError)
			}
			return
		}
		w.WriteHeader(http.StatusNoContent)
	}
}

func PutChatTopicTask(engine *chat.Engine) http.HandlerFunc {
	return topicRoute(func(w http.ResponseWriter, r *http.Request, userID, topicID int64) {
		topic, err := engine.LinkTask(r.Context(), userID, topicID, strings.TrimSpace(chi.URLParam(r, "taskID")))
		switch {
		case errors.Is(err, chat.ErrTaskNotFound):
			writeJSON(w, http.StatusNotFound, map[string]string{"error": "no such task", "code": "task_not_found"})
		case errors.Is(err, chat.ErrTasksUnavailable), errors.Is(err, chat.ErrTasksUnsupported):
			writeJSON(w, http.StatusConflict, map[string]string{"error": err.Error(), "code": "tasks_unavailable"})
		case err != nil:
			writeChatError(w, err)
		default:
			writeJSON(w, http.StatusOK, topic)
		}
	})
}

func DeleteChatTopicTask(store *chat.Store) http.HandlerFunc {
	return topicRoute(func(w http.ResponseWriter, r *http.Request, userID, topicID int64) {
		if err := store.UnlinkTopicTask(r.Context(), userID, topicID, strings.TrimSpace(chi.URLParam(r, "taskID"))); err != nil {
			answerTopic(w, 0, chat.Topic{}, err)
			return
		}
		topic, err := store.Topic(r.Context(), userID, topicID)
		answerTopic(w, http.StatusOK, topic, err)
	})
}
