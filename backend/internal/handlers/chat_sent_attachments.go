package handlers

import (
	"errors"
	"io"
	"log/slog"
	"mime"
	"net/http"
	"strconv"

	"github.com/dlddu/pocket-aide/backend/internal/auth"
	"github.com/dlddu/pocket-aide/backend/internal/chat"
	"github.com/go-chi/chi/v5"
)

// GetSentAttachmentContent handles
// GET /api/chat/messages/{id}/attachments/{position}/content: the bytes of one
// file a sent message carried, for as long as the transfer copy is kept
// (chat.AttachmentRetention). Reading does not extend that.
//
// The refusals carry a code because the apps say different things for them:
// 410 is final and must not offer a retry, 404 is also what another user's
// message answers, and a 5xx is worth trying again.
func GetSentAttachmentContent(store *chat.Store, engine *chat.Engine) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "private, no-store")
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
		messageID, idErr := strconv.ParseInt(chi.URLParam(r, "id"), 10, 64)
		position, posErr := strconv.Atoi(chi.URLParam(r, "position"))
		if idErr != nil || posErr != nil {
			http.Error(w, "message id and position must be numbers", http.StatusBadRequest)
			return
		}
		conv, err := store.Conversation(r.Context(), u.ID)
		if err != nil {
			writeOriginalError(w, err)
			return
		}
		att, sentAt, err := store.SentAttachment(r.Context(), u.ID, conv.ID, messageID, position)
		if err != nil {
			writeOriginalError(w, err)
			return
		}
		file, err := attachments.OpenOriginal(r.Context(), u.ID, conv.ID, att, sentAt)
		if err != nil {
			writeOriginalError(w, err)
			return
		}
		defer func() { _ = file.Close() }()

		h := w.Header()
		h.Set("Content-Type", originalContentType(att.Kind))
		h.Set("Content-Length", strconv.FormatInt(att.Bytes, 10))
		h.Set("Content-Disposition", mime.FormatMediaType("attachment", map[string]string{"filename": att.Filename}))
		// The bytes are whatever somebody uploaded, so a browser must neither
		// guess a type for them nor render them on this origin.
		h.Set("X-Content-Type-Options", "nosniff")
		w.WriteHeader(http.StatusOK)
		_, _ = io.Copy(w, file)
	}
}

func originalContentType(kind chat.AttachmentKind) string {
	switch kind {
	case chat.AttachmentJPEG:
		return "image/jpeg"
	case chat.AttachmentPNG:
		return "image/png"
	case chat.AttachmentPDF:
		return "application/pdf"
	case chat.AttachmentText:
		return "text/plain; charset=utf-8"
	default:
		return "application/octet-stream"
	}
}

func writeOriginalError(w http.ResponseWriter, err error) {
	status, code, message := http.StatusInternalServerError, "attachment_failed", "첨부를 읽지 못했습니다."
	switch {
	case errors.Is(err, chat.ErrOriginalExpired):
		status, code, message = http.StatusGone, "attachment_expired", "보관 기간이 지나 원본이 삭제되었습니다."
	case errors.Is(err, chat.ErrOriginalGone):
		status, code, message = http.StatusGone, "attachment_gone", "서버에 원본이 남아 있지 않습니다."
	case errors.Is(err, chat.ErrNotFound):
		status, code, message = http.StatusNotFound, "attachment_not_found", "첨부를 찾을 수 없습니다."
	default:
		slog.Error("chat: read a sent attachment", "err", err)
	}
	writeJSON(w, status, map[string]string{"error": message, "code": code})
}
