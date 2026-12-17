package chat_test

import (
	"context"
	"testing"

	"github.com/dlddu/pocket-aide/backend/internal/chat"
)

// What this file pins is the order the history is read back in, and where a
// mid-turn request can and cannot be placed within it (PRD-AI채팅.AC1).
//
// The platform frames a turn and nothing inside it: the session output carries
// `input seq=N`, `output seq=N` and `end seq=N` and no delimiter between the
// records written between them (session-platform codex_stream.go writeLine
// appends a trailing newline but leaves an agent_message's own newlines alone,
// and claude_stream.go strips the marker sentinel from all content so none can
// appear in band). So a turn boundary is a boundary this server can point at,
// and a boundary between two confirmed pieces of one turn's answer is not —
// which is what these tests record, rather than a shape we chose.

// The reconnect guarantee: the history is ascending by id and reading it again
// returns the same sequence. Nothing about a reply being long, interrupted or
// steered changes the order a later reader sees, because the order is the ids
// and the ids are assigned when the rows are written.
func TestEngine_HistoryIsAscendingByIDAndARereadRepeatsIt(t *testing.T) {
	store, engine, _ := newEngine(t)
	ctx := context.Background()
	if _, err := engine.Send(ctx, 1, "머지해줘"); err != nil {
		t.Fatal(err)
	}
	engine.Wait()
	if _, err := engine.Send(ctx, 1, "배포도"); err != nil {
		t.Fatal(err)
	}
	engine.Wait()

	first := messages(t, store, 1)
	if len(first) != 4 {
		t.Fatalf("history = %q, want two turns", transcriptOf(first))
	}
	for i := 1; i < len(first); i++ {
		if first[i].ID <= first[i-1].ID {
			t.Fatalf("ids = %v, want strictly ascending", idsOf(first))
		}
	}
	// A reconnect is this same read: same rows, same order, no dependence on
	// anything the server kept in memory.
	second := messages(t, store, 1)
	if transcriptOf(second) != transcriptOf(first) {
		t.Fatalf("reread = %q, want the first read %q", transcriptOf(second), transcriptOf(first))
	}
	if got, want := idsOf(second), idsOf(first); !sameIDs(got, want) {
		t.Fatalf("reread ids = %v, want %v", got, want)
	}
}

// A request the running turn accepted is stored as sent, and the turn's whole
// answer arrives afterwards as one row — so the request sits above all of it,
// including the part the session had already produced.
//
// This is the limit of the current platform API rather than a decision: the
// answer this turn confirmed before the request is not separable from the part
// after it, because nothing in the session output says where one record ends
// and the next begins. The test exists so the shape is written down, and so
// that whatever makes an intra-turn boundary available has to change it.
func TestEngine_AnAppliedMidTurnRequestHasNoConfirmedBoundaryToSitBetween(t *testing.T) {
	store, engine, platform := newEngine(t)
	platform.hold = make(chan struct{})
	platform.steerApplies = true
	defer func() {
		if platform.hold != nil {
			close(platform.hold)
		}
	}()
	ctx := context.Background()
	if _, err := engine.Send(ctx, 1, "머지해줘"); err != nil {
		t.Fatal(err)
	}
	sent, queued, err := engine.Queue(ctx, 1, "승인 완료")
	if err != nil {
		t.Fatal(err)
	}
	if queued != nil {
		t.Fatalf("queued = %+v, want the running turn to have taken it", queued)
	}
	if sent.Content != "승인 완료" {
		t.Fatalf("sent = %+v, want the request that was applied", sent)
	}

	close(platform.hold)
	platform.hold = nil
	engine.Wait()

	got := messages(t, store, 1)
	if transcriptOf(got) != "user:머지해줘|user:승인 완료|assistant:re: 머지해줘|" {
		t.Fatalf("history = %q, want the request above the turn's one reply", transcriptOf(got))
	}
	// One row for the answer is the point: there is no second reply row because
	// there is no boundary to split it at.
	replies := 0
	for _, m := range got {
		if m.Role == "assistant" {
			replies++
		}
	}
	if replies != 1 {
		t.Fatalf("assistant rows = %d, want the turn's answer stored once", replies)
	}
}

// Where a turn boundary does exist the order is already the one the user asked
// for: the reply the request came after, then the request, then the reply it
// changed. A refused mid-turn delivery becomes the waiting message, and that
// message's turn is its own — so its request and answer are their own rows.
func TestEngine_AQueuedRequestSitsBetweenTheRepliesItCameBetween(t *testing.T) {
	store, engine, platform := newEngine(t)
	platform.hold = make(chan struct{})
	ctx := context.Background()
	if _, err := engine.Send(ctx, 1, "머지해줘"); err != nil {
		t.Fatal(err)
	}
	_, queued, err := engine.Queue(ctx, 1, "승인 완료")
	if err != nil {
		t.Fatal(err)
	}
	if queued == nil {
		t.Fatal("queued = nil, want the refused request to be waiting")
	}

	// Closing is enough to release the held replies. The field itself is read
	// by the fake from the turn's own goroutine, so writing nil over it here is
	// a data race (-race catches it) and nothing needs that write.
	close(platform.hold)
	engine.Wait()

	got := messages(t, store, 1)
	want := "user:머지해줘|assistant:re: 머지해줘|user:승인 완료|assistant:re: 승인 완료|"
	if transcriptOf(got) != want {
		t.Fatalf("history = %q, want %q", transcriptOf(got), want)
	}
	for i := 1; i < len(got); i++ {
		if got[i].ID <= got[i-1].ID {
			t.Fatalf("ids = %v, want strictly ascending", idsOf(got))
		}
	}
}

func idsOf(msgs []chat.Message) []int64 {
	out := make([]int64, 0, len(msgs))
	for _, m := range msgs {
		out = append(out, m.ID)
	}
	return out
}

func sameIDs(a, b []int64) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}
