package chat

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"strconv"
	"strings"
)

// Picking between the two conversations of one manager session (AC12, platform
// AC-N11·AC-J9).
//
// The parent chat runs one turn at a time (Engine.claim), so the parent's own
// requests can never give a person two running things to choose between. The
// requests that *do* run beside it are the ones already handed to the separate
// monitor: the parent hands over and does not wait, and each lane keeps its own
// receipt book. So the picker a person actually needs is the two lanes merged.
//
// Three things make the merge safe:
//
//   - **The key is this server's and it carries the lane.** A parent row is its
//     message id; a handed-over turn is `monitor:<digest>` over the monitor's
//     run and receipt. Both lanes number their turns independently, so a key
//     that was only a number could land in the other lane.
//   - **Resolution re-reads the owner's own session.** A key is turned back into
//     a lane and a receipt by reading this user's monitor view again, not from a
//     table this server kept. So a key from a previous generation of the monitor
//     matches nothing — and a key invented by a client cannot name anything the
//     signed-in user does not already own.
//   - **The receipt never leaves the server.** The digest is one-way; the app
//     holds a name, and only this server knows which receipt it stands for.

// monitorKeyPrefix marks a key as the monitor lane's. A parent key is a bare
// decimal message id, which is what the app and this server already exchanged,
// so every client that predates lanes keeps working unchanged.
const monitorKeyPrefix = "monitor:"

// monitorKeyDigestLen is how much of the digest the key carries. Long enough
// that two of one run's receipts cannot collide in a bounded book, short enough
// to read in a log line.
const monitorKeyDigestLen = 16

// monitorRequestKey names one turn of the monitor lane without revealing the
// receipt it stands for. The run is in the digest so that a restart — which
// gives the monitor a new run and an empty book — stops old keys from matching
// a turn that merely reuses the number.
func monitorRequestKey(run, receipt string) string {
	sum := sha256.Sum256([]byte(run + "\x00" + receipt))
	return monitorKeyPrefix + hex.EncodeToString(sum[:])[:monitorKeyDigestLen]
}

// parentRequestKey is a parent row's key: the message id, as before.
func parentRequestKey(messageID int64) string { return strconv.FormatInt(messageID, 10) }

// stopTarget is one resolved request: which lane holds it, the receipt in that
// lane's book, and — for a parent request — the row it is.
type stopTarget struct {
	lane      string
	ticket    string
	seq       int
	messageID int64
	taskID    string
	content   string
}

// ErrRequestNotNamed is a key that names nothing this user owns right now: a
// malformed key, or a monitor key whose run is gone. It is deliberately the
// same answer for both, because from the person's side they are one fact —
// "that is not a request I can act on" — and distinguishing them would tell a
// caller whether a digest it guessed happened to exist.
var ErrRequestNotNamed = errors.New("that request is not one this conversation can name now")

// monitorInFlight is the monitor lane's rows for the picker, read from the work
// monitor view this conversation can already read (AC11). It adds no platform
// call beyond the one the panel already makes.
//
// observed reports whether the monitor answered about itself. A false observed
// with no rows is not "nothing is handed over" — it is "the monitor did not
// say", and the caller must keep those apart.
func (e *Engine) monitorInFlight(ctx context.Context, sessionID string) (rows []InFlightRequest, observed bool, err error) {
	monitor, err := e.monitorOf(ctx, sessionID)
	if err != nil {
		return nil, false, err
	}
	if !monitor.Paired || monitor.Lane == nil || !monitor.Lane.Observed {
		return nil, false, nil
	}
	run := monitor.Lane.Run
	// A handed-over request is only addressable once the monitor actually took
	// it as a turn: before that there is no receipt, and offering it would name
	// a turn that does not exist.
	taskOf := map[int]string{}
	for _, req := range monitor.Requests {
		if req.Turn != 0 {
			taskOf[req.Turn] = req.TaskID
		}
	}
	if monitor.Activity == nil || !monitor.Activity.Observed {
		return nil, true, nil
	}
	for _, turn := range monitor.Activity.Turns {
		if turn.Receipt == "" {
			continue
		}
		row := InFlightRequest{
			Key:    monitorRequestKey(run, turn.Receipt),
			Lane:   RequestLaneMonitor,
			Seq:    turn.Turn,
			TaskID: taskOf[turn.Turn],
		}
		switch {
		case turn.Ended:
			row.State, row.EndStatus = RequestDone, turn.Status
		case turn.State == platformTicketRunning:
			row.State, row.Stoppable = RequestRunning, true
		case turn.State == platformTicketQueued:
			row.State = RequestQueued
		case turn.State == "":
			// The monitor recorded the turn but said nothing about where it
			// stands. Not idle and not finished.
			row.State = RequestUnknown
		default:
			row.State = RequestUnknown
		}
		rows = append(rows, row)
	}
	return rows, true, nil
}

// resolveStopTarget turns a key the app picked back into a lane and a receipt.
//
// A parent key is resolved from this user's own conversation row, exactly as
// before. A monitor key is resolved by reading this user's own monitor view
// again and matching the digest — which is what makes the key unforgeable
// without a secret: a digest only resolves if the owner's own session is
// currently running the turn it stands for.
func (e *Engine) resolveStopTarget(ctx context.Context, userID int64, conv Session, key string) (stopTarget, error) {
	key = strings.TrimSpace(key)
	if key == "" {
		return stopTarget{}, fmt.Errorf("%w: a request is named by its key", ErrStopInvalid)
	}
	if !strings.HasPrefix(key, monitorKeyPrefix) {
		messageID, err := strconv.ParseInt(key, 10, 64)
		if err != nil || messageID <= 0 {
			return stopTarget{}, fmt.Errorf("%w: a parent request is named by its message id", ErrStopInvalid)
		}
		row, err := e.store.Request(ctx, userID, conv.ID, messageID)
		if err != nil {
			return stopTarget{}, err
		}
		ticket, seq, ok := row.Receipt()
		if row.Role != RoleUser || !ok {
			return stopTarget{}, ErrRequestUnidentified
		}
		return stopTarget{
			lane: RequestLaneParent, ticket: ticket, seq: seq,
			messageID: row.ID, content: row.Content,
		}, nil
	}
	digest := strings.TrimPrefix(key, monitorKeyPrefix)
	if len(digest) != monitorKeyDigestLen {
		return stopTarget{}, fmt.Errorf("%w: that is not a request key", ErrStopInvalid)
	}
	monitor, err := e.monitorOf(ctx, conv.platformSessionID)
	if err != nil {
		return stopTarget{}, err
	}
	if !monitor.Paired || monitor.Lane == nil || !monitor.Lane.Observed || monitor.Activity == nil {
		// Either there is no second conversation, or it did not say. Both are
		// "this key names nothing right now" rather than a guess at which turn
		// the digest meant.
		return stopTarget{}, ErrRequestNotNamed
	}
	taskOf := map[int]string{}
	for _, req := range monitor.Requests {
		if req.Turn != 0 {
			taskOf[req.Turn] = req.TaskID
		}
	}
	for _, turn := range monitor.Activity.Turns {
		if turn.Receipt == "" || monitorRequestKey(monitor.Lane.Run, turn.Receipt) != key {
			continue
		}
		return stopTarget{
			lane: RequestLaneMonitor, ticket: turn.Receipt, seq: turn.Turn,
			taskID: taskOf[turn.Turn],
		}, nil
	}
	// No turn of the monitor's current run answers to this key: a restart, or a
	// key that was never one of this owner's.
	return stopTarget{}, ErrRequestNotNamed
}
