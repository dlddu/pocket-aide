package chat

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"time"
)

// How much of the pin history is kept. The app writes a row only when
// something about the pins changed, so the cap is far above a month of use; it
// is there so one misbehaving device cannot grow the table without bound.
const (
	TaskPinRetention  = 30 * 24 * time.Hour
	TaskPinPerUserCap = 5000
	TaskPinMaxBatch   = 50

	// taskPinMaxIDs bounds each list in an event. An app that had to cut one
	// says so with Truncated, and the analysis then draws nothing from it.
	taskPinMaxIDs = 64
)

// TaskPinEvent is one step in the life of a device's task pins: a tap, a write
// to the device's settings, a read from them, or what the screen showed.
//
// Task and session ids arrive as digests the device computed, which is enough
// to follow one task through the history. There is no field that could hold a
// title, a message or a credential, and Valid refuses anything that is not a
// digest or a known word.
//
// A nil list means the step says nothing about it; an empty one means "none".
// The two must stay apart: "no pins stored" is evidence and "not looked at" is
// not.
type TaskPinEvent struct {
	Install string `json:"install"`
	Seq     int64  `json:"seq"`
	At      int64  `json:"at"` // unix milliseconds on the device
	Process string `json:"process"`
	VM      string `json:"vm"`
	Kind    string `json:"kind"`

	Source          string `json:"source,omitempty"`
	Action          string `json:"action,omitempty"`
	Target          string `json:"target,omitempty"`
	Session         string `json:"session,omitempty"`
	PreviousSession string `json:"previous_session,omitempty"`

	Before  []string `json:"before,omitzero"`
	After   []string `json:"after,omitzero"`
	Stored  []string `json:"stored,omitzero"`
	Shown   []string `json:"shown,omitzero"`
	Hidden  []string `json:"hidden,omitzero"`
	Absent  []string `json:"absent,omitzero"`
	Carried []string `json:"carried,omitzero"`
	Evicted []string `json:"evicted,omitzero"`

	Ok        *bool  `json:"ok,omitempty"`
	Reason    string `json:"reason,omitempty"`
	Truncated bool   `json:"truncated,omitempty"`
}

// The words a device may use. The server owns the list for the same reason it
// owns the gesture vocabulary: an open string field is how content would end
// up in here by accident.
var (
	taskPinKinds = map[string]bool{
		"view_model_created": true,
		"view_model_cleared": true,
		"screen_entered":     true,
		"store_read":         true,
		"session_changed":    true,
		"pin_toggled":        true,
		"store_write":        true,
		"list_refreshed":     true,
		"list_drawn":         true,
		"list_unavailable":   true,
	}
	taskPinSources = map[string]bool{
		"":                true,
		"toggle_task_pin": true,
		"load_tasks":      true,
		"narrow_tasks":    true,
		"task_panel":      true,
	}
	taskPinActions = map[string]bool{"": true, "pin": true, "unpin": true}
	taskPinReasons = map[string]bool{
		"":                true,
		"missing":         true, // the settings hold no pin document
		"unreadable":      true, // they hold one that does not parse
		"error":           true, // reading or writing them threw
		"account_changed": true, // another account signed in on this device
	}
)

// Valid reports whether the event uses only digests and known words.
func (e TaskPinEvent) Valid() bool {
	if !lowerHex(e.Install, 16) || !lowerHex(e.Process, 8) || !lowerHex(e.VM, 8) || e.Seq <= 0 || e.At <= 0 {
		return false
	}
	if !taskPinKinds[e.Kind] || !taskPinSources[e.Source] || !taskPinActions[e.Action] || !taskPinReasons[e.Reason] {
		return false
	}
	for _, id := range []string{e.Target, e.Session, e.PreviousSession} {
		if id != "" && !lowerHex(id, 12) {
			return false
		}
	}
	for _, list := range [][]string{e.Before, e.After, e.Stored, e.Shown, e.Hidden, e.Absent, e.Carried, e.Evicted} {
		if len(list) > taskPinMaxIDs {
			return false
		}
		for _, id := range list {
			if !lowerHex(id, 12) {
				return false
			}
		}
	}
	return true
}

func lowerHex(s string, size int) bool {
	if len(s) != size {
		return false
	}
	for _, c := range s {
		if (c < '0' || c > '9') && (c < 'a' || c > 'f') {
			return false
		}
	}
	return true
}

// TaskPinRow is one stored event and the cursor that pages past it.
type TaskPinRow struct {
	ID    int64
	Event TaskPinEvent
}

// TaskPinEvents keeps each user's pin history. Every query names the user, and
// no caller can pass one: handlers take it from the login or the caller
// registration.
type TaskPinEvents struct {
	db  *sql.DB
	now func() time.Time
}

// NewTaskPinEvents builds the store.
func NewTaskPinEvents(db *sql.DB) *TaskPinEvents { return NewTaskPinEventsWithClock(db, time.Now) }

// NewTaskPinEventsWithClock builds a store reading time from now.
func NewTaskPinEventsWithClock(db *sql.DB, now func() time.Time) *TaskPinEvents {
	return &TaskPinEvents{db: db, now: now}
}

// Record stores the valid, unexpired events of one batch and reports how many
// it accepted. One it already has counts as accepted: the app is retrying an
// upload whose answer it never saw.
func (s *TaskPinEvents) Record(ctx context.Context, userID int64, events []TaskPinEvent) (int, error) {
	if len(events) > TaskPinMaxBatch {
		events = events[:TaskPinMaxBatch]
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return 0, fmt.Errorf("begin task pin events: %w", err)
	}
	defer func() { _ = tx.Rollback() }()

	now := s.now()
	accepted := 0
	for _, e := range events {
		if !e.Valid() {
			continue
		}
		// A device clock that runs ahead must not buy extra retention.
		seen := min(e.At, now.UnixMilli())
		expires := seen + TaskPinRetention.Milliseconds()
		if expires <= now.UnixMilli() {
			continue
		}
		raw, err := json.Marshal(e)
		if err != nil {
			return 0, fmt.Errorf("encode task pin event: %w", err)
		}
		if _, err := tx.ExecContext(ctx, `
			INSERT OR IGNORE INTO chat_task_pin_events (user_id, install, seq, event, expires_at)
			VALUES (?, ?, ?, ?, ?)
		`, userID, e.Install, e.Seq, string(raw), expires); err != nil {
			return 0, fmt.Errorf("insert task pin event: %w", err)
		}
		accepted++
	}

	var oldestOver int64
	err = tx.QueryRowContext(ctx, `
		SELECT id FROM chat_task_pin_events WHERE user_id = ? ORDER BY id DESC LIMIT 1 OFFSET ?
	`, userID, TaskPinPerUserCap).Scan(&oldestOver)
	switch {
	case errors.Is(err, sql.ErrNoRows):
	case err != nil:
		return 0, fmt.Errorf("find task pin events over the cap: %w", err)
	default:
		if _, err := tx.ExecContext(ctx, `
			DELETE FROM chat_task_pin_events WHERE user_id = ? AND id <= ?
		`, userID, oldestOver); err != nil {
			return 0, fmt.Errorf("drop task pin events over the cap: %w", err)
		}
	}
	if err := tx.Commit(); err != nil {
		return 0, fmt.Errorf("commit task pin events: %w", err)
	}
	return accepted, nil
}

// List returns userID's unexpired events in arrival order, which within one
// install is the order the device wrote them.
func (s *TaskPinEvents) List(ctx context.Context, userID int64) ([]TaskPinRow, error) {
	rows, err := s.db.QueryContext(ctx, `
		SELECT id, event, expires_at FROM chat_task_pin_events WHERE user_id = ? ORDER BY id
	`, userID)
	if err != nil {
		return nil, fmt.Errorf("list task pin events: %w", err)
	}
	defer func() { _ = rows.Close() }()

	now := s.now().UnixMilli()
	out := []TaskPinRow{}
	for rows.Next() {
		var (
			row     TaskPinRow
			raw     string
			expires int64
		)
		if err := rows.Scan(&row.ID, &raw, &expires); err != nil {
			return nil, fmt.Errorf("scan task pin event: %w", err)
		}
		if expires <= now {
			continue
		}
		if err := json.Unmarshal([]byte(raw), &row.Event); err != nil {
			return nil, fmt.Errorf("decode task pin event: %w", err)
		}
		out = append(out, row)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("list task pin events: %w", err)
	}
	return out, nil
}

// Prune deletes every user's expired events. List already refuses to return
// them; this is what removes them from the disk.
func (s *TaskPinEvents) Prune(ctx context.Context) error {
	if _, err := s.db.ExecContext(ctx, `
		DELETE FROM chat_task_pin_events WHERE expires_at <= ?
	`, s.now().UnixMilli()); err != nil {
		return fmt.Errorf("prune task pin events: %w", err)
	}
	return nil
}

// PruneEvery prunes at once and then on every tick until ctx ends, so rows of a
// user who never comes back are removed too.
func (s *TaskPinEvents) PruneEvery(ctx context.Context, every time.Duration, failed func(error)) {
	ticker := time.NewTicker(every)
	defer ticker.Stop()
	for {
		if err := s.Prune(ctx); err != nil && ctx.Err() == nil {
			failed(err)
		}
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
		}
	}
}
