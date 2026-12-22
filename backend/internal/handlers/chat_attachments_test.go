package handlers_test

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"testing"
	"time"

	"github.com/dlddu/pocket-aide/backend/internal/chat"
	"github.com/dlddu/pocket-aide/backend/internal/db"
	"github.com/dlddu/pocket-aide/backend/internal/handlers"
	"github.com/dlddu/pocket-aide/backend/internal/sessions"
	"github.com/go-chi/chi/v5"
)

// Synthetic photos only — a real signature plus filler. No user file and no
// attachment content reaches an assertion message or a log.
func photoPNG(size int) []byte {
	out := []byte{0x89, 'P', 'N', 'G', 0x0D, 0x0A, 0x1A, 0x0A}
	return append(out, bytes.Repeat([]byte{'p'}, size-len(out))...)
}

func photoJPEG(size int) []byte {
	out := []byte{0xFF, 0xD8, 0xFF}
	return append(out, bytes.Repeat([]byte{'j'}, size-len(out))...)
}

func hashOf(b []byte) string {
	sum := sha256.Sum256(b)
	return hex.EncodeToString(sum[:])
}

// newAttachmentRouter is the chat router with the attachment routes wired the
// way main.go wires them.
func newAttachmentRouter(t *testing.T) (http.Handler, *chatPlatform, *chat.Engine) {
	t.Helper()
	path := filepath.Join(t.TempDir(), "chat.db")
	conn, err := db.Open(path)
	if err != nil {
		t.Fatalf("db open: %v", err)
	}
	t.Cleanup(func() { _ = conn.Close() })
	if _, err := conn.Exec(`INSERT INTO users (id, oidc_sub) VALUES (1, 'u1'), (2, 'u2')`); err != nil {
		t.Fatalf("seed users: %v", err)
	}
	platform := &chatPlatform{
		transcript: map[string]string{}, work: `{"tasks":[],"next_cursor":""}`,
		running: map[string]bool{},
	}
	srv := httptest.NewServer(platform)
	t.Cleanup(srv.Close)
	store := chat.New(conn)
	engine := chat.NewEngine(store, sessions.NewClient(srv.URL), nil).
		WithPoll(5 * time.Millisecond).
		WithAttachments(chat.NewAttachments(conn, path))
	t.Cleanup(engine.Wait)
	r := chi.NewRouter()
	r.Get("/api/chat", handlers.GetChat(store, engine, chat.NewPresence()))
	r.Post("/api/chat/messages", handlers.SendChatMessage(store, engine))
	r.Post("/api/chat/attachments", handlers.PostChatAttachment(store, engine))
	r.Delete("/api/chat/attachments/{id}", handlers.DeleteChatAttachment(store, engine))
	return r, platform, engine
}

// upload posts one photo's raw bytes, as the apps do.
func upload(t *testing.T, router http.Handler, name string, body []byte, userID int64) *httptest.ResponseRecorder {
	t.Helper()
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, authedRequest(http.MethodPost, "/api/chat/attachments?filename="+name, body, userID))
	return rec
}

func uploadedID(t *testing.T, rec *httptest.ResponseRecorder) string {
	t.Helper()
	var out struct {
		Attachment chat.Attachment `json:"attachment"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &out); err != nil {
		t.Fatalf("decode upload answer: %v", err)
	}
	return out.Attachment.ID
}

func TestUploadAnswersMetadataOnly(t *testing.T) {
	router, _, _ := newAttachmentRouter(t)
	photo := photoPNG(2048)

	rec := upload(t, router, "receipt.png", photo, 1)
	if rec.Code != http.StatusCreated {
		t.Fatalf("status = %d, want 201 (%s)", rec.Code, rec.Body.String())
	}
	var out struct {
		Attachment map[string]any `json:"attachment"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &out); err != nil {
		t.Fatalf("decode: %v", err)
	}
	// Only the fields a composer chip needs; nothing of the content.
	for key := range out.Attachment {
		switch key {
		case "id", "filename", "kind", "bytes", "sha256", "created_at":
		default:
			t.Fatalf("upload answer carries an unexpected field %q", key)
		}
	}
	if out.Attachment["sha256"] != hashOf(photo) {
		t.Fatal("the answer's hash is not the hash of the bytes that were sent")
	}
	if out.Attachment["kind"] != "png" {
		t.Fatalf("kind = %v, want png", out.Attachment["kind"])
	}
}

func TestUploadRefusalsCarryAReason(t *testing.T) {
	router, _, _ := newAttachmentRouter(t)
	for name, tc := range map[string]struct {
		body []byte
		want int
	}{
		// A PDF is a supported document now, so it goes through; what stays
		// refused is what is neither a photo nor a readable document.
		"pdf":           {[]byte("%PDF-1.7\n1 0 obj\nstream\nBT (A LONG ENOUGH SENTENCE HERE) Tj ET\nendstream\n"), http.StatusCreated},
		"text document": {[]byte("계약서 초안 본문입니다. 충분히 긴 문장.\n"), http.StatusCreated},
		"heic":          {append([]byte{0, 0, 0, 0x18}, []byte("ftypheic")...), http.StatusUnsupportedMediaType},
		"zip":           {append([]byte("PK\x03\x04"), bytes.Repeat([]byte{0x00}, 64)...), http.StatusUnsupportedMediaType},
		"empty":         {nil, http.StatusBadRequest},
		"one over":      {photoPNG(chat.MaxAttachmentBytes + 1), http.StatusRequestEntityTooLarge},
		"at the cap":    {photoJPEG(chat.MaxAttachmentBytes), http.StatusCreated},
	} {
		t.Run(name, func(t *testing.T) {
			rec := upload(t, router, "f.bin", tc.body, 1)
			if rec.Code != tc.want {
				t.Fatalf("status = %d, want %d (%s)", rec.Code, tc.want, rec.Body.String())
			}
			if tc.want == http.StatusCreated {
				return
			}
			// A refusal says why, so the composer can show it rather than
			// reporting a success it did not have.
			var body map[string]string
			if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil || body["error"] == "" {
				t.Fatalf("refusal carries no reason: %s", rec.Body.String())
			}
		})
	}
}

// One person cannot name or remove another's photo. The platform sees one chat
// tenant for everybody, so this pairing is the backend's to enforce.
func TestAttachmentsAreScopedToTheirOwner(t *testing.T) {
	router, _, _ := newAttachmentRouter(t)
	mine := uploadedID(t, upload(t, router, "mine.png", photoPNG(512), 1))

	// User 2 cannot send a message naming user 1's photo.
	rec := chatDo(t, router, http.MethodPost, "/api/chat/messages",
		map[string]any{"content": "theirs", "attachment_ids": []string{mine}}, 2)
	if rec.Code != http.StatusNotFound {
		t.Fatalf("cross-user send status = %d, want 404 (%s)", rec.Code, rec.Body.String())
	}
	// Nor delete it.
	rec = chatDo(t, router, http.MethodDelete, "/api/chat/attachments/"+mine, nil, 2)
	if rec.Code != http.StatusNotFound {
		t.Fatalf("cross-user delete status = %d, want 404", rec.Code)
	}
	// The owner still can.
	rec = chatDo(t, router, http.MethodDelete, "/api/chat/attachments/"+mine, nil, 1)
	if rec.Code != http.StatusNoContent {
		t.Fatalf("owner delete status = %d, want 204 (%s)", rec.Code, rec.Body.String())
	}
	// And a removed photo cannot then be sent.
	rec = chatDo(t, router, http.MethodPost, "/api/chat/messages",
		map[string]any{"content": "gone", "attachment_ids": []string{mine}}, 1)
	if rec.Code != http.StatusNotFound {
		t.Fatalf("send after remove status = %d, want 404", rec.Code)
	}
}

// Photos with no words is a message; nothing at all is not.
func TestSendAcceptsAttachmentOnlyAndRejectsEmpty(t *testing.T) {
	router, _, engine := newAttachmentRouter(t)
	id := uploadedID(t, upload(t, router, "p.png", photoPNG(512), 1))

	rec := chatDo(t, router, http.MethodPost, "/api/chat/messages",
		map[string]any{"content": "", "attachment_ids": []string{id}}, 1)
	if rec.Code != http.StatusAccepted {
		t.Fatalf("attachment-only status = %d, want 202 (%s)", rec.Code, rec.Body.String())
	}
	engine.Wait()

	rec = chatDo(t, router, http.MethodPost, "/api/chat/messages", map[string]any{"content": ""}, 1)
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("empty message status = %d, want 400", rec.Code)
	}
}

// Regression: a send with no attachment_ids key at all is the path an app that
// predates attachments takes, and it must behave exactly as before.
func TestSendWithoutAttachmentsIsUnchanged(t *testing.T) {
	router, _, engine := newAttachmentRouter(t)
	rec := chatDo(t, router, http.MethodPost, "/api/chat/messages", map[string]any{"content": "plain"}, 1)
	if rec.Code != http.StatusAccepted {
		t.Fatalf("status = %d, want 202 (%s)", rec.Code, rec.Body.String())
	}
	engine.Wait()
	var out struct {
		Message *chat.Message `json:"message"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &out); err != nil || out.Message == nil {
		t.Fatalf("a text-only send no longer answers with its message: %s", rec.Body.String())
	}
}

// The two halves of the contract, checked together: the bytes reached the
// platform, and the write that followed named that content's digest.
func TestSendUploadsThenNamesTheDigest(t *testing.T) {
	router, platform, engine := newAttachmentRouter(t)
	photo := photoPNG(3072)
	id := uploadedID(t, upload(t, router, "p.png", photo, 1))

	rec := chatDo(t, router, http.MethodPost, "/api/chat/messages",
		map[string]any{"content": "이 사진 뭐야?", "attachment_ids": []string{id}}, 1)
	if rec.Code != http.StatusAccepted {
		t.Fatalf("status = %d, want 202 (%s)", rec.Code, rec.Body.String())
	}
	engine.Wait()

	platform.mu.Lock()
	stored := platform.uploaded[hashOf(photo)]
	named := platform.writeAttachments
	platform.mu.Unlock()

	if stored == nil {
		t.Fatal("the platform never received the photo")
	}
	if len(stored) != len(photo) || hashOf(stored) != hashOf(photo) {
		t.Fatalf("platform stored %d bytes hashing %s, sent %d hashing %s",
			len(stored), hashOf(stored)[:12], len(photo), hashOf(photo)[:12])
	}
	last := named[len(named)-1]
	if len(last) != 1 || last[0] != hashOf(photo) {
		t.Fatalf("write named %v, want the uploaded photo's digest", last)
	}
}
