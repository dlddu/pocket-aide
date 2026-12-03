package chat_test

import (
	"testing"
	"time"

	"github.com/dlddu/pocket-aide/backend/internal/chat"
)

func at(base time.Time, d time.Duration) int64 { return base.Add(d).UnixMilli() }

// The buffer keeps one user's recent events, oldest first, and keeps them
// apart from everybody else's.
func TestDiagnosticsAreScopedToOneUser(t *testing.T) {
	base := time.Unix(1_800_000_000, 0)
	now := base
	d := chat.NewDiagnosticsWithClock(func() time.Time { return now })

	d.Record(1, []chat.DiagnosticEvent{
		{At: at(base, 0), Kind: "pointer_down", Surface: "list", BubbleHeight: "gt_2vp"},
		{At: at(base, time.Millisecond), Kind: "pointer_down", Surface: "bubble"},
	})
	d.Record(2, []chat.DiagnosticEvent{{At: at(base, 0), Kind: "pointer_down", Surface: "text"}})

	one := d.Events(1)
	if len(one) != 2 || one[0].Surface != "list" || one[1].Surface != "bubble" {
		t.Fatalf("user 1 = %+v, want list then bubble", one)
	}
	if two := d.Events(2); len(two) != 1 || two[0].Surface != "text" {
		t.Fatalf("user 2 = %+v, want its own single event", two)
	}
	if none := d.Events(3); len(none) != 0 {
		t.Fatalf("a user who recorded nothing = %+v, want empty", none)
	}

	d.Clear(1)
	if len(d.Events(1)) != 0 || len(d.Events(2)) != 1 {
		t.Fatal("clearing one user must not touch another")
	}
}

// Events age out, so the buffer is a debugging aid for the trial just run and
// not a log that accumulates.
func TestDiagnosticsAgeOut(t *testing.T) {
	base := time.Unix(1_800_000_000, 0)
	now := base
	d := chat.NewDiagnosticsWithClock(func() time.Time { return now })

	d.Record(1, []chat.DiagnosticEvent{
		{At: at(base, 0), Kind: "pointer_down", Surface: "text"},
		{At: at(base, chat.DiagnosticsRetention-time.Minute), Kind: "pointer_up", Surface: "text"},
	})
	if len(d.Events(1)) != 2 {
		t.Fatal("both events are fresh at first")
	}

	// Past the window for the first one only.
	now = base.Add(chat.DiagnosticsRetention + time.Second)
	left := d.Events(1)
	if len(left) != 1 || left[0].Kind != "pointer_up" {
		t.Fatalf("after the window = %+v, want only the newer event", left)
	}

	now = base.Add(2 * chat.DiagnosticsRetention)
	if len(d.Events(1)) != 0 {
		t.Fatal("everything older than the window is gone")
	}
}

// Past the per-user cap the oldest go, so a screen left open cannot push the
// events of the gesture being chased out of reach — the newest are the ones
// just made.
func TestDiagnosticsKeepTheNewestUpToTheCap(t *testing.T) {
	base := time.Unix(1_800_000_000, 0)
	d := chat.NewDiagnosticsWithClock(func() time.Time { return base })

	for i := 0; i < chat.DiagnosticsPerUserCap+30; i++ {
		d.Record(1, []chat.DiagnosticEvent{{At: at(base, time.Duration(i)*time.Millisecond), Kind: "pointer_down", Surface: "text"}})
	}
	got := d.Events(1)
	if len(got) != chat.DiagnosticsPerUserCap {
		t.Fatalf("kept %d, want the cap %d", len(got), chat.DiagnosticsPerUserCap)
	}
	if got[0].At != at(base, 30*time.Millisecond) {
		t.Fatalf("oldest kept = %d, want the 31st recorded", got[0].At)
	}
}

// The vocabulary is closed. A field that could carry a message, an address or
// a clipboard is either an enum the server owns or a hex digest — so there is
// nowhere for content to land.
func TestDiagnosticsRefuseAnythingButTheKnownVocabulary(t *testing.T) {
	base := time.Unix(1_800_000_000, 0)
	d := chat.NewDiagnosticsWithClock(func() time.Time { return base })
	stamp := base.UnixMilli()

	for _, e := range []chat.DiagnosticEvent{
		{At: stamp, Kind: "message_text", Surface: "text"},
		{At: stamp, Kind: "pointer_down", Surface: "답의 본문 전체"},
		{At: stamp, Kind: "pointer_down", Surface: "text", Travel: "열두 줄"},
		{At: stamp, Kind: "pointer_down", Surface: "text", Duration: "오래"},
		{At: stamp, Kind: "pointer_down", Surface: "text", Reason: "secret=abc"},
		{At: stamp, Kind: "pointer_down", Surface: "text", Target: "https://github.com/x"},
		{At: stamp, Kind: "pointer_down", Surface: "text", Target: "ABCDEF12"},          // uppercase is not hex here
		{At: stamp, Kind: "pointer_down", Surface: "text", Target: "0123456789abcdef0"}, // one too long
	} {
		if e.Valid() {
			t.Fatalf("%+v was accepted, want refused", e)
		}
		if kept := d.Record(1, []chat.DiagnosticEvent{e}); kept != 0 {
			t.Fatalf("%+v stored %d, want 0", e, kept)
		}
	}

	ok := chat.DiagnosticEvent{At: stamp, Kind: "system_open", Surface: "link", Target: "0123456789abcdef", Ok: new(bool), Reason: "activity_not_found"}
	if !ok.Valid() {
		t.Fatalf("%+v was refused, want accepted", ok)
	}
	if kept := d.Record(1, []chat.DiagnosticEvent{ok}); kept != 1 {
		t.Fatalf("valid event stored %d, want 1", kept)
	}
}
