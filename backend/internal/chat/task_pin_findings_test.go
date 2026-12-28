package chat_test

import (
	"fmt"
	"slices"
	"testing"

	"github.com/dlddu/pocket-aide/backend/internal/chat"
)

const (
	pinInstall = "00000000000000aa"
	pinBase    = int64(1_800_000_000_000)
	vmA        = "aaaaaaaa"
	vmB        = "bbbbbbbb"
)

func pinID(n int) string { return fmt.Sprintf("%012x", n) }

func pinIDs(ns ...int) []string {
	out := []string{}
	for _, n := range ns {
		out = append(out, pinID(n))
	}
	return out
}

var (
	oldSession = pinID(0xa01)
	newSession = pinID(0xa02)
)

// pinHistory numbers and times events the way one device does.
type pinHistory struct {
	events []chat.TaskPinEvent
	at     int64
}

func (h *pinHistory) add(e chat.TaskPinEvent) *pinHistory {
	h.at += 5000
	e.Install, e.Process = pinInstall, "cccccccc"
	e.Seq, e.At = int64(len(h.events)+1), pinBase+h.at
	if e.VM == "" {
		e.VM = vmA
	}
	if !e.Valid() {
		panic(fmt.Sprintf("the test made an event the server would refuse: %+v", e))
	}
	h.events = append(h.events, e)
	return h
}

func (h *pinHistory) toggle(vm, action string, target int, before, after []string) *pinHistory {
	h.add(chat.TaskPinEvent{Kind: "pin_toggled", VM: vm, Session: oldSession, Action: action, Target: pinID(target), Before: before, After: after})
	return h.add(chat.TaskPinEvent{
		Kind: "store_write", Source: "toggle_task_pin", VM: vm, Session: oldSession, Action: action,
		Target: pinID(target), Before: before, After: after, Stored: after, Ok: boolRef(true),
	})
}

func (h *pinHistory) refreshed(vm string, stored, shown []string) *pinHistory {
	return h.add(chat.TaskPinEvent{Kind: "list_refreshed", Source: "load_tasks", VM: vm, Session: oldSession, Stored: stored, Shown: shown})
}

func boolRef(b bool) *bool { return &b }

func (h *pinHistory) find(kind string) *chat.TaskPinFinding {
	for _, f := range chat.TaskPinFindings(h.events) {
		if f.Kind == kind {
			return &f
		}
	}
	return nil
}

func (h *pinHistory) suspected() []chat.TaskPinFinding {
	out := []chat.TaskPinFinding{}
	for _, f := range chat.TaskPinFindings(h.events) {
		if f.Level == chat.TaskPinSuspectedLoss {
			out = append(out, f)
		}
	}
	return out
}

func fourPinned() *pinHistory {
	h := &pinHistory{}
	for n := 1; n <= 4; n++ {
		before := []int{}
		for i := 1; i < n; i++ {
			before = append(before, i)
		}
		h.toggle(vmA, "pin", n, pinIDs(before...), pinIDs(append(before, n)...))
	}
	return h.refreshed(vmA, pinIDs(1, 2, 3, 4), pinIDs(1, 2, 3, 4))
}

// Pinning, unpinning and quick successive taps that each start from the last
// one's result are the ordinary life of the list.
func TestOrdinaryPinningRaisesNoSuspicion(t *testing.T) {
	h := fourPinned().
		toggle(vmA, "unpin", 2, pinIDs(1, 2, 3, 4), pinIDs(1, 3, 4)).
		toggle(vmA, "unpin", 4, pinIDs(1, 3, 4), pinIDs(1, 3)).
		refreshed(vmA, pinIDs(1, 3), pinIDs(1, 3))
	if got := h.suspected(); len(got) != 0 {
		t.Fatalf("suspected = %+v, want none", got)
	}
	if f := h.find("unpinned_by_user"); f == nil || f.Level != chat.TaskPinExplained {
		t.Fatalf("unpin = %+v, want it named as explained", f)
	}
}

// The reported shape: several pinned, one left. A second view model holding an
// older list writes over the newer one.
func TestAStaleViewModelOverwritingFourPinsWithOneIsCaught(t *testing.T) {
	h := fourPinned().
		add(chat.TaskPinEvent{Kind: "pin_toggled", VM: vmB, Session: oldSession, Action: "pin", Target: pinID(1), Before: pinIDs(), After: pinIDs(1)}).
		add(chat.TaskPinEvent{
			Kind: "store_write", Source: "toggle_task_pin", VM: vmB, Session: oldSession, Action: "pin", Target: pinID(1),
			Before: pinIDs(1, 2, 3, 4), After: pinIDs(1), Stored: pinIDs(1), Ok: boolRef(true),
		})
	f := h.find("overwrite_dropped_pins")
	if f == nil || f.Level != chat.TaskPinSuspectedLoss || !slices.Equal(f.Tasks, pinIDs(2, 3, 4)) {
		t.Fatalf("finding = %+v, want 2,3,4 dropped", f)
	}
	if f.VM != vmB || f.OtherVM != vmA || f.Source != "toggle_task_pin" {
		t.Fatalf("finding = %+v, want it to name both view models and the call site", f)
	}
	if again := h.find("stored_pins_missing"); again != nil {
		t.Fatalf("the same loss was reported twice: %+v", again)
	}
}

// Unpinning one task must not excuse others that went with it.
func TestAnUnpinThatTakesOthersWithItIsCaught(t *testing.T) {
	h := fourPinned().toggle(vmA, "unpin", 1, pinIDs(1, 2, 3, 4), pinIDs(2))
	if f := h.find("overwrite_dropped_pins"); f == nil || !slices.Equal(f.Tasks, pinIDs(3, 4)) {
		t.Fatalf("finding = %+v, want 3 and 4", f)
	}
}

// A write that never reached the disk shows up as the next process reading
// less than the last one stored.
func TestPinsGoneAfterARestartAreCaughtAtTheRead(t *testing.T) {
	h := fourPinned().
		add(chat.TaskPinEvent{Kind: "view_model_created", VM: vmB}).
		add(chat.TaskPinEvent{Kind: "store_read", Source: "load_tasks", VM: vmB, Session: oldSession, After: pinIDs(1), Ok: boolRef(true)}).
		refreshed(vmB, pinIDs(1), pinIDs(1))
	got := h.suspected()
	if len(got) != 1 || got[0].Kind != "stored_pins_missing" || !slices.Equal(got[0].Tasks, pinIDs(2, 3, 4)) {
		t.Fatalf("suspected = %+v, want one stored_pins_missing of 2,3,4", got)
	}
}

func TestARestartThatReadsEverythingBackIsQuiet(t *testing.T) {
	h := fourPinned().
		add(chat.TaskPinEvent{Kind: "view_model_created", VM: vmB}).
		add(chat.TaskPinEvent{Kind: "store_read", Source: "load_tasks", VM: vmB, Session: oldSession, After: pinIDs(1, 2, 3, 4), Ok: boolRef(true)}).
		add(chat.TaskPinEvent{Kind: "session_changed", VM: vmB, Session: oldSession, After: pinIDs(1, 2, 3, 4)}).
		add(chat.TaskPinEvent{Kind: "screen_entered", VM: vmB, Session: oldSession, After: pinIDs(1, 2, 3, 4)}).
		refreshed(vmB, pinIDs(1, 2, 3, 4), pinIDs(1, 2, 3, 4))
	if got := chat.TaskPinFindings(h.events); len(got) != 0 {
		t.Fatalf("findings = %+v, want none", got)
	}
}

func TestAReadThatFailedIsNotReadAsNoPins(t *testing.T) {
	h := fourPinned().add(chat.TaskPinEvent{
		Kind: "store_read", Source: "load_tasks", VM: vmB, Session: oldSession, After: pinIDs(), Ok: boolRef(false), Reason: "unreadable",
	})
	got := h.suspected()
	if len(got) != 1 || got[0].Kind != "read_failed" || got[0].Reason != "unreadable" {
		t.Fatalf("suspected = %+v, want one read_failed", got)
	}
}

// A new manager session starts with its own pins. That is the design, so it is
// a difference — and it names the tasks still listed without their mark.
func TestASessionSwitchIsADifferenceAndNotALoss(t *testing.T) {
	for name, previous := range map[string]string{"in one process": oldSession, "across a restart": ""} {
		before := pinIDs(1, 2, 3, 4)
		if previous == "" {
			before = nil
		}
		h := fourPinned().add(chat.TaskPinEvent{
			Kind: "session_changed", VM: vmB, PreviousSession: previous, Session: newSession,
			Before: before, After: pinIDs(1), Carried: pinIDs(2, 3),
		})
		if got := h.suspected(); len(got) != 0 {
			t.Fatalf("%s: suspected = %+v, want none", name, got)
		}
		f := h.find("session_switch_difference")
		if f == nil || f.Level != chat.TaskPinDifference || f.PreviousSession != oldSession || f.Session != newSession {
			t.Fatalf("%s: finding = %+v, want old → new", name, f)
		}
		if !slices.Equal(f.Tasks, pinIDs(2, 3, 4)) || !slices.Equal(f.Carried, pinIDs(2, 3)) {
			t.Fatalf("%s: finding = %+v, want 2,3,4 left behind and 2,3 still listed", name, f)
		}
	}
}

// The order the app really writes after a restart: the read comes first, and it
// must not make the new session look like the one the app was already on.
func TestARestartIntoANewSessionStillNamesTheOldOne(t *testing.T) {
	h := fourPinned().
		add(chat.TaskPinEvent{Kind: "view_model_created", VM: vmB, After: pinIDs()}).
		add(chat.TaskPinEvent{Kind: "screen_entered", VM: vmB, After: pinIDs()}).
		add(chat.TaskPinEvent{Kind: "store_read", Source: "load_tasks", VM: vmB, Session: newSession, After: pinIDs(1), Ok: boolRef(true)}).
		add(chat.TaskPinEvent{Kind: "session_changed", VM: vmB, Session: newSession, After: pinIDs(1), Carried: pinIDs(2, 3)})
	f := h.find("session_switch_difference")
	if f == nil || f.PreviousSession != oldSession || !slices.Equal(f.Tasks, pinIDs(2, 3, 4)) || !slices.Equal(f.Carried, pinIDs(2, 3)) {
		t.Fatalf("finding = %+v, want old → new with 2,3 still listed unmarked", f)
	}
	if got := h.suspected(); len(got) != 0 {
		t.Fatalf("suspected = %+v, want none", got)
	}
}

// What a failed write asked for was never stored, so its absence later is not
// a second loss.
func TestAFailedWriteDoesNotBecomeWhatIsStored(t *testing.T) {
	h := fourPinned().
		add(chat.TaskPinEvent{
			Kind: "store_write", Source: "toggle_task_pin", Session: oldSession, Action: "pin", Target: pinID(5),
			Before: pinIDs(1, 2, 3, 4), After: pinIDs(1, 2, 3, 4, 5), Ok: boolRef(false), Reason: "error",
		}).
		refreshed(vmA, pinIDs(1, 2, 3, 4), pinIDs(1, 2, 3, 4))
	got := h.suspected()
	if len(got) != 1 || got[0].Kind != "write_failed" {
		t.Fatalf("suspected = %+v, want the failed write alone", got)
	}
}

// A pin the filter hides, or whose task the list left out for a while, is
// still stored and still pinned.
func TestHiddenAndAbsentPinsAreExplained(t *testing.T) {
	h := fourPinned().
		add(chat.TaskPinEvent{
			Kind: "list_refreshed", Source: "narrow_tasks", Session: oldSession,
			Stored: pinIDs(1, 2, 3, 4), Shown: pinIDs(1, 2, 3, 4), Hidden: pinIDs(2), Absent: pinIDs(3),
		}).
		add(chat.TaskPinEvent{
			Kind: "list_drawn", Source: "task_panel", Session: oldSession,
			Stored: pinIDs(1, 2, 3, 4), Shown: pinIDs(1, 4), Hidden: pinIDs(2), Absent: pinIDs(3),
		})
	if got := h.suspected(); len(got) != 0 {
		t.Fatalf("suspected = %+v, want none", got)
	}
	if f := h.find("hidden_by_filter"); f == nil || !slices.Equal(f.Tasks, pinIDs(2)) {
		t.Fatalf("hidden = %+v, want 2", f)
	}
	if f := h.find("absent_from_list"); f == nil || f.ResolvedAt != 0 {
		t.Fatalf("absent = %+v, want 3 still away", f)
	}
	h.refreshed(vmA, pinIDs(1, 2, 3, 4), pinIDs(1, 2, 3, 4))
	if f := h.find("absent_from_list"); f == nil || f.ResolvedAt == 0 {
		t.Fatalf("absent = %+v, want it back", f)
	}
}

func TestStoredAndShownDisagreeing(t *testing.T) {
	h := fourPinned().refreshed(vmB, pinIDs(1, 2, 3, 4), pinIDs(1))
	f := h.find("stored_shown_mismatch")
	if f == nil || !slices.Equal(f.Tasks, pinIDs(2, 3, 4)) || f.OtherVM != vmA {
		t.Fatalf("finding = %+v, want 2,3,4 with the writer named", f)
	}
	h.refreshed(vmB, pinIDs(1, 2, 3, 4), pinIDs(1))
	if f := h.find("stored_shown_mismatch"); f.Count != 2 || f.LastAt <= f.At {
		t.Fatalf("finding = %+v, want one finding seen twice", f)
	}
}

// A frame that trails the state by a moment is not a mismatch; one that stays
// wrong is.
func TestADrawnMismatchHasToSettle(t *testing.T) {
	late := chat.TaskPinEvent{Kind: "list_drawn", Source: "task_panel", Session: oldSession, Stored: pinIDs(1, 2, 3, 4), Shown: pinIDs(1)}
	h := fourPinned().add(late)
	if f := h.find("stored_drawn_mismatch"); f == nil || !slices.Equal(f.Tasks, pinIDs(2, 3, 4)) {
		t.Fatalf("finding = %+v, want 2,3,4", f)
	}
	h.at -= 4900
	caught := late
	caught.Shown = pinIDs(1, 2, 3, 4)
	h.add(caught)
	if f := h.find("stored_drawn_mismatch"); f != nil {
		t.Fatalf("finding = %+v, want none once the next frame caught up", f)
	}
}

func TestPinsOfAnEvictedSessionAreNamed(t *testing.T) {
	h := fourPinned().add(chat.TaskPinEvent{
		Kind: "store_write", Source: "toggle_task_pin", Session: newSession, Action: "pin", Target: pinID(9),
		Before: pinIDs(), After: pinIDs(9), Stored: pinIDs(9), Evicted: []string{oldSession}, Ok: boolRef(true),
	})
	f := h.find("session_evicted")
	if f == nil || f.PreviousSession != oldSession || len(f.Tasks) != 4 {
		t.Fatalf("finding = %+v, want the old session's four pins", f)
	}
}

// With events missing, the unpin that explains a smaller list may be one of
// them, so the gap is reported and no loss is claimed across it.
func TestAGapIsReportedInsteadOfALoss(t *testing.T) {
	h := fourPinned()
	h.refreshed(vmA, pinIDs(1), pinIDs(1))
	h.events[len(h.events)-1].Seq += 3
	if got := h.suspected(); len(got) != 0 {
		t.Fatalf("suspected = %+v, want none across a gap", got)
	}
	if h.find("history_gap") == nil {
		t.Fatal("the gap itself has to be visible")
	}
}

func TestTwoDevicesAreReadApart(t *testing.T) {
	h := fourPinned()
	other := (&pinHistory{at: h.at}).refreshed(vmB, pinIDs(1), pinIDs(1)).events
	other[0].Install = "00000000000000bb"
	if got := chat.TaskPinFindings(append(h.events, other...)); len(got) != 0 {
		t.Fatalf("findings = %+v, want none", got)
	}
}
