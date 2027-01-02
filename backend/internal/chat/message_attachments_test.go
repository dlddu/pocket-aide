package chat_test

import (
	"bytes"
	"context"
	"io"
	"testing"

	"github.com/dlddu/pocket-aide/backend/internal/chat"
)

// What a sent message carried, read back from the history (PRD-AI채팅 AC1).
//
// The question these answer is the one a person asks days later: "what did I
// send here?" The transfer copy is gone by then, so the record is all there
// is, and these check it is written, read back in order, and survives the
// sweep that deletes the files.
//
// Synthetic photos only — a real signature plus filler. No user file is
// involved and no attachment content reaches an assertion message.

func sentAttachment(filename, kind string, bytes int64) chat.Attachment {
	return chat.Attachment{
		ID:       "a-" + filename,
		Filename: filename,
		Kind:     chat.AttachmentKind(kind),
		Bytes:    bytes,
		SHA256:   sha256Hex([]byte(filename)),
	}
}

// latest is the read a screen opening on the conversation makes.
func latest(t *testing.T, store *chat.Store, convID int64) []chat.Message {
	t.Helper()
	page, err := store.LatestMessages(context.Background(), 1, convID, 0)
	if err != nil {
		t.Fatal(err)
	}
	return page.Messages
}

func TestSentMessageRemembersWhatItCarried(t *testing.T) {
	store, _, _ := newAttachments(t)
	ctx := context.Background()
	convID := attachConvID(t, store, 1)

	photo := sentAttachment("receipt.jpg", "jpeg", 2048)
	msg, err := store.AppendRequest(ctx, 1, convID, "이거 뭐야?", "t-1", 1, photo)
	if err != nil {
		t.Fatal(err)
	}
	// The send's own answer already names it, so the bubble that appears the
	// moment it is sent says the same thing a re-open will.
	if len(msg.Attachments) != 1 || msg.Attachments[0].Filename != "receipt.jpg" {
		t.Fatalf("send response should name the file, got %+v", msg.Attachments)
	}
	if msg.Attachments[0].Kind != "jpeg" || msg.Attachments[0].Bytes != 2048 {
		t.Errorf("format and size should survive, got %+v", msg.Attachments[0])
	}
	if msg.Attachments[0].SHA256 != photo.SHA256 {
		t.Error("the digest is what tells two files of one name apart")
	}

	// And the re-open: a fresh read of the newest page.
	msgs := latest(t, store, convID)
	if len(msgs) != 1 {
		t.Fatalf("want 1 message, got %d", len(msgs))
	}
	if len(msgs[0].Attachments) != 1 || msgs[0].Attachments[0].Filename != "receipt.jpg" {
		t.Fatalf("re-open should name the file, got %+v", msgs[0].Attachments)
	}
}

func TestSentAttachmentsKeepTheirOrder(t *testing.T) {
	store, _, _ := newAttachments(t)
	ctx := context.Background()
	convID := attachConvID(t, store, 1)

	msg, err := store.AppendRequest(ctx, 1, convID, "셋 다 봐줘", "t-1", 1,
		sentAttachment("one.png", "png", 10),
		sentAttachment("two.pdf", "pdf", 20),
		sentAttachment("three.txt", "text", 30),
	)
	if err != nil {
		t.Fatal(err)
	}
	want := []string{"one.png", "two.pdf", "three.txt"}
	for i, name := range want {
		if msg.Attachments[i].Filename != name {
			t.Fatalf("attachment %d should be %s, got %s", i, name, msg.Attachments[i].Filename)
		}
	}
	msgs := latest(t, store, convID)
	for i, name := range want {
		if msgs[0].Attachments[i].Filename != name {
			t.Fatalf("re-read %d should be %s, got %s", i, name, msgs[0].Attachments[i].Filename)
		}
	}
}

// The whole point: the record outlives the bytes. The sweep deletes every
// transfer copy, and the message still says what it carried.
func TestTheRecordOutlivesTheTransferCopy(t *testing.T) {
	store, attachments, _ := newAttachments(t)
	ctx := context.Background()
	convID := attachConvID(t, store, 1)

	photo := syntheticPNG(512)
	stored, err := attachments.Put(ctx, 1, convID, "holiday.png", bytes.NewReader(photo))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := store.AppendRequest(ctx, 1, convID, "", "t-1", 1, stored); err != nil {
		t.Fatal(err)
	}
	// Remove the transfer copy the way the sweep does.
	if err := attachments.Delete(ctx, 1, convID, stored.ID); err != nil {
		t.Fatal(err)
	}

	msgs := latest(t, store, convID)
	if len(msgs[0].Attachments) != 1 {
		t.Fatalf("the record must survive the file, got %+v", msgs[0].Attachments)
	}
	if msgs[0].Attachments[0].Filename != "holiday.png" {
		t.Errorf("want holiday.png, got %q", msgs[0].Attachments[0].Filename)
	}
	if msgs[0].Attachments[0].SHA256 != sha256Hex(photo) {
		t.Error("the digest should be the one the bytes had")
	}
}

// A message of files with no words is still findable in the conversation list:
// its title comes from the first file, because there are no words to take one
// from and an untitled row cannot be picked out.
func TestAFileOnlyFirstMessageTitlesTheConversation(t *testing.T) {
	store, _, _ := newAttachments(t)
	ctx := context.Background()
	convID := attachConvID(t, store, 1)

	if _, err := store.AppendRequest(ctx, 1, convID, "", "t-1", 1,
		sentAttachment("budget-2026.pdf", "pdf", 4096)); err != nil {
		t.Fatal(err)
	}
	conv, err := store.GetSession(ctx, 1, convID)
	if err != nil {
		t.Fatal(err)
	}
	if conv.Title != "budget-2026.pdf" {
		t.Errorf("want the file's name as the title, got %q", conv.Title)
	}
}

// Nothing changes for a message that carried nothing: no rows, and the field
// stays absent from the JSON an older app reads.
func TestAMessageWithNoFilesCarriesNoRecord(t *testing.T) {
	store, _, _ := newAttachments(t)
	ctx := context.Background()
	convID := attachConvID(t, store, 1)

	if _, err := store.AppendRequest(ctx, 1, convID, "그냥 텍스트", "t-1", 1); err != nil {
		t.Fatal(err)
	}
	if _, err := store.AppendReply(ctx, 1, convID, "네", false); err != nil {
		t.Fatal(err)
	}
	msgs := latest(t, store, convID)
	for _, m := range msgs {
		if len(m.Attachments) != 0 {
			t.Errorf("%s message should carry nothing, got %+v", m.Role, m.Attachments)
		}
	}
}

// The incremental read is what a screen already showing the conversation gets,
// so a message first seen there has to arrive with its files named.
func TestTheIncrementalReadCarriesTheRecord(t *testing.T) {
	store, _, _ := newAttachments(t)
	ctx := context.Background()
	convID := attachConvID(t, store, 1)

	first, err := store.AppendRequest(ctx, 1, convID, "하나", "t-1", 1)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := store.AppendRequest(ctx, 1, convID, "둘", "t-2", 2,
		sentAttachment("note.txt", "text", 64)); err != nil {
		t.Fatal(err)
	}

	newer, err := store.MessagesAfter(ctx, 1, convID, first.ID, 0)
	if err != nil {
		t.Fatal(err)
	}
	if len(newer) != 1 {
		t.Fatalf("want 1 newer message, got %d", len(newer))
	}
	if len(newer[0].Attachments) != 1 || newer[0].Attachments[0].Filename != "note.txt" {
		t.Fatalf("the incremental read should name the file, got %+v", newer[0].Attachments)
	}
}

// Scrolling back reads the conversation a page at a time, and every page has
// to name its own files — and only its own.
func TestEachPageCarriesItsOwnRecords(t *testing.T) {
	store, _, _ := newAttachments(t)
	ctx := context.Background()
	convID := attachConvID(t, store, 1)

	for _, name := range []string{"old.png", "mid.pdf", "new.txt"} {
		if _, err := store.AppendRequest(ctx, 1, convID, "", "t", 1, sentAttachment(name, "text", 8)); err != nil {
			t.Fatal(err)
		}
		if _, err := store.AppendReply(ctx, 1, convID, "네", false); err != nil {
			t.Fatal(err)
		}
	}

	page, err := store.LatestMessages(ctx, 1, convID, 2)
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"new.txt", "mid.pdf", "old.png"} {
		if len(page.Messages) != 2 {
			t.Fatalf("want a page of 2, got %d", len(page.Messages))
		}
		sent, reply := page.Messages[0], page.Messages[1]
		if len(sent.Attachments) != 1 || sent.Attachments[0].Filename != want {
			t.Fatalf("page should name %s once, got %+v", want, sent.Attachments)
		}
		if len(reply.Attachments) != 0 {
			t.Errorf("a reply carries nothing, got %+v", reply.Attachments)
		}
		if !page.HasMore {
			break
		}
		if page, err = store.MessagesBefore(ctx, 1, convID, page.PrevCursor, 2); err != nil {
			t.Fatal(err)
		}
	}
	if page.HasMore {
		t.Fatal("three pages should reach the start of the conversation")
	}
}

// Photos with no words, sent while a reply is running: they wait, go out when
// it ends, and the history names them in order after the transfer copies are
// gone.
func TestAQueuedFileOnlyMessageIsSentAndRemembered(t *testing.T) {
	store, engine, platform, attachments := newAttachingEngine(t)
	ctx := context.Background()
	convID := attachConvID(t, store, 1)

	release := holdReplies(t, platform)
	if _, err := engine.Send(ctx, 1, "first"); err != nil {
		t.Fatal(err)
	}
	one, err := attachments.Put(ctx, 1, convID, "one.png", bytes.NewReader(syntheticPNG(512)))
	if err != nil {
		t.Fatal(err)
	}
	two, err := attachments.Put(ctx, 1, convID, "two.txt", bytes.NewReader([]byte("synthetic note")))
	if err != nil {
		t.Fatal(err)
	}
	if _, queued, err := engine.Queue(ctx, 1, "", one, two); err != nil || queued == nil {
		t.Fatalf("Queue = %v, err %v; want it waiting", queued, err)
	}
	waiting, err := store.GetQueued(ctx, 1, convID)
	if err != nil || waiting == nil || len(waiting.AttachmentIDs) != 2 {
		t.Fatalf("GetQueued = %+v, err %v; want the two files waiting", waiting, err)
	}

	release()
	engine.Wait()
	if digests := platform.lastWriteAttachments(); len(digests) != 2 {
		t.Fatalf("the dequeued write named %v, want both files", digests)
	}
	sent := latest(t, store, convID)
	if err := attachments.MarkOriginals(ctx, 1, convID, sent); err != nil {
		t.Fatal(err)
	}
	var read []string
	for _, m := range sent {
		for _, a := range m.Attachments {
			f, err := attachments.OpenOriginal(ctx, 1, convID, a, m.CreatedAt)
			if err != nil || a.Original != chat.OriginalAvailable {
				t.Fatalf("a dequeued file is %q, err %v; want it readable", a.Original, err)
			}
			body, err := io.ReadAll(f)
			_ = f.Close()
			if err != nil {
				t.Fatal(err)
			}
			read = append(read, sha256Hex(body))
		}
	}
	if len(read) != 2 || read[0] != one.SHA256 || read[1] != two.SHA256 {
		t.Fatalf("the dequeued files read back as %v, want what was uploaded", read)
	}
	for _, a := range []chat.Attachment{one, two} {
		if err := attachments.Delete(ctx, 1, convID, a.ID); err != nil {
			t.Fatal(err)
		}
	}

	var got []string
	for _, m := range latest(t, store, convID) {
		for _, a := range m.Attachments {
			got = append(got, a.Filename)
		}
	}
	if len(got) != 2 || got[0] != "one.png" || got[1] != "two.txt" {
		t.Fatalf("history names %v, want one.png then two.txt", got)
	}
}
