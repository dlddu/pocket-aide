package chat

import (
	"slices"
	"sort"
	"strings"
)

// What a finding claims. Only TaskPinSuspectedLoss says pins went missing that
// nobody took off; the other two exist so the ordinary reasons a pin is not on
// screen are named instead of being mistaken for it.
const (
	TaskPinSuspectedLoss = "suspected_loss"
	TaskPinDifference    = "difference"
	TaskPinExplained     = "explained"
)

// taskPinSettleMillis is how long a drawn frame may trail the settings. The
// screen draws the frame after the state changes, so a mismatch followed by
// another draw this soon was the frame catching up.
const taskPinSettleMillis = 2000

// TaskPinFinding is one thing the history shows, pointing at the event that
// shows it. The same thing seen again raises Count and moves LastAt.
type TaskPinFinding struct {
	Level           string   `json:"level"`
	Kind            string   `json:"kind"`
	At              int64    `json:"at"`
	LastAt          int64    `json:"last_at"`
	Count           int      `json:"count"`
	Install         string   `json:"install"`
	Seq             int64    `json:"seq"`
	Session         string   `json:"session,omitempty"`
	PreviousSession string   `json:"previous_session,omitempty"`
	Tasks           []string `json:"tasks"`
	Carried         []string `json:"carried,omitempty"`
	VM              string   `json:"vm"`
	OtherVM         string   `json:"other_vm,omitempty"`
	Source          string   `json:"source,omitempty"`
	Reason          string   `json:"reason,omitempty"`
	ResolvedAt      int64    `json:"resolved_at,omitempty"`
}

// TaskPinFindings reads a user's history and names where the pins that were
// set, stored, read and shown stopped agreeing. It changes nothing: a
// suspicion is reported, never repaired.
//
// Each install is read on its own, in the order that device wrote. Pins are
// per device, so two phones holding different ones is not a finding.
func TaskPinFindings(events []TaskPinEvent) []TaskPinFinding {
	byInstall := map[string][]TaskPinEvent{}
	for _, e := range events {
		byInstall[e.Install] = append(byInstall[e.Install], e)
	}
	out := []TaskPinFinding{}
	for _, own := range byInstall {
		sort.SliceStable(own, func(i, j int) bool { return own[i].Seq < own[j].Seq })
		a := taskPinAnalysis{
			known:  map[string][]string{},
			writer: map[string]string{},
			index:  map[string]int{},
		}
		for i, e := range own {
			a.step(e, own[i+1:])
		}
		for _, f := range a.found {
			out = append(out, *f)
		}
	}
	sort.SliceStable(out, func(i, j int) bool {
		if out[i].At != out[j].At {
			return out[i].At < out[j].At
		}
		if out[i].Install != out[j].Install {
			return out[i].Install < out[j].Install
		}
		return out[i].Seq < out[j].Seq
	})
	return out
}

type taskPinAnalysis struct {
	lastSeq     int64
	lastSession string
	// known is what the settings were last seen to hold for a session, and
	// writer the view model that last wrote there.
	known  map[string][]string
	writer map[string]string
	found  []*TaskPinFinding
	index  map[string]int
}

func (a *taskPinAnalysis) step(e TaskPinEvent, rest []TaskPinEvent) {
	if a.lastSeq > 0 && e.Seq > a.lastSeq+1 {
		// An unpin may be among the missing events, so nothing before the gap
		// can be held against what comes after it.
		a.add(e, TaskPinDifference, "history_gap", nil)
		a.known = map[string][]string{}
		a.writer = map[string]string{}
	}
	a.lastSeq = e.Seq

	if e.Truncated {
		delete(a.known, e.Session)
	} else {
		switch e.Kind {
		case "store_write":
			a.write(e)
		case "store_read":
			a.read(e)
		case "session_changed":
			a.sessionChanged(e)
		case "list_refreshed":
			a.refreshed(e)
		case "list_drawn":
			a.drawn(e, rest)
		}
	}
	// Not on a read: the app reads a new session's pins before it says it moved
	// there, and the move has to be compared with where it came from.
	if e.Session != "" && e.Kind != "store_read" {
		a.lastSession = e.Session
	}
}

func (a *taskPinAnalysis) write(e TaskPinEvent) {
	a.stored(e, e.Before)
	asked := e.Before
	if e.Action == "unpin" {
		asked = without(e.Before, []string{e.Target})
	}
	if dropped := without(asked, e.After); len(dropped) > 0 {
		f := a.add(e, TaskPinSuspectedLoss, "overwrite_dropped_pins", dropped)
		if w := a.writer[e.Session]; w != "" && w != e.VM {
			f.OtherVM = w
		}
	}
	if e.Action == "unpin" && slices.Contains(e.Before, e.Target) {
		a.add(e, TaskPinExplained, "unpinned_by_user", []string{e.Target})
	}
	if e.Ok != nil && !*e.Ok {
		a.add(e, TaskPinSuspectedLoss, "write_failed", e.After)
	} else if e.Stored != nil && !sameIDs(e.Stored, e.After) {
		a.add(e, TaskPinSuspectedLoss, "write_not_kept", difference(e.After, e.Stored))
	}
	for _, session := range e.Evicted {
		// The device keeps the pins of a limited number of sessions, so this is
		// the design at work — and still the end of those pins.
		f := a.add(e, TaskPinDifference, "session_evicted", a.known[session])
		f.PreviousSession = session
		delete(a.known, session)
	}
	switch {
	case e.Stored != nil:
		a.known[e.Session] = e.Stored
	case e.Ok == nil || *e.Ok:
		a.known[e.Session] = e.After
	}
	a.writer[e.Session] = e.VM
}

func (a *taskPinAnalysis) read(e TaskPinEvent) {
	if e.Ok != nil && !*e.Ok {
		a.add(e, TaskPinSuspectedLoss, "read_failed", a.known[e.Session])
		// The pins may still be there behind the failure, so what was known
		// stands until a read that worked says otherwise.
		return
	}
	a.stored(e, e.After)
}

// stored compares what the settings hold now with what they were last seen to
// hold. Nothing but a write changes them, so a pin missing here was lost
// between two events rather than taken off in one.
func (a *taskPinAnalysis) stored(e TaskPinEvent, now []string) {
	if now == nil {
		return
	}
	if known, ok := a.known[e.Session]; ok {
		if missing := without(known, now); len(missing) > 0 {
			f := a.add(e, TaskPinSuspectedLoss, "stored_pins_missing", missing)
			if w := a.writer[e.Session]; w != "" && w != e.VM {
				f.OtherVM = w
			}
		}
	}
	a.known[e.Session] = now
}

func (a *taskPinAnalysis) sessionChanged(e TaskPinEvent) {
	if e.Session == "" {
		return
	}
	previous := e.PreviousSession
	before := e.Before
	if previous == "" {
		// The app restarted, so it does not know which session it left; the
		// history does.
		previous = a.lastSession
		before = a.known[previous]
	}
	if previous == e.Session {
		return
	}
	left := without(before, e.After)
	if len(left) == 0 && len(e.Carried) == 0 {
		return
	}
	// Pins are kept per session by design, so this is a difference and not a
	// loss — but Carried names tasks that are still listed and lost their mark,
	// which is exactly what a person reports as pins disappearing.
	f := a.add(e, TaskPinDifference, "session_switch_difference", left)
	f.PreviousSession = previous
	f.Carried = e.Carried
}

func (a *taskPinAnalysis) refreshed(e TaskPinEvent) {
	a.stored(e, e.Stored)
	if e.Stored != nil && e.Shown != nil && !sameIDs(e.Stored, e.Shown) {
		a.mismatch(e, "stored_shown_mismatch", difference(e.Stored, e.Shown))
	}
	a.explainAbsence(e)
}

func (a *taskPinAnalysis) drawn(e TaskPinEvent, rest []TaskPinEvent) {
	a.stored(e, e.Stored)
	if e.Stored == nil || e.Shown == nil {
		return
	}
	expected := without(without(e.Stored, e.Hidden), e.Absent)
	if sameIDs(expected, e.Shown) {
		return
	}
	for _, next := range rest {
		if next.At-e.At > taskPinSettleMillis {
			break
		}
		if next.Kind == "list_drawn" && next.VM == e.VM {
			return
		}
	}
	a.mismatch(e, "stored_drawn_mismatch", difference(expected, e.Shown))
}

func (a *taskPinAnalysis) mismatch(e TaskPinEvent, kind string, tasks []string) {
	f := a.add(e, TaskPinSuspectedLoss, kind, tasks)
	if w := a.writer[e.Session]; w != "" && w != e.VM {
		f.OtherVM = w
	}
}

func (a *taskPinAnalysis) explainAbsence(e TaskPinEvent) {
	for _, f := range a.found {
		if f.Kind == "absent_from_list" && f.Session == e.Session && f.ResolvedAt == 0 &&
			!slices.ContainsFunc(f.Tasks, func(id string) bool { return slices.Contains(e.Absent, id) }) {
			f.ResolvedAt = e.At
		}
	}
	if len(e.Hidden) > 0 {
		a.add(e, TaskPinExplained, "hidden_by_filter", e.Hidden)
	}
	if len(e.Absent) > 0 {
		a.add(e, TaskPinExplained, "absent_from_list", e.Absent).ResolvedAt = 0
	}
}

func (a *taskPinAnalysis) add(e TaskPinEvent, level, kind string, tasks []string) *TaskPinFinding {
	ids := slices.Clone(tasks)
	if ids == nil {
		ids = []string{}
	}
	slices.Sort(ids)
	key := strings.Join([]string{kind, e.Session, e.VM, strings.Join(ids, ",")}, "|")
	if i, ok := a.index[key]; ok {
		f := a.found[i]
		f.Count++
		f.LastAt = e.At
		return f
	}
	f := &TaskPinFinding{
		Level: level, Kind: kind, At: e.At, LastAt: e.At, Count: 1,
		Install: e.Install, Seq: e.Seq, Session: e.Session, Tasks: ids,
		VM: e.VM, Source: e.Source, Reason: e.Reason,
	}
	a.index[key] = len(a.found)
	a.found = append(a.found, f)
	return f
}

func without(ids, taken []string) []string {
	out := []string{}
	for _, id := range ids {
		if !slices.Contains(taken, id) {
			out = append(out, id)
		}
	}
	return out
}

func difference(a, b []string) []string { return append(without(a, b), without(b, a)...) }

func sameIDs(a, b []string) bool { return len(difference(a, b)) == 0 }
