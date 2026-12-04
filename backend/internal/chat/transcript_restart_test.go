package chat_test

import (
	"context"
	"strings"
	"testing"
	"time"
)

// startOver replaces the session's pod as a restore from a checkpoint does: the
// conversation carries on, but the transcript is a new run that begins empty
// at offset 0 and numbers its turns from 1 again.
func (f *fakePlatform) startOver(id string) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.sessions[id].transcript = nil
	f.sessions[id].turns = 0
}

// longPrompt makes the run before a restart longer than the new run will be
// when it is first read, so the stored offset lies past the new run's end —
// the shape every restart of a long conversation has.
var longPrompt = "first " + strings.Repeat("x", 400)

// awaitDone fails the test, instead of hanging it, when fn does not return:
// the fault this file guards against is a follow that waits for good.
func awaitDone(t *testing.T, what string, fn func()) {
	t.Helper()
	done := make(chan struct{})
	go func() { fn(); close(done) }()
	select {
	case <-done:
	case <-time.After(2 * time.Second):
		t.Fatalf("%s never finished: the follow is still reading past the end of the new transcript", what)
	}
}

// PRD-1 AC1 (2026-12-04 개정): the incident. The session's pod was replaced
// while a message waited; the message went to the new pod and was answered
// there, but the follow read on from the old run's offset, never saw the turn
// begin, and kept 「입력 중」 up while the next message sat queued behind it.
func TestEngine_FollowsAQueuedMessageIntoATranscriptThatStartedOver(t *testing.T) {
	store, engine, platform := newEngine(t)
	ctx := context.Background()
	if _, err := engine.Send(ctx, 1, longPrompt); err != nil {
		t.Fatal(err)
	}
	engine.Wait()
	platform.startOver("cx1")
	id := convID(t, store, 1)
	if _, err := store.SetQueued(ctx, 1, id, "q-1", "are you there?", 5); err != nil {
		t.Fatal(err)
	}

	resumed := restart(t, store, platform)
	awaitDone(t, "the dequeued message's turn", func() {
		resumed.ResumeQueued(ctx, 1, id)
		resumed.Wait()
	})
	want := "user:" + longPrompt + "|assistant:re: " + longPrompt + "|user:are you there?|assistant:re: are you there?|"
	if got := transcriptOf(messages(t, store, 1)); got != want {
		t.Fatalf("history = %q, want %q", got, want)
	}
	if p := resumed.Pending(1); p != nil {
		t.Fatalf("the answered turn is still shown in progress: %+v", p)
	}

	// The offset now belongs to the new run: the next send lands behind it.
	if _, err := resumed.Send(ctx, 1, "next"); err != nil {
		t.Fatal(err)
	}
	awaitDone(t, "the next send's turn", resumed.Wait)
	want += "user:next|assistant:re: next|"
	if got := transcriptOf(messages(t, store, 1)); got != want {
		t.Fatalf("history = %q, want %q", got, want)
	}
}

// A re-read finds the turns the new run holds — here one the session ran on
// its own after the restart — rather than reading past its end and finding
// nothing for as long as the new run stays shorter than the old one.
func TestEngine_CatchUpReadsATranscriptThatStartedOverFromItsStart(t *testing.T) {
	store, engine, platform := newEngine(t)
	engine.WithCatchUpEvery(0)
	ctx := context.Background()
	if _, err := engine.Send(ctx, 1, longPrompt); err != nil {
		t.Fatal(err)
	}
	engine.Wait()
	platform.startOver("cx1")
	platform.appendTranscript("cx1", loopTurn(1, "loop tick", "report after restore"))

	engine.CatchUp(ctx, 1)
	engine.Wait()
	want := "user:" + longPrompt + "|assistant:re: " + longPrompt + "|assistant:report after restore|"
	if got := transcriptOf(messages(t, store, 1)); got != want {
		t.Fatalf("history = %q, want %q", got, want)
	}

	// Caught up once: a second read stores nothing twice, and a send follows.
	engine.CatchUp(ctx, 1)
	if _, err := engine.Send(ctx, 1, "next"); err != nil {
		t.Fatal(err)
	}
	awaitDone(t, "the send after the catch-up", engine.Wait)
	want += "user:next|assistant:re: next|"
	if got := transcriptOf(messages(t, store, 1)); got != want {
		t.Fatalf("history = %q, want %q", got, want)
	}
}

// A turn already under way when the pod is replaced does not go on in the new
// run. Its follow ends instead of waiting: what arrived is kept as an
// interrupted answer, and the next send starts from the new run's beginning.
func TestEngine_TurnCutOffByATranscriptRestartEndsInterrupted(t *testing.T) {
	store, engine, platform := newEngine(t)
	holdReplies(t, platform)
	ctx := context.Background()
	if _, err := engine.Send(ctx, 1, longPrompt); err != nil {
		t.Fatal(err)
	}
	platform.appendTranscript("cx1", "partial answer\n")
	awaitPending(t, engine, "partial answer")

	platform.startOver("cx1")
	awaitDone(t, "the cut-off turn's follow", engine.Wait)
	got := lastReply(t, messages(t, store, 1))
	if !got.Interrupted || !strings.HasPrefix(got.Content, "partial answer") {
		t.Fatalf("cut-off reply = %q interrupted=%v, want the partial answer marked interrupted", got.Content, got.Interrupted)
	}

	platform.hold = nil
	if _, err := engine.Send(ctx, 1, "next"); err != nil {
		t.Fatal(err)
	}
	awaitDone(t, "the send after the restart", engine.Wait)
	if got := lastReply(t, messages(t, store, 1)); got.Content != "re: next" || got.Interrupted {
		t.Fatalf("reply after the restart = %q interrupted=%v", got.Content, got.Interrupted)
	}
}
