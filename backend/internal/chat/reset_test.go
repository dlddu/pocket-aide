package chat_test

import (
	"context"
	"errors"
	"net/http"
	"testing"

	"github.com/dlddu/pocket-aide/backend/internal/chat"
)

// PRD-1 AC14: initializing the conversation deletes the codex session that
// answered it and clears the history, leaving the same single conversation
// empty — the next message opens a new session with no memory of the old one.
func TestEngine_Reset(t *testing.T) {
	store, engine, platform := newEngine(t)
	ctx := context.Background()

	if _, _, err := engine.Queue(ctx, 1, "hello"); err != nil {
		t.Fatal(err)
	}
	engine.Wait()
	before, err := store.Conversation(ctx, 1)
	if err != nil {
		t.Fatal(err)
	}

	after, err := engine.Reset(ctx, 1)
	if err != nil {
		t.Fatalf("reset: %v", err)
	}
	if after.ID != before.ID {
		t.Fatalf("conversation id = %d, want the same one (%d)", after.ID, before.ID)
	}
	if after.Title != "" {
		t.Fatalf("title = %q, want empty", after.Title)
	}
	if got := len(messages(t, store, 1)); got != 0 {
		t.Fatalf("history after reset = %d messages, want 0", got)
	}
	if deleted := platform.deletedSessions(); len(deleted) != 1 || deleted[0] != "cx1" {
		t.Fatalf("deleted = %v, want [cx1]", deleted)
	}

	if _, _, err := engine.Queue(ctx, 1, "again"); err != nil {
		t.Fatal(err)
	}
	engine.Wait()
	if platform.createdCount() != 2 {
		t.Fatalf("created = %d, want a new codex session", platform.createdCount())
	}
	if got := transcriptOf(messages(t, store, 1)); got != "user:again|assistant:re: again|" {
		t.Fatalf("history = %q, want only what came after the reset", got)
	}
	if s := platform.session("cx2"); len(s.prompts) != 1 || s.prompts[0] != "again" {
		t.Fatalf("new session prompts = %v, want only the message after the reset", s.prompts)
	}
}

// A platform that refuses the delete leaves the history and the session link
// alone, so retrying resumes the same reset instead of orphaning a session
// that still holds a login slot (AC14).
func TestEngine_ResetKeepsHistoryWhenPlatformRefuses(t *testing.T) {
	store, engine, platform := newEngine(t)
	ctx := context.Background()
	if _, _, err := engine.Queue(ctx, 1, "hello"); err != nil {
		t.Fatal(err)
	}
	engine.Wait()

	platform.setDeleteStatus(http.StatusInternalServerError)
	if _, err := engine.Reset(ctx, 1); err == nil {
		t.Fatal("reset = nil, want the platform's refusal")
	}
	if got := transcriptOf(messages(t, store, 1)); got != "user:hello|assistant:re: hello|" {
		t.Fatalf("history = %q, want it kept", got)
	}

	platform.setDeleteStatus(0)
	if _, err := engine.Reset(ctx, 1); err != nil {
		t.Fatalf("retry: %v", err)
	}
	if got := len(messages(t, store, 1)); got != 0 {
		t.Fatalf("history after retry = %d messages, want 0", got)
	}
	if deleted := platform.deletedSessions(); len(deleted) != 2 {
		t.Fatalf("deleted = %v, want the refused try and the retry", deleted)
	}
}

// A session the platform no longer has (AC4) still leaves a resettable
// conversation, and a conversation that never had one is reset without
// calling the platform at all (AC14).
func TestEngine_ResetWithoutASessionToDelete(t *testing.T) {
	for _, tc := range []struct {
		name string
		send bool
		gone bool
	}{
		{name: "platform session already gone", send: true, gone: true},
		{name: "never sent a message", send: false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			store, engine, platform := newEngine(t)
			ctx := context.Background()
			if tc.send {
				if _, _, err := engine.Queue(ctx, 1, "hello"); err != nil {
					t.Fatal(err)
				}
				engine.Wait()
			}
			if tc.gone {
				platform.dropSession("cx1")
			}
			if _, err := engine.Reset(ctx, 1); err != nil {
				t.Fatalf("reset: %v", err)
			}
			if got := len(messages(t, store, 1)); got != 0 {
				t.Fatalf("history after reset = %d messages, want 0", got)
			}
			if want, got := tc.send, len(platform.deletedSessions()) == 1; got != want {
				t.Fatalf("deleted = %v, want a delete only when a session was linked", platform.deletedSessions())
			}
		})
	}
}

// AC14: a reply in progress is not thrown away — the reset waits for the turn.
func TestEngine_ResetRejectedWhileReplying(t *testing.T) {
	store, engine, platform := newEngine(t)
	ctx := context.Background()
	hold := make(chan struct{})
	platform.holdReplies(hold)

	if _, _, err := engine.Queue(ctx, 1, "hello"); err != nil {
		t.Fatal(err)
	}
	if _, err := engine.Reset(ctx, 1); !errors.Is(err, chat.ErrBusy) {
		t.Fatalf("reset while replying = %v, want ErrBusy", err)
	}
	close(hold)
	engine.Wait()
	if got := transcriptOf(messages(t, store, 1)); got != "user:hello|assistant:re: hello|" {
		t.Fatalf("history = %q, want the turn kept", got)
	}
	if deleted := platform.deletedSessions(); len(deleted) != 0 {
		t.Fatalf("deleted = %v, want nothing deleted", deleted)
	}
}

// A message still waiting for a session that is about to be deleted goes with
// it — dispatching it into the new session would put a word the user wrote to
// the old conversation into one that never saw it (AC14).
func TestEngine_ResetDropsTheQueuedMessage(t *testing.T) {
	store, engine, _ := newEngine(t)
	ctx := context.Background()
	if _, _, err := engine.Queue(ctx, 1, "hello"); err != nil {
		t.Fatal(err)
	}
	engine.Wait()
	conv, err := store.Conversation(ctx, 1)
	if err != nil {
		t.Fatal(err)
	}
	// A dispatch that failed leaves a queued message behind with no turn
	// running, which is the only state a reset can meet one in.
	if _, err := store.SetQueued(ctx, 1, conv.ID, "q1", "나중에 보낼 말", 1); err != nil {
		t.Fatal(err)
	}

	if _, err := engine.Reset(ctx, 1); err != nil {
		t.Fatalf("reset: %v", err)
	}
	queued, err := store.GetQueued(ctx, 1, conv.ID)
	if err != nil {
		t.Fatal(err)
	}
	if queued != nil {
		t.Fatalf("queued after reset = %+v, want none", queued)
	}
}

// Each user resets only their own conversation (AC14).
func TestEngine_ResetIsPerUser(t *testing.T) {
	store, engine, platform := newEngine(t)
	ctx := context.Background()
	for _, user := range []int64{1, 2} {
		if _, _, err := engine.Queue(ctx, user, "hello"); err != nil {
			t.Fatal(err)
		}
		engine.Wait()
	}
	if _, err := engine.Reset(ctx, 1); err != nil {
		t.Fatal(err)
	}
	if got := len(messages(t, store, 1)); got != 0 {
		t.Fatalf("user 1 history = %d messages, want 0", got)
	}
	if got := transcriptOf(messages(t, store, 2)); got != "user:hello|assistant:re: hello|" {
		t.Fatalf("user 2 history = %q, want it untouched", got)
	}
	if deleted := platform.deletedSessions(); len(deleted) != 1 || deleted[0] != "cx1" {
		t.Fatalf("deleted = %v, want only user 1's session", deleted)
	}
}

// A platform that still lists the deleted session while it terminates must
// not hand the old conversation back: the next message opens a new session
// rather than adopting the one the reset threw away (AC14).
func TestEngine_ResetDoesNotAdoptTheDeletedSession(t *testing.T) {
	store, engine, platform := newEngine(t)
	ctx := context.Background()
	if _, _, err := engine.Queue(ctx, 1, "hello"); err != nil {
		t.Fatal(err)
	}
	engine.Wait()

	// The delete is accepted, but the session lingers in the listing.
	platform.setDeleteStatus(http.StatusNoContent)
	if _, err := engine.Reset(ctx, 1); err != nil {
		t.Fatalf("reset: %v", err)
	}

	if _, _, err := engine.Queue(ctx, 1, "again"); err != nil {
		t.Fatal(err)
	}
	engine.Wait()
	if platform.createdCount() != 2 {
		t.Fatalf("created = %d, want a new session instead of the discarded one", platform.createdCount())
	}
	if got := transcriptOf(messages(t, store, 1)); got != "user:again|assistant:re: again|" {
		t.Fatalf("history = %q, want only what came after the reset", got)
	}
}
