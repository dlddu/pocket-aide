package chat

import (
	"net/http"
	"strings"
	"testing"
)

// PRD-1 AC1 (2026-12-01 개정): only a session that is gone (404) ends a
// follow at once. Every other refusal of the read is ridden out until the
// outage window closes, so an answer is not lost to a refusal that may pass.
func TestTransientRead(t *testing.T) {
	for _, status := range []int{0, 401, 403, 408, 409, 413, 429, 500, 502} {
		if !transientRead(status) {
			t.Fatalf("status %d ended the follow at once, want it ridden out", status)
		}
	}
	if transientRead(http.StatusNotFound) {
		t.Fatal("a missing session was ridden out, want the follow to end at once")
	}
}

// The transcript arrives in arbitrary pieces; marker lines split across
// reads still frame exactly one turn, and text outside it is not the reply.
func TestTurnFollowerAcrossSplitReads(t *testing.T) {
	transcript := "[session-platform: plugin skills refreshed]\n" +
		"\x1esession-platform input seq=4 at=x\nhello\n\x1esession-platform output seq=4\n" +
		"device code: ABCD\nanswer\n" +
		"\x1esession-platform end seq=4 status=ok at=x\n" +
		"\x1esession-platform input seq=5 at=x\nlater\n"
	for size := 1; size <= len(transcript); size++ {
		f := &turnFollower{base: 100}
		var emitted strings.Builder
		done := false
		for i := 0; i < len(transcript) && !done; i += size {
			end := min(i+size, len(transcript))
			done = f.feed([]byte(transcript[i:end]), func(s string) { emitted.WriteString(s) })
		}
		if !done {
			t.Fatalf("chunk %d: the turn never ended", size)
		}
		if got := f.reply.String(); got != "device code: ABCD\nanswer\n" || emitted.String() != got {
			t.Fatalf("chunk %d: reply %q emitted %q", size, got, emitted.String())
		}
		wantEnd := int64(100 + strings.Index(transcript, "\x1esession-platform input seq=5"))
		if f.end != wantEnd || f.startedAt != int64(100+strings.Index(transcript, "\x1esession-platform input seq=4")) {
			t.Fatalf("chunk %d: end %d startedAt %d", size, f.end, f.startedAt)
		}
	}
}
