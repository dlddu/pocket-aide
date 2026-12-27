package chat

import (
	"sync"
	"time"
)

// What the diagnostics buffer holds and for how long.
//
// This is a debugging aid for one reported fault, not a log store: it lives in
// process memory beside Presence, is read minutes later by the owner, and is
// lost with the pod. The cap is per user so one noisy screen cannot push
// another user's events out, and the window is long enough to tap a bubble,
// put the phone down, and then go look.
//
// The cap started at 200 and that was too small to hold a trial: a gesture
// crosses six probed surfaces now, so twenty gestures fill it and the events
// that say where the gesture started are the ones pushed out. 1000 events of
// closed vocabulary and buckets is about a hundred kilobytes per user, which a
// buffer that dies with the pod can hold. The batch cap is above the app's own
// hold so a flush is never silently truncated.
const (
	DiagnosticsRetention  = 2 * time.Hour
	DiagnosticsPerUserCap = 1000
	DiagnosticsMaxBatch   = 100
)

// DiagnosticEvent is one thing the chat screen noticed about a gesture.
//
// It carries no message text, no URL, no clipboard contents and no
// credentials — only which layer of the screen saw a pointer, how far it
// travelled, and whether a handler was reached. That is the whole point: the
// fault being chased is "a tap on a long bubble does nothing", and telling
// "the touch never reached the text" from "it reached it and was cancelled"
// needs none of the conversation.
//
// Target is a salted digest the app computes on the device, so two trials can
// be told to be about the same address without the address ever leaving the
// phone.
type DiagnosticEvent struct {
	At      int64  `json:"at"`      // unix milliseconds, as the device saw it
	Kind    string `json:"kind"`    // one of DiagnosticKinds
	Surface string `json:"surface"` // one of DiagnosticSurfaces

	BubbleHeight string `json:"bubble_height,omitempty"` // one of DiagnosticBuckets
	Travel       string `json:"travel,omitempty"`        // one of DiagnosticBuckets
	Duration     string `json:"duration,omitempty"`      // one of DiagnosticBuckets
	Reason       string `json:"reason,omitempty"`        // one of DiagnosticReasons
	Zone         string `json:"zone,omitempty"`          // one of DiagnosticZones

	Streaming *bool `json:"streaming,omitempty"`
	Scrolling *bool `json:"scrolling,omitempty"`
	Ok        *bool `json:"ok,omitempty"`

	// Target is 4 to 16 lowercase hex characters, or empty. Never a URL.
	Target string `json:"target,omitempty"`
}

// The vocabulary a device may use. Anything else is refused rather than
// stored: an open string field is how message text would end up in here by
// accident, so the server keeps the list and the app can only pick from it.
var (
	DiagnosticKinds = map[string]bool{
		"pointer_down":    true, // a pointer went down on this surface
		"pointer_up":      true, // it came up on this surface
		"pointer_cancel":  true, // the gesture was cancelled before the up
		"selection_shown": true, // the text selection toolbar appeared
		"selection_gone":  true, // the selection was cleared
		"link_handler":    true, // the link's handler ran
		"system_open":     true, // the system was asked to open the address
		"copy_handler":    true, // the copy chip's handler ran
	}
	DiagnosticSurfaces = map[string]bool{
		"list":            true, // the LazyColumn
		"bubble":          true, // the AI bubble's own box
		"text":            true, // the selectable text inside it
		"link":            true, // a link box over that text
		"chip":            true, // the copy chip
		"my_bubble":       true, // a message of the user's own — the control case
		"queued_bubble":   true, // a message held for after the reply
		"avatar":          true, // the circle beside the bubble's bottom-left
		"list_end_button": true, // the button floating over the list's corner
	}
	// Where the pointer was, against the bubble it was on or near. A tap meant
	// for the copy chip can land on the chip, on the rule above it, in the
	// bubble's padding, or in the gap below the bubble, and all four read as
	// "the copy button did nothing" without this.
	DiagnosticZones = map[string]bool{
		"text":       true, // on the bubble's text
		"rule":       true, // on the line above the copy chip
		"chip":       true, // on the copy chip
		"inside":     true, // inside the bubble, on none of its parts
		"below_8dp":  true, // under the bubble, within the touch slop
		"below_24dp": true, // under it, within the cancel threshold
		"outside":    true, // on no bubble and not just under one
	}
	DiagnosticBuckets = map[string]bool{
		"none":      true,
		"le_1vp":    true, // bubble no taller than the viewport
		"1_2vp":     true,
		"gt_2vp":    true,
		"le_8dp":    true, // travel under the touch slop
		"8_24dp":    true, // travel under the cancel threshold
		"gt_24dp":   true, // travel past it
		"le_200ms":  true,
		"200_600ms": true,
		"gt_600ms":  true,
	}
	DiagnosticReasons = map[string]bool{
		"activity_not_found": true,
		"security":           true,
		"other":              true,
	}
)

// Valid reports whether the device filled this event in with the vocabulary
// above and nothing else.
func (e DiagnosticEvent) Valid() bool {
	if !DiagnosticKinds[e.Kind] || !DiagnosticSurfaces[e.Surface] {
		return false
	}
	for _, b := range []string{e.BubbleHeight, e.Travel, e.Duration} {
		if b != "" && !DiagnosticBuckets[b] {
			return false
		}
	}
	if e.Reason != "" && !DiagnosticReasons[e.Reason] {
		return false
	}
	if e.Zone != "" && !DiagnosticZones[e.Zone] {
		return false
	}
	return validDiagnosticTarget(e.Target)
}

func validDiagnosticTarget(t string) bool {
	if t == "" {
		return true
	}
	if len(t) < 4 || len(t) > 16 {
		return false
	}
	for _, c := range t {
		if (c < '0' || c > '9') && (c < 'a' || c > 'f') {
			return false
		}
	}
	return true
}

// Diagnostics keeps each user's recent chat-gesture events, scoped to that
// user and to nobody else. A caller reads the events of the user who
// registered it (the same attribution as every other caller route); there is
// no way to name another user, because no identifier is taken from the
// request.
type Diagnostics struct {
	mu sync.Mutex
	// dropped counts what the cap pushed out, per user, so a reader can tell a
	// quiet trial from one whose beginning was overwritten. Saturation that
	// says nothing is how the first round of this lost the part it needed.
	events  map[int64][]DiagnosticEvent
	dropped map[int64]int
	now     func() time.Time
}

// NewDiagnostics builds an empty buffer.
func NewDiagnostics() *Diagnostics { return NewDiagnosticsWithClock(time.Now) }

// NewDiagnosticsWithClock builds a buffer reading time from now.
func NewDiagnosticsWithClock(now func() time.Time) *Diagnostics {
	return &Diagnostics{events: map[int64][]DiagnosticEvent{}, dropped: map[int64]int{}, now: now}
}

// Record appends the valid events of one batch under userID and reports how
// many it kept. An invalid event is dropped on its own — a batch is not lost
// because one event in it used a word the server does not know.
func (d *Diagnostics) Record(userID int64, events []DiagnosticEvent) int {
	if d == nil || len(events) == 0 {
		return 0
	}
	if len(events) > DiagnosticsMaxBatch {
		events = events[:DiagnosticsMaxBatch]
	}
	d.mu.Lock()
	defer d.mu.Unlock()
	kept := 0
	for _, e := range events {
		if !e.Valid() {
			continue
		}
		d.events[userID] = append(d.events[userID], e)
		kept++
	}
	d.prune(userID)
	return kept
}

// Events returns userID's events, oldest first, dropping what has aged out.
func (d *Diagnostics) Events(userID int64) []DiagnosticEvent {
	if d == nil {
		return []DiagnosticEvent{}
	}
	d.mu.Lock()
	defer d.mu.Unlock()
	d.prune(userID)
	out := make([]DiagnosticEvent, len(d.events[userID]))
	copy(out, d.events[userID])
	return out
}

// Dropped reports how many of userID's events the cap pushed out since the
// buffer was last cleared. Ageing out is not dropping — those events were read
// or were never going to be.
func (d *Diagnostics) Dropped(userID int64) int {
	if d == nil {
		return 0
	}
	d.mu.Lock()
	defer d.mu.Unlock()
	return d.dropped[userID]
}

// Clear forgets userID's events, so a new trial starts from nothing. The
// dropped count goes with them: it is about the events that were there.
func (d *Diagnostics) Clear(userID int64) {
	if d == nil {
		return
	}
	d.mu.Lock()
	defer d.mu.Unlock()
	delete(d.events, userID)
	delete(d.dropped, userID)
}

// prune drops aged-out events and then the oldest beyond the cap. Caller holds
// the lock.
func (d *Diagnostics) prune(userID int64) {
	kept := d.events[userID]
	cutoff := d.now().Add(-DiagnosticsRetention).UnixMilli()
	fresh := kept[:0]
	for _, e := range kept {
		if e.At >= cutoff {
			fresh = append(fresh, e)
		}
	}
	if len(fresh) > DiagnosticsPerUserCap {
		d.dropped[userID] += len(fresh) - DiagnosticsPerUserCap
		fresh = fresh[len(fresh)-DiagnosticsPerUserCap:]
	}
	if len(fresh) == 0 {
		delete(d.events, userID)
		return
	}
	d.events[userID] = fresh
}
