package chat_test

import (
	"bytes"
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"errors"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/dlddu/pocket-aide/backend/internal/chat"
	"github.com/dlddu/pocket-aide/backend/internal/db"
)

// Synthetic photos only: a real JPEG/PNG signature plus filler. No user file is
// involved and no attachment content reaches a log or an assertion message —
// the tests compare byte counts and hashes.
func syntheticPNG(size int) []byte {
	out := []byte{0x89, 'P', 'N', 'G', 0x0D, 0x0A, 0x1A, 0x0A}
	return append(out, bytes.Repeat([]byte{'p'}, size-len(out))...)
}

func syntheticJPEG(size int) []byte {
	out := []byte{0xFF, 0xD8, 0xFF}
	return append(out, bytes.Repeat([]byte{'j'}, size-len(out))...)
}

func sha256Hex(b []byte) string {
	sum := sha256.Sum256(b)
	return hex.EncodeToString(sum[:])
}

// newAttachments is the store plus a conversation per user, which is what every
// lookup here is scoped by.
func newAttachments(t *testing.T) (*chat.Store, *chat.Attachments, string) {
	t.Helper()
	dir := t.TempDir()
	path := filepath.Join(dir, "chat.db")
	conn, err := db.Open(path)
	if err != nil {
		t.Fatalf("db open: %v", err)
	}
	t.Cleanup(func() { _ = conn.Close() })
	if _, err := conn.Exec(`INSERT INTO users (id, oidc_sub) VALUES (1, 'u1'), (2, 'u2')`); err != nil {
		t.Fatalf("seed users: %v", err)
	}
	return chat.New(conn), chat.NewAttachments(conn, path), path
}

func attachConvID(t *testing.T, store *chat.Store, userID int64) int64 {
	t.Helper()
	conv, err := store.Conversation(context.Background(), userID)
	if err != nil {
		t.Fatal(err)
	}
	return conv.ID
}

func TestSniffAttachmentKindReadsTheBytes(t *testing.T) {
	for name, tc := range map[string]struct {
		in   []byte
		kind chat.AttachmentKind
		ok   bool
	}{
		"png":       {syntheticPNG(64), chat.AttachmentPNG, true},
		"jpeg":      {syntheticJPEG(64), chat.AttachmentJPEG, true},
		"pdf":       {[]byte("%PDF-1.7\n1 0 obj"), "", false},
		"heic":      {append([]byte{0, 0, 0, 0x18}, []byte("ftypheic")...), "", false},
		"gif":       {[]byte("GIF89a...."), "", false},
		"webp":      {append([]byte("RIFF\x00\x00\x00\x00"), []byte("WEBP")...), "", false},
		"text":      {[]byte("not a photo at all"), "", false},
		"empty":     {nil, "", false},
		"short png": {[]byte{0x89, 'P', 'N'}, "", false},
	} {
		t.Run(name, func(t *testing.T) {
			kind, ok := chat.SniffAttachmentKind(tc.in)
			if ok != tc.ok || kind != tc.kind {
				t.Fatalf("SniffAttachmentKind = (%q, %v), want (%q, %v)", kind, ok, tc.kind, tc.ok)
			}
		})
	}
}

// A HEIC renamed to .jpg is the everyday case this has to catch: the name and
// the declared type both say photo, and only the bytes say otherwise. Nothing
// is converted — a transcode would change what the session receives.
func TestPutRefusesDisguisedAndUnsupported(t *testing.T) {
	store, attachments, _ := newAttachments(t)
	conv := attachConvID(t, store, 1)
	ctx := context.Background()

	for name, body := range map[string][]byte{
		"heic named jpg": append([]byte{0, 0, 0, 0x18}, []byte("ftypheic")...),
		"pdf named png":  []byte("%PDF-1.7\n1 0 obj"),
		"text":           []byte("plain text"),
	} {
		t.Run(name, func(t *testing.T) {
			_, err := attachments.Put(ctx, 1, conv, "photo.jpg", bytes.NewReader(body))
			if !errors.Is(err, chat.ErrAttachmentUnsupported) {
				t.Fatalf("Put(%s) err = %v, want ErrAttachmentUnsupported", name, err)
			}
		})
	}
	if _, err := attachments.Put(ctx, 1, conv, "e.png", bytes.NewReader(nil)); !errors.Is(err, chat.ErrAttachmentEmpty) {
		t.Fatalf("empty Put err = %v, want ErrAttachmentEmpty", err)
	}
	// Nothing was written for any refusal.
	entries, _ := os.ReadDir(attachments.Dir())
	if len(entries) != 0 {
		t.Fatalf("%d files left after refusals, want 0", len(entries))
	}
}

func TestPutSizeBoundary(t *testing.T) {
	store, attachments, _ := newAttachments(t)
	conv := attachConvID(t, store, 1)
	ctx := context.Background()

	exact := syntheticPNG(chat.MaxAttachmentBytes)
	got, err := attachments.Put(ctx, 1, conv, "exact.png", bytes.NewReader(exact))
	if err != nil {
		t.Fatalf("Put at the limit: %v", err)
	}
	if got.Bytes != chat.MaxAttachmentBytes || got.SHA256 != sha256Hex(exact) {
		t.Fatalf("Put at the limit = %d bytes / %s, want %d and the sent bytes' hash",
			got.Bytes, got.SHA256[:12], chat.MaxAttachmentBytes)
	}

	over := syntheticPNG(chat.MaxAttachmentBytes + 1)
	if _, err := attachments.Put(ctx, 1, conv, "over.png", bytes.NewReader(over)); !errors.Is(err, chat.ErrAttachmentTooLarge) {
		t.Fatalf("Put one byte over err = %v, want ErrAttachmentTooLarge", err)
	}
}

// The file on disk must be byte-for-byte what arrived, because that is what the
// session is going to be shown.
func TestPutStoresTheExactBytes(t *testing.T) {
	store, attachments, _ := newAttachments(t)
	conv := attachConvID(t, store, 1)
	ctx := context.Background()

	original := syntheticJPEG(5000)
	saved, err := attachments.Put(ctx, 1, conv, "receipt.jpg", bytes.NewReader(original))
	if err != nil {
		t.Fatalf("Put: %v", err)
	}
	file, err := attachments.Open(saved)
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	defer func() { _ = file.Close() }()
	onDisk, err := os.ReadFile(file.Name())
	if err != nil {
		t.Fatalf("read: %v", err)
	}
	if len(onDisk) != len(original) || sha256Hex(onDisk) != sha256Hex(original) {
		t.Fatalf("stored %d bytes hashing %s, sent %d hashing %s",
			len(onDisk), sha256Hex(onDisk)[:12], len(original), sha256Hex(original)[:12])
	}
	if saved.Kind != chat.AttachmentJPEG {
		t.Fatalf("Kind = %q, want jpeg", saved.Kind)
	}
}

// The name is for the composer's chip and nothing else: no separators, and an
// extension that matches what the bytes are rather than what the app claimed.
func TestPutSanitisesTheFilename(t *testing.T) {
	store, attachments, _ := newAttachments(t)
	conv := attachConvID(t, store, 1)
	ctx := context.Background()

	for name, want := range map[string]string{
		"../../etc/passwd": "passwd.png",
		"/tmp/evil.png":    "evil.png",
		"photo.heic":       "photo.png",
		"":                 "photo.png",
		"..":               "photo.png",
		"a\x00b\nc.png":    "abc.png",
	} {
		t.Run(name, func(t *testing.T) {
			saved, err := attachments.Put(ctx, 1, conv, name, bytes.NewReader(syntheticPNG(64)))
			if err != nil {
				t.Fatalf("Put: %v", err)
			}
			if saved.Filename != want {
				t.Fatalf("Filename = %q, want %q", saved.Filename, want)
			}
		})
	}
}

// The pairing of user and conversation is the backend's to enforce: the
// platform sees one chat tenant for everybody, so an id from another person's
// conversation has to be unfindable here.
func TestResolveIsScopedToTheOwner(t *testing.T) {
	store, attachments, _ := newAttachments(t)
	ctx := context.Background()
	mineConv := attachConvID(t, store, 1)
	theirsConv := attachConvID(t, store, 2)

	mine, err := attachments.Put(ctx, 1, mineConv, "mine.png", bytes.NewReader(syntheticPNG(128)))
	if err != nil {
		t.Fatalf("Put mine: %v", err)
	}
	theirs, err := attachments.Put(ctx, 2, theirsConv, "theirs.png", bytes.NewReader(syntheticJPEG(128)))
	if err != nil {
		t.Fatalf("Put theirs: %v", err)
	}

	if got, err := attachments.Resolve(ctx, 1, mineConv, []string{mine.ID}); err != nil || len(got) != 1 {
		t.Fatalf("Resolve(own) = %v, err %v", got, err)
	}
	// Another user's id, and my own id read as another user: both not found.
	if _, err := attachments.Resolve(ctx, 1, mineConv, []string{theirs.ID}); !errors.Is(err, chat.ErrAttachmentNotFound) {
		t.Fatalf("Resolve(another user's) err = %v, want ErrAttachmentNotFound", err)
	}
	if _, err := attachments.Resolve(ctx, 2, theirsConv, []string{mine.ID}); !errors.Is(err, chat.ErrAttachmentNotFound) {
		t.Fatalf("Resolve(mine as them) err = %v, want ErrAttachmentNotFound", err)
	}
	// The right user but the wrong conversation is equally not found.
	if _, err := attachments.Resolve(ctx, 1, theirsConv, []string{mine.ID}); !errors.Is(err, chat.ErrAttachmentNotFound) {
		t.Fatalf("Resolve(wrong conversation) err = %v, want ErrAttachmentNotFound", err)
	}
	// Nothing path-shaped resolves either.
	for _, bad := range []string{"../" + mine.ID, "/data/chat-attachments/" + mine.ID, "https://x/y.png", ""} {
		if _, err := attachments.Resolve(ctx, 1, mineConv, []string{bad}); !errors.Is(err, chat.ErrAttachmentNotFound) {
			t.Fatalf("Resolve(%q) err = %v, want ErrAttachmentNotFound", bad, err)
		}
	}
}

func TestResolvePerMessageRules(t *testing.T) {
	store, attachments, _ := newAttachments(t)
	ctx := context.Background()
	conv := attachConvID(t, store, 1)
	put := func(size int, seed byte) string {
		body := syntheticPNG(size)
		body[len(body)-1] = seed
		saved, err := attachments.Put(ctx, 1, conv, "p.png", bytes.NewReader(body))
		if err != nil {
			t.Fatalf("Put: %v", err)
		}
		return saved.ID
	}

	t.Run("naming one photo twice shows it once", func(t *testing.T) {
		id := put(256, 1)
		got, err := attachments.Resolve(ctx, 1, conv, []string{id, id, id})
		if err != nil || len(got) != 1 {
			t.Fatalf("Resolve = %d attachments, err %v; want 1", len(got), err)
		}
	})

	t.Run("exactly the per-message total is accepted", func(t *testing.T) {
		half := chat.MaxMessageAttachmentBytes / 2
		got, err := attachments.Resolve(ctx, 1, conv, []string{put(half, 2), put(half, 3)})
		if err != nil {
			t.Fatalf("Resolve at the message limit: %v", err)
		}
		var total int64
		for _, a := range got {
			total += a.Bytes
		}
		if total != chat.MaxMessageAttachmentBytes {
			t.Fatalf("total = %d, want %d", total, chat.MaxMessageAttachmentBytes)
		}
	})

	t.Run("one byte over the per-message total is refused", func(t *testing.T) {
		half := chat.MaxMessageAttachmentBytes / 2
		ids := []string{put(half, 4), put(half, 5), put(9, 6)}
		if _, err := attachments.Resolve(ctx, 1, conv, ids); !errors.Is(err, chat.ErrAttachmentsTooLarge) {
			t.Fatalf("Resolve over the message limit err = %v, want ErrAttachmentsTooLarge", err)
		}
	})

	t.Run("too many", func(t *testing.T) {
		ids := make([]string, 0, chat.MaxAttachmentsPerMessage+1)
		for i := 0; i <= chat.MaxAttachmentsPerMessage; i++ {
			ids = append(ids, put(64, byte(100+i)))
		}
		if _, err := attachments.Resolve(ctx, 1, conv, ids); !errors.Is(err, chat.ErrAttachmentsTooMany) {
			t.Fatalf("Resolve err = %v, want ErrAttachmentsTooMany", err)
		}
	})
}

// Removing a photo before sending takes the row and the file together, and only
// for its owner.
func TestDeleteIsScopedAndRemovesTheFile(t *testing.T) {
	store, attachments, _ := newAttachments(t)
	ctx := context.Background()
	conv := attachConvID(t, store, 1)
	theirs := attachConvID(t, store, 2)

	saved, err := attachments.Put(ctx, 1, conv, "p.png", bytes.NewReader(syntheticPNG(256)))
	if err != nil {
		t.Fatalf("Put: %v", err)
	}
	if err := attachments.Delete(ctx, 2, theirs, saved.ID); !errors.Is(err, chat.ErrAttachmentNotFound) {
		t.Fatalf("another user's delete err = %v, want ErrAttachmentNotFound", err)
	}
	if err := attachments.Delete(ctx, 1, conv, saved.ID); err != nil {
		t.Fatalf("Delete: %v", err)
	}
	if _, err := attachments.Resolve(ctx, 1, conv, []string{saved.ID}); !errors.Is(err, chat.ErrAttachmentNotFound) {
		t.Fatalf("after Delete err = %v, want ErrAttachmentNotFound", err)
	}
	entries, _ := os.ReadDir(attachments.Dir())
	if len(entries) != 0 {
		t.Fatalf("%d files left after Delete, want 0", len(entries))
	}
}

// The transfer copy may not outlive the retention ceiling. The sweep runs on
// every upload, so a copy made a day earlier is gone by the next one.
func TestPruneDropsCopiesPastRetention(t *testing.T) {
	store, attachments, path := newAttachments(t)
	ctx := context.Background()
	conv := attachConvID(t, store, 1)

	old, err := attachments.Put(ctx, 1, conv, "old.png", bytes.NewReader(syntheticPNG(256)))
	if err != nil {
		t.Fatalf("Put: %v", err)
	}
	oldFile := filepath.Join(attachments.Dir(), old.ID+".png")
	if _, err := os.Stat(oldFile); err != nil {
		t.Fatalf("stored file missing: %v", err)
	}

	// A clock past the ceiling, as the next upload a day later would see.
	later := chat.NewAttachments(openSame(t, path), path).
		WithClock(func() time.Time { return time.Now().Add(chat.AttachmentRetention + time.Minute) })
	if err := later.Prune(ctx); err != nil {
		t.Fatalf("Prune: %v", err)
	}
	if _, err := os.Stat(oldFile); !os.IsNotExist(err) {
		t.Fatalf("the expired file is still there (err %v)", err)
	}
	if _, err := attachments.Resolve(ctx, 1, conv, []string{old.ID}); !errors.Is(err, chat.ErrAttachmentNotFound) {
		t.Fatalf("expired row still resolves: %v", err)
	}

	// A copy inside the window stays.
	fresh, err := attachments.Put(ctx, 1, conv, "fresh.png", bytes.NewReader(syntheticPNG(300)))
	if err != nil {
		t.Fatalf("Put fresh: %v", err)
	}
	if err := attachments.Prune(ctx); err != nil {
		t.Fatalf("Prune fresh: %v", err)
	}
	if _, err := attachments.Resolve(ctx, 1, conv, []string{fresh.ID}); err != nil {
		t.Fatalf("a copy inside the window was dropped: %v", err)
	}
}

// A file with no row is unreachable, so the sweep removes it too — otherwise
// the ceiling would hold for rows and not for bytes.
func TestPruneSweepsOrphanFiles(t *testing.T) {
	store, attachments, _ := newAttachments(t)
	ctx := context.Background()
	conv := attachConvID(t, store, 1)
	if _, err := attachments.Put(ctx, 1, conv, "p.png", bytes.NewReader(syntheticPNG(128))); err != nil {
		t.Fatalf("Put: %v", err)
	}
	orphan := filepath.Join(attachments.Dir(), "ffffffffffffffffffffffffffffffff.png")
	if err := os.WriteFile(orphan, syntheticPNG(64), 0o600); err != nil {
		t.Fatalf("write orphan: %v", err)
	}
	if err := attachments.Prune(ctx); err != nil {
		t.Fatalf("Prune: %v", err)
	}
	if _, err := os.Stat(orphan); !os.IsNotExist(err) {
		t.Fatalf("the orphan file is still there (err %v)", err)
	}
}

// openSame reopens the same database file, which is what a later process — or
// a later upload with a clock past the ceiling — would be holding.
func openSame(t *testing.T, path string) *sql.DB {
	t.Helper()
	conn, err := db.Open(path)
	if err != nil {
		t.Fatalf("reopen db: %v", err)
	}
	t.Cleanup(func() { _ = conn.Close() })
	return conn
}

// The whole delivery: the photo is uploaded to the session's pod, and the write
// that follows names the digest the pod answered with (session-platform AC-J5).
// What the pod received has to be the same bytes, count and hash as what the
// app sent, or the model is shown a different picture than the person attached.
func TestSendUploadsThePhotoThenNamesItsDigest(t *testing.T) {
	store, engine, platform, attachments := newAttachingEngine(t)
	ctx := context.Background()
	conv := attachConvID(t, store, 1)

	photo := syntheticPNG(4096)
	saved, err := attachments.Put(ctx, 1, conv, "receipt.png", bytes.NewReader(photo))
	if err != nil {
		t.Fatalf("Put: %v", err)
	}
	if _, err := engine.Send(ctx, 1, "이 영수증 총액은?", saved); err != nil {
		t.Fatalf("Send: %v", err)
	}
	engine.Wait()

	// Uploaded first, and exactly once.
	uploaded := platform.uploadedBytes(sha256Hex(photo))
	if uploaded == nil {
		t.Fatal("the platform never received the photo")
	}
	if len(uploaded) != len(photo) || sha256Hex(uploaded) != sha256Hex(photo) {
		t.Fatalf("pod received %d bytes hashing %s, sent %d hashing %s",
			len(uploaded), sha256Hex(uploaded)[:12], len(photo), sha256Hex(photo)[:12])
	}
	// Then named in the write.
	digests := platform.lastWriteAttachments()
	if len(digests) != 1 || digests[0] != sha256Hex(photo) {
		t.Fatalf("write named %v, want the uploaded photo's digest", digests)
	}
}

// A message may be photos with no words.
func TestSendAttachmentOnly(t *testing.T) {
	store, engine, platform, attachments := newAttachingEngine(t)
	ctx := context.Background()
	conv := attachConvID(t, store, 1)

	saved, err := attachments.Put(ctx, 1, conv, "p.png", bytes.NewReader(syntheticPNG(512)))
	if err != nil {
		t.Fatalf("Put: %v", err)
	}
	if _, err := engine.Send(ctx, 1, "", saved); err != nil {
		t.Fatalf("attachment-only Send: %v", err)
	}
	engine.Wait()
	if got := platform.lastWritePayload(); got != "" {
		t.Fatalf("payload = %q, want empty for an attachment-only message", got)
	}
	if digests := platform.lastWriteAttachments(); len(digests) != 1 {
		t.Fatalf("write named %d attachments, want 1", len(digests))
	}
}

// Text-only sends must be untouched by any of this: no upload, and no
// attachments key in the write.
func TestSendTextOnlyIsUnchanged(t *testing.T) {
	_, engine, platform, _ := newAttachingEngine(t)
	if _, err := engine.Send(context.Background(), 1, "plain text"); err != nil {
		t.Fatalf("Send: %v", err)
	}
	engine.Wait()
	if n := platform.uploadCount(); n != 0 {
		t.Fatalf("%d uploads for a text-only message, want 0", n)
	}
	if digests := platform.lastWriteAttachments(); digests != nil {
		t.Fatalf("write named %v, want no attachments key", digests)
	}
}

// newAttachingEngine is newEngine plus the attachment store the server gives
// the engine at start-up, both on one database.
func newAttachingEngine(t *testing.T) (*chat.Store, *chat.Engine, *fakePlatform, *chat.Attachments) {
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
	store := chat.New(conn)
	platform := newFakePlatform()
	attachments := chat.NewAttachments(conn, path)
	engine := chat.NewEngine(store, platform, nil).
		WithPoll(5 * time.Millisecond).
		WithFollowOutage(50 * time.Millisecond).
		WithAttachments(attachments)
	t.Cleanup(engine.Wait)
	return store, engine, platform, attachments
}

// A message sent while a reply is running waits with its photos, and the photos
// are still there when it goes out — they are not offered to the running turn
// at all, because mid-turn delivery carries text only (session-platform AC-J5
// answers 422 for such a steer, and this skips the round trip).
func TestQueuedMessageKeepsItsAttachments(t *testing.T) {
	store, engine, platform, attachments := newAttachingEngine(t)
	ctx := context.Background()
	conv := attachConvID(t, store, 1)

	// Hold the first reply so the second send finds the turn busy.
	release := holdReplies(t, platform)
	if _, err := engine.Send(ctx, 1, "first"); err != nil {
		t.Fatalf("first Send: %v", err)
	}
	photo := syntheticJPEG(2048)
	saved, err := attachments.Put(ctx, 1, conv, "p.jpg", bytes.NewReader(photo))
	if err != nil {
		t.Fatalf("Put: %v", err)
	}
	_, queued, err := engine.Queue(ctx, 1, "with a photo", saved)
	if err != nil {
		t.Fatalf("Queue: %v", err)
	}
	if queued == nil {
		t.Fatal("the message went out instead of waiting; a photo must not be steered into a running turn")
	}
	if len(queued.AttachmentIDs) != 1 || queued.AttachmentIDs[0] != saved.ID {
		t.Fatalf("queued attachments = %v, want the photo that was attached", queued.AttachmentIDs)
	}
	// The waiting message is on the row, so a restart would find it there.
	stored, err := store.GetQueued(ctx, 1, conv)
	if err != nil || stored == nil {
		t.Fatalf("GetQueued = %v, err %v", stored, err)
	}
	if len(stored.AttachmentIDs) != 1 || stored.AttachmentIDs[0] != saved.ID {
		t.Fatalf("stored attachments = %v, want them persisted for a restart", stored.AttachmentIDs)
	}

	release()
	engine.Wait()

	// It went out with the photo, uploaded once and named once.
	if got := platform.uploadedBytes(sha256Hex(photo)); got == nil || sha256Hex(got) != sha256Hex(photo) {
		t.Fatal("the queued message's photo never reached the platform")
	}
	if n := platform.uploadCount(); n != 1 {
		t.Fatalf("%d uploads, want exactly 1 — a retry must not duplicate the photo", n)
	}
	if digests := platform.lastWriteAttachments(); len(digests) != 1 || digests[0] != sha256Hex(photo) {
		t.Fatalf("the dequeued write named %v, want the photo's digest", digests)
	}
}

// A dispatch the platform refuses puts the message back with its photos, and
// the retry sends the same photo rather than a second copy of it.
func TestFailedDispatchKeepsAttachmentsAndDoesNotDuplicate(t *testing.T) {
	store, engine, platform, attachments := newAttachingEngine(t)
	ctx := context.Background()
	conv := attachConvID(t, store, 1)

	photo := syntheticPNG(1024)
	saved, err := attachments.Put(ctx, 1, conv, "p.png", bytes.NewReader(photo))
	if err != nil {
		t.Fatalf("Put: %v", err)
	}
	// The platform refuses the upload, so the whole send fails before any write.
	platform.refuseUploads(503)
	if _, err := engine.Send(ctx, 1, "try", saved); err == nil {
		t.Fatal("Send succeeded while the platform was refusing uploads")
	}
	if digests := platform.lastWriteAttachments(); len(digests) != 0 {
		t.Fatalf("a write went out naming %v even though the upload failed", digests)
	}

	// The photo is still here for the retry — a failed send must not consume it.
	if got, err := attachments.Resolve(ctx, 1, conv, []string{saved.ID}); err != nil || len(got) != 1 {
		t.Fatalf("after a failed send the photo is gone: %v (err %v)", got, err)
	}
	platform.refuseUploads(0)
	if _, err := engine.Send(ctx, 1, "try", saved); err != nil {
		t.Fatalf("retry Send: %v", err)
	}
	engine.Wait()
	if n := platform.uploadCount(); n != 1 {
		t.Fatalf("%d uploads after one failure and one success, want 1 stored copy", n)
	}
}
