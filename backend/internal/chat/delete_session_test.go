package chat_test

import (
	"bytes"
	"context"
	"errors"
	"net/http"
	"testing"

	"github.com/dlddu/pocket-aide/backend/internal/chat"
)

// Every delete here reaches the fake platform only (PRD-1 AC17).

func (f *fakePlatform) set(change func()) {
	f.mu.Lock()
	defer f.mu.Unlock()
	change()
}

func (f *fakePlatform) deleteCalls() []string {
	f.mu.Lock()
	defer f.mu.Unlock()
	return append([]string(nil), f.deletes...)
}

// say sends content and waits for its reply, returning the session it used.
func say(t *testing.T, store *chat.Store, engine *chat.Engine, userID int64, content string) string {
	t.Helper()
	if _, err := engine.Send(context.Background(), userID, content); err != nil {
		t.Fatal(err)
	}
	engine.Wait()
	return sessionOf(t, store, userID)
}

func TestEngine_DeleteSessionKeepsTheHistoryAndTheNextMessageOpensAnother(t *testing.T) {
	store, engine, platform := newEngine(t)
	ctx := context.Background()
	session := say(t, store, engine, 1, "hello")
	before, err := store.Conversation(ctx, 1)
	if err != nil {
		t.Fatal(err)
	}

	out, err := engine.DeleteSession(ctx, 1, session)
	if err != nil || out.SessionID != session || out.AlreadyGone {
		t.Fatalf("delete = %+v, %v", out, err)
	}
	if got := platform.deleteCalls(); len(got) != 1 || got[0] != session {
		t.Fatalf("deleted %v, want exactly %q", got, session)
	}
	after, err := store.Conversation(ctx, 1)
	if err != nil {
		t.Fatal(err)
	}
	if after.ID != before.ID || after.Title != before.Title || after.PlatformSessionID != "" {
		t.Fatalf("conversation = %+v, want %+v without its session", after, before)
	}
	if got := transcriptOf(messages(t, store, 1)); got != "user:hello|assistant:re: hello|" {
		t.Fatalf("history = %q, want it untouched", got)
	}

	next := say(t, store, engine, 1, "again")
	if next == "" || next == session {
		t.Fatalf("next session = %q, want one other than %q", next, session)
	}
	if got := platform.session(next).prompts; len(got) != 1 || got[0] != "again" {
		t.Fatalf("new session was sent %v, want only the new message", got)
	}
	want := "user:hello|assistant:re: hello|user:again|assistant:re: again|"
	if got := transcriptOf(messages(t, store, 1)); got != want {
		t.Fatalf("history = %q, want %q", got, want)
	}
}

func TestEngine_DeletedSessionIsNotAdoptedWhileStillListed(t *testing.T) {
	store, engine, platform := newEngine(t)
	session := say(t, store, engine, 1, "hello")
	platform.set(func() { platform.deleteLingers = true })
	if _, err := engine.DeleteSession(context.Background(), 1, session); err != nil {
		t.Fatal(err)
	}
	if next := say(t, store, engine, 1, "again"); next == session {
		t.Fatalf("the deleted session %q answered the next message", session)
	}
}

func TestEngine_DeleteSessionKeepsTheWaitingMessageForTheNextSession(t *testing.T) {
	store, engine, platform := newEngine(t)
	ctx := context.Background()
	session := say(t, store, engine, 1, "hello")
	conv, err := store.Conversation(ctx, 1)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := store.SetQueued(ctx, 1, conv.ID, "q1", "later", 7); err != nil {
		t.Fatal(err)
	}
	if _, err := engine.DeleteSession(ctx, 1, session); err != nil {
		t.Fatal(err)
	}
	queued, err := store.GetQueued(ctx, 1, conv.ID)
	if err != nil || queued == nil || queued.ID != "q1" || queued.Content != "later" || queued.QueuedAt != 7 {
		t.Fatalf("waiting message = %+v, %v, want it unchanged", queued, err)
	}

	engine.ResumeQueued(ctx, 1, conv.ID)
	engine.Wait()
	next := sessionOf(t, store, 1)
	if next == "" || next == session {
		t.Fatalf("waiting message went to %q, want a new session", next)
	}
	if got := platform.session(next).prompts; len(got) != 1 || got[0] != "later" {
		t.Fatalf("new session was sent %v", got)
	}
}

func TestEngine_DeleteSessionStaysWithItsUser(t *testing.T) {
	store, engine, platform := newEngine(t)
	ctx := context.Background()
	mine := say(t, store, engine, 1, "mine")
	theirs := say(t, store, engine, 2, "theirs")

	if _, err := engine.DeleteSession(ctx, 1, theirs); !errors.Is(err, chat.ErrDeleteSessionChanged) {
		t.Fatalf("naming another user's session = %v", err)
	}
	if got := platform.deleteCalls(); len(got) != 0 {
		t.Fatalf("deleted %v", got)
	}
	if _, err := engine.DeleteSession(ctx, 1, mine); err != nil {
		t.Fatal(err)
	}
	if platform.session(theirs) == nil || sessionOf(t, store, 2) != theirs {
		t.Fatal("user 2's session must stay linked and running")
	}
	if got := transcriptOf(messages(t, store, 2)); got != "user:theirs|assistant:re: theirs|" {
		t.Fatalf("user 2's history = %q", got)
	}
}

// A refusal or a failure changes nothing, and the same delete can be retried.
func TestEngine_DeleteSessionFailureChangesNothing(t *testing.T) {
	for _, status := range []int{http.StatusConflict, http.StatusForbidden, http.StatusInternalServerError, http.StatusGatewayTimeout} {
		store, engine, platform := newEngine(t)
		ctx := context.Background()
		session := say(t, store, engine, 1, "hello")
		platform.set(func() { platform.deleteStatus = status })
		if _, err := engine.DeleteSession(ctx, 1, session); err == nil {
			t.Fatalf("%d: delete succeeded", status)
		}
		if got := sessionOf(t, store, 1); got != session {
			t.Fatalf("%d: session = %q, want %q kept", status, got, session)
		}
		if got := len(messages(t, store, 1)); got != 2 {
			t.Fatalf("%d: history has %d messages", status, got)
		}
		platform.set(func() { platform.deleteStatus = 0 })
		if _, err := engine.DeleteSession(ctx, 1, session); err != nil {
			t.Fatalf("%d: retry = %v", status, err)
		}
	}
}

func TestEngine_DeleteSessionSettlesAnAnswerThatTimedOut(t *testing.T) {
	store, engine, platform := newEngine(t)
	session := say(t, store, engine, 1, "hello")
	platform.set(func() { platform.deleteStatus, platform.deleteLate = http.StatusGatewayTimeout, true })
	if _, err := engine.DeleteSession(context.Background(), 1, session); err != nil {
		t.Fatalf("the session is gone, so the delete happened: %v", err)
	}
	if got := sessionOf(t, store, 1); got != "" {
		t.Fatalf("conversation still points at %q", got)
	}
}

func TestEngine_DeleteSessionWithNoneToDelete(t *testing.T) {
	store, engine, platform := newEngine(t)
	ctx := context.Background()
	if _, err := engine.DeleteSession(ctx, 1, "cx1"); !errors.Is(err, chat.ErrNoConversation) {
		t.Fatalf("before the first message = %v", err)
	}
	session := say(t, store, engine, 1, "hello")
	if _, err := engine.DeleteSession(ctx, 1, " "); !errors.Is(err, chat.ErrDeleteSessionUnnamed) {
		t.Fatalf("unnamed = %v", err)
	}
	if got := platform.deleteCalls(); len(got) != 0 {
		t.Fatalf("deleted %v", got)
	}

	platform.set(func() { delete(platform.sessions, session) })
	out, err := engine.DeleteSession(ctx, 1, session)
	if err != nil || !out.AlreadyGone {
		t.Fatalf("already gone = %+v, %v", out, err)
	}
	if sessionOf(t, store, 1) != "" || len(messages(t, store, 1)) != 2 {
		t.Fatal("want the conversation unlinked with its history kept")
	}
}

func TestEngine_DeleteSessionWaitsForTheReplyInProgress(t *testing.T) {
	store, engine, platform := newEngine(t)
	ctx := context.Background()
	hold := make(chan struct{})
	platform.set(func() { platform.hold = hold })
	if _, err := engine.Send(ctx, 1, "hello"); err != nil {
		t.Fatal(err)
	}
	session := sessionOf(t, store, 1)
	if _, err := engine.DeleteSession(ctx, 1, session); !errors.Is(err, chat.ErrBusy) {
		t.Fatalf("delete during a reply = %v", err)
	}
	close(hold)
	engine.Wait()
	if got := platform.deleteCalls(); len(got) != 0 {
		t.Fatalf("deleted %v", got)
	}
	if got := transcriptOf(messages(t, store, 1)); got != "user:hello|assistant:re: hello|" {
		t.Fatalf("history = %q", got)
	}
}

// A turn the session runs on its own is just as much in progress, and one it
// finished is history the transcript would otherwise take with it.
func TestEngine_DeleteSessionMindsTheSessionsOwnTurns(t *testing.T) {
	store, engine, platform := newEngine(t)
	ctx := context.Background()
	session := say(t, store, engine, 1, "hello")

	platform.appendTranscript(session, loopTurn(20, "tick", "report")+marker("input", 21, " at=x")+"tick\n"+marker("output", 21, "")+"half ")
	ended := endsTheTurn(t, func() { platform.appendTranscript(session, "done\n"+marker("end", 21, " status=ok at=x")) })
	if _, err := engine.DeleteSession(ctx, 1, session); !errors.Is(err, chat.ErrBusy) {
		t.Fatalf("delete during the session's own turn = %v", err)
	}
	awaitPending(t, engine, "half")
	ended()
	engine.Wait()

	platform.appendTranscript(session, loopTurn(22, "tick", "last report"))
	if _, err := engine.DeleteSession(ctx, 1, session); err != nil {
		t.Fatal(err)
	}
	want := "user:hello|assistant:re: hello|assistant:report|assistant:half done|assistant:last report|"
	if got := transcriptOf(messages(t, store, 1)); got != want {
		t.Fatalf("history = %q, want %q", got, want)
	}
}

func TestEngine_DeleteSessionKeepsASessionWhoseTurnsCannotBeRead(t *testing.T) {
	store, engine, platform := newEngine(t)
	session := say(t, store, engine, 1, "hello")
	platform.set(func() { platform.failReads = 1 })
	if _, err := engine.DeleteSession(context.Background(), 1, session); err == nil {
		t.Fatal("deleted a session whose unread turns could not be stored")
	}
	if got := platform.deleteCalls(); len(got) != 0 || sessionOf(t, store, 1) != session {
		t.Fatalf("deleted %v", got)
	}
}

func TestEngine_DeleteSessionKeepsSentAndWaitingFiles(t *testing.T) {
	store, engine, platform, attachments := newAttachingEngine(t)
	ctx := context.Background()
	convID := attachConvID(t, store, 1)
	put := func(name string) chat.Attachment {
		t.Helper()
		att, err := attachments.Put(ctx, 1, convID, name, bytes.NewReader(syntheticPNG(64)))
		if err != nil {
			t.Fatal(err)
		}
		return att
	}
	if _, err := engine.Send(ctx, 1, "look", put("sent.png")); err != nil {
		t.Fatal(err)
	}
	engine.Wait()
	session := sessionOf(t, store, 1)
	if _, err := store.SetQueued(ctx, 1, convID, "q1", "", 7, put("waiting.png").ID); err != nil {
		t.Fatal(err)
	}

	if _, err := engine.DeleteSession(ctx, 1, session); err != nil {
		t.Fatal(err)
	}
	if got := latest(t, store, convID)[0].Attachments; len(got) != 1 || got[0].Filename != "sent.png" {
		t.Fatalf("sent file record = %+v", got)
	}
	if q, err := store.GetQueued(ctx, 1, convID); err != nil || q == nil || len(q.AttachmentIDs) != 1 {
		t.Fatalf("waiting files = %+v, %v", q, err)
	}

	engine.ResumeQueued(ctx, 1, convID)
	engine.Wait()
	next := sessionOf(t, store, 1)
	if next == "" || next == session || platform.session(next) == nil {
		t.Fatalf("waiting files went to %q, want a new session", next)
	}
	var names []string
	for _, m := range latest(t, store, convID) {
		for _, a := range m.Attachments {
			names = append(names, a.Filename)
		}
	}
	if len(names) != 2 || names[1] != "waiting.png" {
		t.Fatalf("history names %v, want both files", names)
	}
}
