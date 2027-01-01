package handlers

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"strings"

	"github.com/dlddu/pocket-aide/backend/internal/auth"
	"github.com/dlddu/pocket-aide/backend/internal/chat"
)

// Photos for the next chat message (PRD-AI채팅 AC1).
//
// Two calls rather than one, and in this order: the app uploads each photo and
// gets an id back, then sends the message naming those ids. The message is what
// binds a photo to a turn, and it does not exist while the bytes are arriving —
// the same split session-platform AC-J5 makes on its own side.
//
// Nothing here reads a photo back out. The upload answers with a name, a size,
// a format and a digest; the only other thing that opens the file is the send,
// which streams it to the session's pod.

// maxAttachmentUploadBytes is one byte past the per-file ceiling, so the store
// can tell "exactly at the limit" from "over it" while this bounds the body.
const maxAttachmentUploadBytes = chat.MaxAttachmentBytes + 1

// PostChatAttachment handles POST /api/chat/attachments: one photo's bytes for
// this user's conversation.
//
// The body is the raw file and the name rides in a query parameter, rather than
// multipart: there is exactly one file per request, and a multipart envelope
// would only add a parser between the socket and the disk for no gain.
func PostChatAttachment(store *chat.Store, engine *chat.Engine) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		u, ok := auth.FromContext(r.Context())
		if !ok {
			http.Error(w, "no user in context", http.StatusInternalServerError)
			return
		}
		attachments := engine.Attachments()
		if attachments == nil {
			http.Error(w, "attachments are not configured", http.StatusNotImplemented)
			return
		}
		conv, err := store.Conversation(r.Context(), u.ID)
		if err != nil {
			http.Error(w, "get failed", http.StatusInternalServerError)
			return
		}
		r.Body = http.MaxBytesReader(w, r.Body, maxAttachmentUploadBytes)
		saved, err := attachments.Put(r.Context(), u.ID, conv.ID, r.URL.Query().Get("filename"), r.Body)
		if err != nil {
			writeAttachmentError(w, err)
			return
		}
		writeJSON(w, http.StatusCreated, map[string]any{"attachment": saved})
	}
}

// DeleteChatAttachment handles DELETE /api/chat/attachments/{id}: a photo the
// person took off the message before sending it. Scoped to this user's
// conversation, so one person cannot remove another's.
func DeleteChatAttachment(store *chat.Store, engine *chat.Engine) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		u, ok := auth.FromContext(r.Context())
		if !ok {
			http.Error(w, "no user in context", http.StatusInternalServerError)
			return
		}
		attachments := engine.Attachments()
		if attachments == nil {
			http.Error(w, "attachments are not configured", http.StatusNotImplemented)
			return
		}
		id := strings.TrimSpace(r.PathValue("id"))
		if id == "" {
			http.Error(w, "id is required", http.StatusBadRequest)
			return
		}
		conv, err := store.Conversation(r.Context(), u.ID)
		if err != nil {
			http.Error(w, "get failed", http.StatusInternalServerError)
			return
		}
		if err := attachments.Delete(r.Context(), u.ID, conv.ID, id); err != nil {
			writeAttachmentError(w, err)
			return
		}
		w.WriteHeader(http.StatusNoContent)
	}
}

// writeAttachmentError answers with the reason, so the composer can say which
// photo it was and why — "too large" and "not a photo" are different things a
// person fixes differently, and neither may read as a success.
func writeAttachmentError(w http.ResponseWriter, err error) {
	var (
		status  int
		message string
	)
	switch {
	case errors.Is(err, chat.ErrAttachmentUnsupported):
		status, message = http.StatusUnsupportedMediaType, "지원하지 않는 형식입니다. JPEG 또는 PNG 사진만 보낼 수 있어요."
	case errors.Is(err, chat.ErrAttachmentTooLarge):
		status, message = http.StatusRequestEntityTooLarge, "사진이 너무 큽니다."
	case errors.Is(err, chat.ErrAttachmentEmpty):
		status, message = http.StatusBadRequest, "빈 파일입니다."
	case errors.Is(err, chat.ErrAttachmentNotFound), errors.Is(err, chat.ErrNotFound):
		status, message = http.StatusNotFound, "첨부를 찾을 수 없습니다."
	case errors.Is(err, chat.ErrAttachmentsTooMany):
		status, message = http.StatusUnprocessableEntity, "한 메시지에 넣을 수 있는 사진 수를 넘었습니다."
	case errors.Is(err, chat.ErrAttachmentsTooLarge):
		status, message = http.StatusUnprocessableEntity, "사진 용량 합계가 너무 큽니다."
	default:
		status, message = http.StatusInternalServerError, "첨부를 저장하지 못했습니다."
	}
	body := map[string]any{"error": message}
	// Named, so the app can keep the rest of a draft and ask for these again.
	if gone := (chat.MissingAttachments)(nil); errors.As(err, &gone) {
		body["code"], body["attachment_ids"] = "attachments_gone", []string(gone)
	}
	writeJSON(w, status, body)
}

// decodeAttachmentIDs reads the ids a send named. A body that predates
// attachments has none, so an older app keeps working unchanged.
func decodeAttachmentIDs(raw json.RawMessage) ([]string, error) {
	if len(raw) == 0 || string(raw) == "null" {
		return nil, nil
	}
	var ids []string
	if err := json.Unmarshal(raw, &ids); err != nil {
		return nil, err
	}
	return ids, nil
}

// resolveSendAttachments turns the ids a send named into the photos to upload,
// scoped to this user's conversation.
//
// The scoping is the point: session-platform answers to one chat tenant for
// every user, so it cannot tell whose photo an id names. This lookup is what
// makes "the sending user's conversation and the receiving session agree" true
// — an id from another person or another conversation is simply not found.
func resolveSendAttachments(ctx context.Context, store *chat.Store, engine *chat.Engine, userID int64, ids []string) ([]chat.Attachment, error) {
	if len(ids) == 0 {
		return nil, nil
	}
	attachments := engine.Attachments()
	if attachments == nil {
		return nil, chat.ErrAttachmentNotFound
	}
	conv, err := store.Conversation(ctx, userID)
	if err != nil {
		return nil, err
	}
	return attachments.Resolve(ctx, userID, conv.ID, ids)
}
