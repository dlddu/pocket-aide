package chat_test

import (
	"context"
	"testing"
	"time"
)

// loopTurn is a turn the session ran with no send from this server behind it,
// as a scheduled loop waking the session writes one into the transcript.
func loopTurn(seq int, prompt, out string) string {
	return marker("input", seq, " at=x") + prompt + "\n" + marker("output", seq, "") + out + "\n" + marker("end", seq, " status=ok at=x")
}

func (f *fakePlatform) counts() (reads, stateReads int) {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.reads, f.stateReads
}

// PRD-1 AC1 (2026-12-03 개정): a re-read of the chat brings in the turns the
// session ran on its own. Until then only a send read the transcript, so a
// loop's reports stayed out of the history until the user next sent something.
func TestEngine_CatchUpStoresTurnsTheSessionRanOnItsOwn(t *testing.T) {
	store, engine, platform := newEngine(t)
	engine.WithCatchUpEvery(0)
	ctx := context.Background()
	if _, err := engine.Send(ctx, 1, "first"); err != nil {
		t.Fatal(err)
	}
	engine.Wait()

	platform.appendTranscript("cx1", loopTurn(20, "loop tick", "report 1")+loopTurn(21, "loop tick", "report 2"))
	engine.CatchUp(ctx, 1)
	engine.Wait()
	want := "user:first|assistant:re: first|assistant:report 1|assistant:report 2|"
	if got := transcriptOf(messages(t, store, 1)); got != want {
		t.Fatalf("history = %q, want %q", got, want)
	}
	if p := engine.Pending(1); p != nil {
		t.Fatalf("a finished catch-up left a reply in progress: %+v", p)
	}

	// Reading again stores nothing twice, and a send after it still lands
	// behind what was caught up.
	engine.CatchUp(ctx, 1)
	if _, err := engine.Send(ctx, 1, "next"); err != nil {
		t.Fatal(err)
	}
	engine.Wait()
	want += "user:next|assistant:re: next|"
	if got := transcriptOf(messages(t, store, 1)); got != want {
		t.Fatalf("history = %q, want %q", got, want)
	}
}

// A turn of the session's own that is still running is followed, its text
// showing as the reply in progress, and stored once it ends.
func TestEngine_CatchUpFollowsATurnStillRunning(t *testing.T) {
	store, engine, platform := newEngine(t)
	engine.WithCatchUpEvery(0)
	ctx := context.Background()
	id := seedCodexSession(t, store, platform, "")
	platform.appendTranscript(id, marker("input", 30, " at=x")+"loop tick\n"+marker("output", 30, "")+"half ")
	ended := endsTheTurn(t, func() { platform.appendTranscript(id, "done\n"+marker("end", 30, " status=ok at=x")) })

	engine.CatchUp(ctx, 1)
	awaitPending(t, engine, "half")
	ended()
	engine.Wait()
	if got, want := transcriptOf(messages(t, store, 1)), "assistant:half done|"; got != want {
		t.Fatalf("history = %q, want %q", got, want)
	}
	if p := engine.Pending(1); p != nil {
		t.Fatalf("the followed turn ended but a reply is still in progress: %+v", p)
	}
}

// An archived session is not read: a read would restore it, and restoring is
// the user's own act (PRD-12 AC9).
func TestEngine_CatchUpLeavesAnArchivedSessionAlone(t *testing.T) {
	store, engine, platform := newEngine(t)
	engine.WithCatchUpEvery(0)
	id := seedCodexSession(t, store, platform, loopTurn(20, "loop tick", "report"))
	platform.mu.Lock()
	platform.sessions[id].state = "snapshot"
	platform.mu.Unlock()

	engine.CatchUp(context.Background(), 1)
	if reads, stateReads := platform.counts(); reads != 0 || stateReads != 1 {
		t.Fatalf("reads = %d, state reads = %d; want the state looked up and the transcript left alone", reads, stateReads)
	}
	if got := transcriptOf(messages(t, store, 1)); got != "" {
		t.Fatalf("history = %q, want nothing from an archived session", got)
	}
}

// Re-reads closer together than catchUpEvery read the transcript once.
func TestEngine_CatchUpWaitsBetweenReads(t *testing.T) {
	store, engine, platform := newEngine(t)
	engine.WithCatchUpEvery(time.Hour)
	ctx := context.Background()
	id := seedCodexSession(t, store, platform, loopTurn(20, "loop tick", "report 1"))

	engine.CatchUp(ctx, 1)
	platform.appendTranscript(id, loopTurn(21, "loop tick", "report 2"))
	engine.CatchUp(ctx, 1)
	if reads, _ := platform.counts(); reads != 1 {
		t.Fatalf("reads = %d, want 1 within the interval", reads)
	}
	if got, want := transcriptOf(messages(t, store, 1)), "assistant:report 1|"; got != want {
		t.Fatalf("history = %q, want %q", got, want)
	}
}

// While a reply of this server is being followed, a re-read leaves the
// transcript to that follow: nothing is stored twice.
func TestEngine_CatchUpStaysOutOfAReplyInProgress(t *testing.T) {
	store, engine, platform := newEngine(t)
	engine.WithCatchUpEvery(0)
	ctx := context.Background()
	release := holdReplies(t, platform)
	if _, err := engine.Send(ctx, 1, "first"); err != nil {
		t.Fatal(err)
	}
	_, before := platform.counts()
	engine.CatchUp(ctx, 1)
	if _, after := platform.counts(); after != before {
		t.Fatalf("catch-up looked at the session while a reply was in progress")
	}
	release()
	engine.Wait()
	if got, want := transcriptOf(messages(t, store, 1)), "user:first|assistant:re: first|"; got != want {
		t.Fatalf("history = %q, want %q", got, want)
	}
}

// A conversation with no session yet has nothing to catch up on and asks the
// platform nothing.
func TestEngine_CatchUpWithoutASession(t *testing.T) {
	_, engine, platform := newEngine(t)
	engine.WithCatchUpEvery(0)
	engine.CatchUp(context.Background(), 1)
	if reads, stateReads := platform.counts(); reads != 0 || stateReads != 0 {
		t.Fatalf("reads = %d, state reads = %d; want no platform calls", reads, stateReads)
	}
}
