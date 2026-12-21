package chat_test

import (
	"bytes"
	"context"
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

	// And the re-open: a fresh read of the whole conversation.
	msgs, err := store.Messages(ctx, 1, convID, 0)
	if err != nil {
		t.Fatal(err)
	}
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
	msgs, err := store.Messages(ctx, 1, convID, 0)
	if err != nil {
		t.Fatal(err)
	}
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

	msgs, err := store.Messages(ctx, 1, convID, 0)
	if err != nil {
		t.Fatal(err)
	}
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
	msgs, err := store.Messages(ctx, 1, convID, 0)
	if err != nil {
		t.Fatal(err)
	}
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

	newer, err := store.MessagesAfter(ctx, 1, convID, first.ID)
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
