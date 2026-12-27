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

// A saturated window says so. Losing the beginning of a trial silently is what
// made the first round of this instrumentation unreadable, so the count of
// what the cap pushed out is kept beside the events and goes when they go.
func TestDiagnosticsCountWhatTheCapPushedOut(t *testing.T) {
	base := time.Unix(1_800_000_000, 0)
	d := chat.NewDiagnosticsWithClock(func() time.Time { return base })

	if d.Dropped(1) != 0 {
		t.Fatal("nothing recorded yet, so nothing was dropped")
	}
	for i := 0; i < chat.DiagnosticsPerUserCap+30; i++ {
		d.Record(1, []chat.DiagnosticEvent{{At: at(base, time.Duration(i)*time.Millisecond), Kind: "pointer_down", Surface: "text"}})
	}
	if got := d.Dropped(1); got != 30 {
		t.Fatalf("dropped = %d, want the 30 past the cap", got)
	}
	if d.Dropped(2) != 0 {
		t.Fatal("another user's count must not move")
	}

	d.Clear(1)
	if d.Dropped(1) != 0 {
		t.Fatal("clearing a user forgets what was dropped from it too")
	}
}

// Ageing out is not dropping: those events had their two hours. Counting them
// would make every long-open screen look like a saturated one.
func TestDiagnosticsDoNotCountAgeingOutAsDropped(t *testing.T) {
	base := time.Unix(1_800_000_000, 0)
	now := base
	d := chat.NewDiagnosticsWithClock(func() time.Time { return now })

	d.Record(1, []chat.DiagnosticEvent{{At: at(base, 0), Kind: "pointer_down", Surface: "text"}})
	now = base.Add(2 * chat.DiagnosticsRetention)
	if len(d.Events(1)) != 0 {
		t.Fatal("the event is past the window")
	}
	if got := d.Dropped(1); got != 0 {
		t.Fatalf("dropped = %d, want 0 — it aged out rather than being pushed out", got)
	}
}

// The zone bucket and the surfaces added for the second round are part of the
// closed vocabulary too — a coordinate or a free word in either is refused.
func TestDiagnosticsZonesAndSurfacesAreClosed(t *testing.T) {
	base := time.Unix(1_800_000_000, 0)
	d := chat.NewDiagnosticsWithClock(func() time.Time { return base })
	stamp := base.UnixMilli()

	for _, e := range []chat.DiagnosticEvent{
		{At: stamp, Kind: "pointer_down", Surface: "text", Zone: "x=412,y=908"},
		{At: stamp, Kind: "pointer_down", Surface: "text", Zone: "below_12dp"},
		{At: stamp, Kind: "pointer_down", Surface: "composer"},
	} {
		if e.Valid() {
			t.Fatalf("%+v was accepted, want refused", e)
		}
		if kept := d.Record(1, []chat.DiagnosticEvent{e}); kept != 0 {
			t.Fatalf("%+v stored %d, want 0", e, kept)
		}
	}

	for _, e := range []chat.DiagnosticEvent{
		{At: stamp, Kind: "pointer_down", Surface: "my_bubble", Zone: "text"},
		{At: stamp, Kind: "pointer_down", Surface: "queued_bubble", Zone: "inside"},
		{At: stamp, Kind: "pointer_down", Surface: "avatar", Zone: "outside"},
		{At: stamp, Kind: "pointer_down", Surface: "list_end_button", Zone: "chip"},
		{At: stamp, Kind: "pointer_down", Surface: "list", Zone: "below_8dp"},
		{At: stamp, Kind: "pointer_down", Surface: "bubble", Zone: "rule"},
		{At: stamp, Kind: "pointer_down", Surface: "link", Zone: "below_24dp", Target: "0123abcd"},
	} {
		if !e.Valid() {
			t.Fatalf("%+v was refused, want accepted", e)
		}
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
