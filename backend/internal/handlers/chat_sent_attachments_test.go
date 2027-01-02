package handlers_test

import (
	"bytes"
	"encoding/json"
	"fmt"
	"image"
	"image/color"
	"image/png"
	"mime"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/dlddu/pocket-aide/backend/internal/chat"
	"github.com/dlddu/pocket-aide/backend/internal/db"
	"github.com/dlddu/pocket-aide/backend/internal/handlers"
	"github.com/dlddu/pocket-aide/backend/internal/sessions"
	"github.com/go-chi/chi/v5"
)

// Synthetic files only; failures print sizes and digests, never content.

type sentFixture struct {
	router      http.Handler
	platform    *chatPlatform
	engine      *chat.Engine
	attachments *chat.Attachments
	now         time.Time
	// reopen builds the routes again over the same volume, as a restart does.
	reopen func() http.Handler
}

func newSentFixture(t *testing.T) *sentFixture {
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
	f := &sentFixture{now: time.Now(), platform: &chatPlatform{
		transcript: map[string]string{}, work: `{"tasks":[],"next_cursor":""}`, running: map[string]bool{},
	}}
	srv := httptest.NewServer(f.platform)
	t.Cleanup(srv.Close)
	f.reopen = func() http.Handler {
		store := chat.New(conn)
		f.attachments = chat.NewAttachments(conn, path).WithClock(func() time.Time { return f.now })
		f.engine = chat.NewEngine(store, sessions.NewClient(srv.URL), nil).
			WithPoll(5 * time.Millisecond).WithAttachments(f.attachments)
		t.Cleanup(f.engine.Wait)
		r := chi.NewRouter()
		r.Get("/api/chat", handlers.GetChat(store, f.engine, chat.NewPresence()))
		r.Get("/api/chat/messages", handlers.GetChatMessages(store, f.engine))
		r.Get("/api/chat/messages/{id}/attachments/{position}/content", handlers.GetSentAttachmentContent(store, f.engine))
		r.Post("/api/chat/messages", handlers.SendChatMessage(store, f.engine))
		r.Post("/api/chat/attachments", handlers.PostChatAttachment(store, f.engine))
		return r
	}
	f.router = f.reopen()
	return f
}

func (f *sentFixture) do(method, path string, body []byte, userID int64) *httptest.ResponseRecorder {
	rec := httptest.NewRecorder()
	f.router.ServeHTTP(rec, authedRequest(method, path, body, userID))
	return rec
}

// send uploads the files and sends one message carrying them.
func (f *sentFixture) send(t *testing.T, text string, files ...namedFile) chat.Message {
	t.Helper()
	ids := make([]string, 0, len(files))
	for _, file := range files {
		ids = append(ids, uploadedID(t, upload(t, f.router, file.name, file.body, 1)))
	}
	payload, _ := json.Marshal(map[string]any{"content": text, "attachment_ids": ids})
	rec := f.do(http.MethodPost, "/api/chat/messages", payload, 1)
	var out struct {
		Message *chat.Message `json:"message"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &out); err != nil || out.Message == nil {
		t.Fatalf("send = %d, want a sent message", rec.Code)
	}
	return *out.Message
}

func (f *sentFixture) latest(t *testing.T) []chat.Message {
	t.Helper()
	var page chat.MessagePage
	if err := json.Unmarshal(f.do(http.MethodGet, "/api/chat", nil, 1).Body.Bytes(), &page); err != nil {
		t.Fatal(err)
	}
	return page.Messages
}

type namedFile struct {
	name string
	body []byte
}

func contentPath(messageID int64, position int) string {
	return fmt.Sprintf("/api/chat/messages/%d/attachments/%d/content", messageID, position)
}

func drawnPNG(t *testing.T) []byte {
	t.Helper()
	img := image.NewRGBA(image.Rect(0, 0, 24, 16))
	for x := range 24 {
		for y := range 16 {
			img.Set(x, y, color.RGBA{R: uint8(x * 10), G: uint8(y * 15), B: 90, A: 255})
		}
	}
	var out bytes.Buffer
	if err := png.Encode(&out, img); err != nil {
		t.Fatal(err)
	}
	return out.Bytes()
}

func refusalCode(t *testing.T, rec *httptest.ResponseRecorder) string {
	t.Helper()
	var out struct {
		Code string `json:"code"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &out); err != nil {
		t.Fatalf("refusal is not JSON (status %d)", rec.Code)
	}
	return out.Code
}

func TestEverySentFileComesBackByteForByte(t *testing.T) {
	f := newSentFixture(t)
	files := []namedFile{
		{"shot.png", drawnPNG(t)},
		{"report.pdf", []byte("%PDF-1.7\n1 0 obj\n\x00\xff binary body\n%%EOF\n")},
		{"notes.md", []byte("# 합성 메모\r\n둘째 줄\n")},
		// Two files of one name: only the position tells them apart.
		{"notes.md", []byte("# 이름만 같은 다른 메모\n")},
	}
	msg := f.send(t, "넷 다 봐줘", files...)
	wantType := []string{"image/png", "application/pdf", "text/plain; charset=utf-8", "text/plain; charset=utf-8"}

	check := func(when string) {
		t.Helper()
		for i, file := range files {
			rec := f.do(http.MethodGet, contentPath(msg.ID, i), nil, 1)
			if rec.Code != http.StatusOK {
				t.Fatalf("%s: file %d status = %d, want 200", when, i, rec.Code)
			}
			if !bytes.Equal(rec.Body.Bytes(), file.body) {
				t.Errorf("%s: file %d came back as %d bytes with another digest, sent %d",
					when, i, rec.Body.Len(), len(file.body))
			}
			if got := rec.Header().Get("Content-Type"); got != wantType[i] {
				t.Errorf("%s: file %d type = %q, want %q", when, i, got, wantType[i])
			}
			disposition, params, err := mime.ParseMediaType(rec.Header().Get("Content-Disposition"))
			if err != nil || disposition != "attachment" || params["filename"] != file.name {
				t.Errorf("%s: file %d disposition = %q", when, i, rec.Header().Get("Content-Disposition"))
			}
			if rec.Header().Get("X-Content-Type-Options") != "nosniff" ||
				!strings.Contains(rec.Header().Get("Cache-Control"), "no-store") {
				t.Errorf("%s: file %d is missing its safety headers", when, i)
			}
		}
	}
	check("just sent")
	f.router = f.reopen()
	check("after a restart")
}

func TestReadsSayWhetherTheOriginalIsThere(t *testing.T) {
	f := newSentFixture(t)
	msg := f.send(t, "", namedFile{"shot.png", drawnPNG(t)})
	if msg.Attachments[0].Original != chat.OriginalAvailable {
		t.Fatalf("the send's answer says %q, want available", msg.Attachments[0].Original)
	}
	got := f.latest(t)[0].Attachments[0]
	if got.Original != chat.OriginalAvailable || got.OriginalUntil <= f.now.Unix() {
		t.Fatalf("a fresh file reads as %q until %d", got.Original, got.OriginalUntil)
	}

	f.now = f.now.Add(chat.AttachmentRetention + time.Minute)
	got = f.latest(t)[0].Attachments[0]
	if got.Original != chat.OriginalExpired || got.OriginalUntil != 0 {
		t.Fatalf("a day later it reads as %q until %d, want expired", got.Original, got.OriginalUntil)
	}
	if got.Filename != "shot.png" || got.Bytes == 0 || got.SHA256 == "" {
		t.Error("the file's record must outlive its original")
	}

	var older chat.MessagePage
	rec := f.do(http.MethodGet, fmt.Sprintf("/api/chat/messages?before=%d", msg.ID+1), nil, 1)
	if err := json.Unmarshal(rec.Body.Bytes(), &older); err != nil {
		t.Fatal(err)
	}
	if older.Messages[0].Attachments[0].Original != chat.OriginalExpired {
		t.Error("an older page has to say it too")
	}
}

func TestAnExpiredOriginalIsRefusedEvenBeforeTheSweep(t *testing.T) {
	f := newSentFixture(t)
	msg := f.send(t, "", namedFile{"shot.png", drawnPNG(t)})
	f.now = f.now.Add(chat.AttachmentRetention + time.Minute)

	entries, _ := os.ReadDir(f.attachments.Dir())
	if len(entries) != 1 {
		t.Fatalf("%d files stored, want the one the sweep has not reached", len(entries))
	}
	rec := f.do(http.MethodGet, contentPath(msg.ID, 0), nil, 1)
	if rec.Code != http.StatusGone || refusalCode(t, rec) != "attachment_expired" {
		t.Fatalf("status = %d, want 410 attachment_expired", rec.Code)
	}
}

func TestReadingDoesNotExtendTheRetention(t *testing.T) {
	f := newSentFixture(t)
	msg := f.send(t, "", namedFile{"shot.png", drawnPNG(t)})
	f.now = f.now.Add(chat.AttachmentRetention - time.Minute)
	if rec := f.do(http.MethodGet, contentPath(msg.ID, 0), nil, 1); rec.Code != http.StatusOK {
		t.Fatalf("status = %d inside the window, want 200", rec.Code)
	}
	f.now = f.now.Add(2 * time.Minute)
	if rec := f.do(http.MethodGet, contentPath(msg.ID, 0), nil, 1); rec.Code != http.StatusGone {
		t.Fatalf("status = %d past the window, want 410", rec.Code)
	}
}

func TestAnOriginalMissingEarlyIsNotCalledExpired(t *testing.T) {
	f := newSentFixture(t)
	msg := f.send(t, "", namedFile{"shot.png", drawnPNG(t)})
	if err := os.RemoveAll(f.attachments.Dir()); err != nil {
		t.Fatal(err)
	}
	rec := f.do(http.MethodGet, contentPath(msg.ID, 0), nil, 1)
	if rec.Code != http.StatusGone || refusalCode(t, rec) != "attachment_gone" {
		t.Fatalf("status = %d, want 410 attachment_gone", rec.Code)
	}
	if strings.Contains(rec.Body.String(), f.attachments.Dir()) {
		t.Error("a refusal must not name a path on the server")
	}
}

func TestATruncatedOriginalIsNotServed(t *testing.T) {
	f := newSentFixture(t)
	msg := f.send(t, "", namedFile{"shot.png", drawnPNG(t)})
	entries, _ := os.ReadDir(f.attachments.Dir())
	if err := os.Truncate(filepath.Join(f.attachments.Dir(), entries[0].Name()), 5); err != nil {
		t.Fatal(err)
	}
	rec := f.do(http.MethodGet, contentPath(msg.ID, 0), nil, 1)
	if rec.Code != http.StatusInternalServerError || refusalCode(t, rec) != "attachment_failed" {
		t.Fatalf("status = %d, want 500 attachment_failed", rec.Code)
	}
}

func TestAnotherUsersFileIsNotFound(t *testing.T) {
	f := newSentFixture(t)
	photo := drawnPNG(t)
	msg := f.send(t, "", namedFile{"shot.png", photo})

	// The second user holds the very same bytes, so a lookup by digest alone
	// would find something to answer with.
	if rec := upload(t, f.router, "mine.png", photo, 2); rec.Code != http.StatusCreated {
		t.Fatalf("upload = %d", rec.Code)
	}
	theirs := f.do(http.MethodGet, contentPath(msg.ID, 0), nil, 2)
	missing := f.do(http.MethodGet, contentPath(msg.ID+1000, 0), nil, 2)
	if theirs.Code != http.StatusNotFound || theirs.Body.String() != missing.Body.String() {
		t.Fatalf("another user's file = %d, want the same 404 as one that does not exist", theirs.Code)
	}
}

func TestAPlaceWithNoFileIsNotFound(t *testing.T) {
	f := newSentFixture(t)
	msg := f.send(t, "", namedFile{"shot.png", drawnPNG(t)})
	for path, want := range map[string]int{
		contentPath(msg.ID, 1):                       http.StatusNotFound,
		contentPath(msg.ID, -1):                      http.StatusNotFound,
		"/api/chat/messages/x/attachments/0/content": http.StatusBadRequest,
		fmt.Sprintf("/api/chat/messages/%d/attachments/..%%2f/content", msg.ID): http.StatusBadRequest,
	} {
		if rec := f.do(http.MethodGet, path, nil, 1); rec.Code != want {
			t.Errorf("%s = %d, want %d", path, rec.Code, want)
		}
	}
}
