package chat

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"sync/atomic"
)

// Conveying an intent to wind down **one** request of this conversation
// (session-platform AC-J9's targeted mid-turn message, dlddu/session-platform#301).
//
// The chat already had a mid-turn path: a message sent while a reply is being
// written is offered to the turn in progress (codex.go, Queue). What it could
// not do is say *which* request it was for. It named the session and nothing
// else, so it landed in whichever turn happened to be up — and said `applied`.
// For an ordinary follow-up that is close enough, because the person is
// talking to the conversation. For "stop this one" it is wrong in the way that
// matters: by the time the tap arrives the request the person was looking at
// may have ended and the next one started, and the intent to stop then reaches
// a request nobody asked to stop.
//
// Sending it as an ordinary message is worse still. It goes on the same queue,
// so it is not read until the running turn finishes — which is precisely when
// an intent to stop has lost its meaning.
//
// So this path names the request. Three things make that honest:
//
//   - **The name is this server's, and the row is the person's.** The app names
//     a request by the id of its own chat message; this server maps that row to
//     the platform receipt the write returned for it (store.go). The lookup is
//     scoped to the signed-in user's own conversation, so there is no argument
//     in which another person's request could be named — the same boundary the
//     task review answers keep (task_review_answers.go).
//   - **The platform decides, not this server.** A receipt is resolved against
//     the session's own run before anything is written, and a receipt that is
//     not the running turn is refused by name: queued, done, expired, absent,
//     or lost with the run that took it. This server relays those; it never
//     reports a delivery it did not get.
//   - **Delivery is not an ending.** Delivered says the running turn was given
//     the words. Whether it then stops is that turn's own business, and only
//     the target's state and end status say so. Nothing here cancels a turn,
//     kills a session or drops a queued request.
//
// And one thing it deliberately does not do: a refused intent is **not**
// queued. The ordinary send falls back to the queue so a message is never
// lost, which is right for a message. An intent to stop that arrives after the
// thing it meant to stop is not a saved message — it is a new instruction
// nobody gave.

// The two conversations of this session a request can belong to (platform
// AC-N11). They are the picker's two kinds of row and the value the delivery
// carries, and they are the platform's own words so nothing has to translate.
const (
	// RequestLaneParent is a request this conversation sent itself.
	RequestLaneParent = "parent"
	// RequestLaneMonitor is a request already handed to the separate monitor,
	// which runs it in its own lane — concurrently with the parent's own turn,
	// because the parent does not wait after handing over.
	RequestLaneMonitor = "monitor"
)

const (
	// StopIntentTextMax bounds the words one intent carries. The same bound a
	// task request keeps: this is a sentence a person types about one request.
	StopIntentTextMax = 4000
	// stopCandidates bounds how many of the conversation's most recent
	// requests Requests asks the platform about. A receipt is only meaningful
	// for the run that issued it and the chat runs one turn at a time, so the
	// requests that can still be running are the last few; asking about turns
	// that ended days ago would be a platform read per row of history. What
	// the bound left out is reported rather than silently trimmed.
	stopCandidates = 6
	// requestStateReads bounds how many of those reads one picker holds open
	// against the session at a time, so opening it cannot crowd out the chat's
	// own reads of the same session.
	requestStateReads = 4
	// stopOutcomesKept bounds the replay table below.
	stopOutcomesKept = 256
)

// The state one request is in, as this conversation's session reports it.
// These are the platform's own six answers plus the two this server can be in
// about a row of its own, and they are kept apart because the person's next
// move differs for each one.
const (
	// RequestRunning is the turn that is up. It is the only state an intent
	// can be delivered to.
	RequestRunning = "running"
	// RequestQueued is accepted and waiting behind the running turn. There is
	// no execution to steer yet, and stopping it is not what this path does.
	RequestQueued = "queued"
	// RequestDone is a turn that ended; EndStatus says how.
	RequestDone = "done"
	// RequestLost is a receipt from a previous run of the session's
	// conversation — the pod restarted, and the run that took this request
	// never came back. It is its own answer because it is the one case where
	// asking again is a decision the person can make.
	RequestLost = "lost"
	// RequestExpired is a receipt this run issued and has since dropped from
	// its bounded book.
	RequestExpired = "expired"
	// RequestAbsent is a receipt this run never issued.
	RequestAbsent = "absent"
	// RequestUnidentified is a request of this conversation that carries no
	// receipt at all: a message stored before this server kept them, one that
	// joined a turn already running, or a write the platform took without
	// answering a receipt. It cannot be named, which is a different answer
	// from a receipt whose run is gone.
	RequestUnidentified = "unidentified"
	// RequestUnknown is a receipt this server could not ask about — the
	// platform answered something it has no word for. Not idle, not finished.
	RequestUnknown = "unknown"
)

// The platform's own receipt states. Keep in step with dlddu/session-platform
// `data-plane/cmd/agent/turn_ticket.go`.
const (
	platformTicketRunning    = "running"
	platformTicketQueued     = "queued"
	platformTicketDone       = "done"
	platformTicketAbsent     = "absent"
	platformTicketExpired    = "expired"
	platformTicketUnknownRun = "unknown_run"
)

// How a delivery went. Separate from the states above on purpose: these say
// what became of the **words**, those say where the **request** stands.
const (
	// StopDelivered is the running turn having been given the words. It is not
	// a statement that the turn ended.
	StopDelivered = "delivered"
	// StopReplayed is an identical intent for the same request answered from
	// the first delivery instead of reaching the turn a second time.
	StopReplayed = "replayed"
	// StopRefused is the words never having reached a turn. Reason and the
	// target's state say why.
	StopRefused = "refused"
)

var (
	// ErrRequestUnidentified is a request of this conversation that carries no
	// platform receipt, so there is no way to name it to the session. Its own
	// error because the answer is "this one cannot be named", not "it is not
	// yours" and not "it has finished".
	ErrRequestUnidentified = errors.New("this server has no receipt for that request, so it cannot be named")
	// ErrStopUnsupported is a session whose platform takes no mid-turn message
	// at all — a workload type that is not one of the Codex ones, or a control
	// plane without the route. Not the user's mistake and not a refusal.
	ErrStopUnsupported = errors.New("this chat session takes no mid-turn message")
	// ErrStopUnavailable is a session that is not awake: it holds no pod, so it
	// has no running turn and reading it would have to restore it first.
	ErrStopUnavailable = errors.New("the chat session is not awake, so it is running nothing to stop")
	// ErrStopConflict is the intent id already used for different words. A
	// retry of the same words is safe and replays; different words under a used
	// id would silently replace what the person said.
	ErrStopConflict = errors.New("that intent id is already used for different words")
	// ErrStopInvalid is a malformed id, empty words or words that are too long.
	ErrStopInvalid = errors.New("the intent id or its words are not usable")
)

// InFlightRequest is one request of this conversation and where the session
// says it stands.
//
// Content is the person's own words as this conversation stored them, so the
// picker shows what they are choosing between. There is no reply text here:
// what a turn answered belongs to the history, and a second copy could
// disagree with it.
type InFlightRequest struct {
	// Key is the name the app picks this request by, and it is stable across
	// lanes: a parent row is `<message id>` and a handed-over turn is
	// `monitor:<digest>`. Two lanes number their turns independently, so the
	// same seq — and even the same receipt string — can occur in both; a key
	// that was only the number would let a pick land in the other lane.
	//
	// The digest is of the monitor's run and receipt, so it is stable while
	// that run lives and stops matching when the monitor restarts. That is the
	// wanted behaviour: a key from a previous generation resolves to nothing
	// rather than to whatever turn now holds that number.
	Key string `json:"key"`
	// Lane is which conversation of this session runs it — one of the two
	// constants above. The screen needs it to say "my request" from "handed
	// over", and the delivery needs it because a receipt belongs to a lane.
	Lane string `json:"lane"`
	// MessageID is this request's row in the conversation, for a parent
	// request. Zero for a handed-over one: the monitor's turn is not a message
	// of this conversation, and claiming a row for it would invent one.
	MessageID int64  `json:"message_id,omitempty"`
	Content   string `json:"content"`
	CreatedAt int64  `json:"created_at"`
	// State is one of the constants above.
	State string `json:"state"`
	// Seq is the turn number this request became in the session's
	// conversation, 0 before it started. It lets a reader line this row up
	// with the transcript.
	Seq int `json:"seq,omitempty"`
	// EndStatus is the turn's own end status once it is done — ok, error,
	// timeout or canceled. The only field here that reports an ending.
	EndStatus string `json:"end_status,omitempty"`
	// Stoppable says an intent can be delivered to this request right now. It
	// is derived here, once, so every surface agrees: a screen that re-derived
	// it from State could miss a word the platform adds later and offer to
	// stop something that is not running.
	Stoppable bool `json:"stoppable"`
}

// RequestList is what this conversation has in flight.
//
// Running and Queued are counted rather than left to the reader, because a
// list that is empty for want of a receipt and one that is empty because
// nothing is running are the same list and a different fact.
type RequestList struct {
	Requests []InFlightRequest `json:"requests"`
	Running  int               `json:"running"`
	Queued   int               `json:"queued"`
	// HandedOver is how many of the rows are the monitor's. It is counted
	// rather than left to the reader because "nothing of mine is running" and
	// "nothing is handed over" are different facts, and a merged list makes
	// them easy to confuse.
	HandedOver int `json:"handed_over"`
	// MonitorObserved says the monitor answered about itself. False with
	// handed-over rows absent is **not** "nothing is handed over": it is "the
	// monitor did not say", which must never be drawn as idle.
	MonitorObserved bool `json:"monitor_observed"`
	// Examined is how many of the conversation's recent requests were asked
	// about, and Bound the cap that number was taken under. Truncated says
	// there were older requests this answer does not cover — said rather than
	// trimmed in silence, so a bounded page cannot read as "this is
	// everything this conversation has in flight".
	Examined  int  `json:"examined"`
	Bound     int  `json:"bound"`
	Truncated bool `json:"truncated"`
}

// StopOutcome is what one intent did. Delivery and ending are two fields, and
// that is the whole point of this type: `Delivery == StopDelivered` means the
// running turn was handed the words, and `Ended` is only ever true because the
// target's own state says the turn is over.
type StopOutcome struct {
	// Key is the request this intent named, in the app's own vocabulary.
	Key string `json:"key"`
	// Lane is which conversation of this session held it.
	Lane string `json:"lane,omitempty"`
	// MessageID is the row it was, for a parent request. Zero for a
	// handed-over one, which is not a message of this conversation.
	MessageID int64 `json:"message_id,omitempty"`
	// Delivery is StopDelivered, StopReplayed or StopRefused.
	Delivery string `json:"delivery"`
	// Reason is the platform's own words for a refusal, relayed unchanged.
	Reason string `json:"reason,omitempty"`
	// Target is where that request stands now, as the session's run resolved
	// it. Absent only when the platform answered no target at all.
	Target *InFlightRequest `json:"target,omitempty"`
	// Ended and EndStatus report the **turn**, never the delivery. A delivered
	// intent leaves Ended false: the turn was told, and whether it winds down
	// is its own business.
	Ended     bool   `json:"ended"`
	EndStatus string `json:"end_status,omitempty"`
	// Message is the intent stored in the conversation, present exactly when
	// it was delivered — it is then part of that turn and the person said it,
	// so it reads as a message that went out. A refused intent stores nothing:
	// it never reached the turn.
	Message *Message `json:"message,omitempty"`
}

// stopKey is one intent of one user. The id is the app's, so it is scoped by
// the user it came from rather than trusted to be unique on its own.
type stopKey struct {
	userID int64
	id     string
}

// stopRecord is what that id already did, so a retry of the same words gets
// the same answer instead of a second hop.
type stopRecord struct {
	text    string
	outcome StopOutcome
}

// rememberStop files an outcome under its id and keeps the table bounded.
//
// This table is in memory, which is the right strength for what it is: the
// durable layer is the platform's own, where an identical intent for the same
// receipt replays the first delivery rather than reaching the turn twice. This
// one saves the hop and keeps the answer stable across a retry; an entry lost
// to a restart or to the bound falls through to that, and the turn is still
// not told twice.
func (e *Engine) rememberStop(key stopKey, rec stopRecord) {
	e.mu.Lock()
	defer e.mu.Unlock()
	if e.stops == nil {
		e.stops = map[stopKey]stopRecord{}
		e.stopOrder = nil
	}
	if _, seen := e.stops[key]; !seen {
		e.stopOrder = append(e.stopOrder, key)
	}
	e.stops[key] = rec
	for len(e.stopOrder) > stopOutcomesKept {
		delete(e.stops, e.stopOrder[0])
		e.stopOrder = e.stopOrder[1:]
	}
}

// recallStop reports what this id did, and whether the words match. Different
// words under a used id is a conflict rather than a second intent.
func (e *Engine) recallStop(key stopKey, text string) (StopOutcome, bool, bool) {
	e.mu.Lock()
	defer e.mu.Unlock()
	rec, ok := e.stops[key]
	if !ok {
		return StopOutcome{}, false, false
	}
	return rec.outcome, true, rec.text == text
}

// Requests is which of this conversation's recent requests the session is
// running, queued behind it, or finished with.
//
// It is a read the person takes — the picker they open before naming one — not
// something a poll does: it costs one platform read per candidate, and the
// screen that shows it has no reason to refresh while nobody is looking. It
// does not wake a sleeping session to find out: a session holding no pod is
// running nothing, and restoring it to learn that would be the read changing
// what it reports on.
func (e *Engine) Requests(ctx context.Context, userID int64) (RequestList, error) {
	out := RequestList{Requests: []InFlightRequest{}, Bound: stopCandidates}
	conv, err := e.store.Conversation(ctx, userID)
	if err != nil {
		return out, err
	}
	if conv.PlatformSessionID == "" {
		return out, ErrNoConversation
	}
	if !e.readable(ctx, conv.PlatformSessionID) {
		return out, ErrStopUnavailable
	}
	// One more than the bound, so "there are older ones" is a fact rather than
	// an inference from a full page.
	rows, err := e.store.RequestsWithReceipt(ctx, userID, conv.ID, stopCandidates+1)
	if err != nil {
		return out, err
	}
	if len(rows) > stopCandidates {
		out.Truncated, rows = true, rows[:stopCandidates]
	}
	// The requests that actually run beside the parent's one turn: the ones
	// already handed to the monitor. Asked about beside the parent's own rows,
	// and abandoned when those turn out to be unreadable here.
	var (
		handed   []InFlightRequest
		observed bool
		hErr     error
	)
	monitorCtx, abandonMonitor := context.WithCancel(ctx)
	defer abandonMonitor()
	monitorRead := make(chan struct{})
	go func() {
		defer close(monitorRead)
		handed, observed, hErr = e.monitorInFlight(monitorCtx, conv.PlatformSessionID)
	}()
	reads := e.readRequestStates(ctx, conv, rows)
	for i, row := range rows {
		_, seq, ok := row.Receipt()
		if !ok {
			// RequestsWithReceipt only answers rows that have one; a row
			// without is not asked about and not shown as in flight.
			continue
		}
		state, err := reads[i].state, reads[i].err
		if receiptsUnreadable(err) {
			// The session cannot be asked about receipts at all. Reporting
			// this row as unknown would say "this request's state is unclear"
			// when the truth is that no request's state can be read here.
			abandonMonitor()
			<-monitorRead
			return RequestList{Requests: []InFlightRequest{}, Bound: stopCandidates}, err
		}
		if err != nil {
			e.logger.Warn("chat: resolve a request's receipt", "user", userID, "err", err)
			state = steerTarget{State: ""}
		}
		item := requestFrom(row, state)
		if item.Seq == 0 {
			// The platform is the source for the turn number, but before the
			// turn starts it has none; the write's own accepted number is then
			// the only one there is.
			item.Seq = seq
		}
		item.Key, item.Lane = parentRequestKey(row.ID), RequestLaneParent
		out.Requests = append(out.Requests, item)
	}
	<-monitorRead
	out.MonitorObserved = observed
	if hErr != nil && !errors.Is(hErr, ErrTasksUnsupported) && !errors.Is(hErr, ErrTasksUnavailable) {
		// A monitor this read could not ask about leaves the parent's rows
		// standing and says the monitor was not observed — never an empty
		// handed-over list, which would read as "nothing is handed over".
		e.logger.Warn("chat: read the handed-over requests", "user", userID, "err", hErr)
	}
	out.Requests = append(out.Requests, handed...)
	out.HandedOver = len(handed)
	for _, item := range out.Requests {
		switch item.State {
		case RequestRunning:
			out.Running++
		case RequestQueued:
			out.Queued++
		}
	}
	out.Examined = len(out.Requests)
	return out, nil
}

// StopRequest conveys one intent to the single request messageID names.
//
// The session is taken from the signed-in user's own conversation and the
// receipt from that conversation's own row, so nothing in the request body can
// name another person's request or another session. intentID is the app's
// idempotency key: the same id with the same words is answered from the first
// delivery, and the same id with different words is a conflict rather than a
// second intent.
//
// A refusal is reported, never queued. The words did not reach a turn, and
// putting them behind the running one would deliver an instruction to stop to
// whatever runs next.
func (e *Engine) StopRequest(
	ctx context.Context, userID int64, key, intentID, text string,
) (StopOutcome, error) {
	var out StopOutcome
	words := strings.TrimSpace(text)
	if words == "" || len(words) > StopIntentTextMax {
		return out, fmt.Errorf("%w: words must be 1..%d characters", ErrStopInvalid, StopIntentTextMax)
	}
	if !workRecordID.MatchString(intentID) {
		return out, fmt.Errorf("%w: intent id must be 1..128 letters, digits, _ or -", ErrStopInvalid)
	}
	intentKey := stopKey{userID: userID, id: intentID}
	if prior, used, same := e.recallStop(intentKey, words); used {
		if !same {
			return out, ErrStopConflict
		}
		// The delivery the first attempt reached, without a second hop. The
		// platform would also replay it; this is the same bargain one step
		// earlier. Only a delivery is ever in this table (below), so a replay
		// can never be a refusal reported as one — which would be the one lie
		// this whole path exists to avoid.
		replay := prior
		replay.Delivery = StopReplayed
		replay.Message = nil
		return replay, nil
	}
	conv, err := e.store.Conversation(ctx, userID)
	if err != nil {
		return out, err
	}
	if conv.PlatformSessionID == "" {
		return out, ErrNoConversation
	}
	target, err := e.resolveStopTarget(ctx, userID, conv, key)
	if err != nil {
		return out, err
	}
	out.Key, out.Lane, out.MessageID = key, target.lane, target.messageID
	if target.ticket == "" {
		// Belt and braces for the one fallback that would be silently wrong: an
		// untargeted steer reaches whichever turn is up in the **parent** lane,
		// so a lane target with no receipt must refuse rather than send. The
		// resolver already only answers a monitor target with a receipt; this
		// makes it impossible rather than merely true today.
		return out, ErrRequestUnidentified
	}
	// The lane travels with the receipt because the receipt belongs to a lane:
	// both number their own turns, so a receipt sent without its lane could
	// reach the other conversation's request (platform AC-J9 2026-12-07).
	answer, status, err := e.steerPlatform(
		ctx, conv.PlatformSessionID, words, target.ticket, target.seq, target.lane)
	if err != nil {
		return out, fmt.Errorf("convey the intent: %w", err)
	}
	switch status {
	case http.StatusOK, http.StatusConflict:
		// Both are answers about this request. 200 is a delivery, 409 a named
		// refusal — and the refusal carries the receipt's own state, which is
		// the thing a person acts on.
	case http.StatusNotFound:
		// The platform no longer has this session, so the run that took the
		// request is gone with it.
		return out, ErrStopUnavailable
	case http.StatusUnprocessableEntity, http.StatusMethodNotAllowed, http.StatusNotImplemented:
		// A workload type that takes no mid-turn message, or a control plane
		// without the route. The session is fine; this path does not exist for
		// it.
		return out, ErrStopUnsupported
	case http.StatusBadRequest:
		// The platform could not read the receipt. That is this server's
		// doing, not the person's, so it is not reported as their refusal.
		return out, fmt.Errorf("%w: the platform could not read that request's receipt", ErrRequestUnidentified)
	default:
		return out, platformError("steer", status, answer.raw)
	}
	if answer.Target != nil {
		echoed := requestFromTarget(target, *answer.Target)
		out.Target = &echoed
		// An ending is reported by the target and by nothing else. A delivered
		// intent does not fill these in, which is what keeps "the turn was
		// told" apart from "the turn stopped".
		out.Ended = echoed.State == RequestDone
		out.EndStatus = echoed.EndStatus
	}
	switch {
	case answer.Status == steerApplied && answer.Replayed:
		// The run had already taken these words for this receipt. It reached
		// the turn once and must not be stored a second time.
		out.Delivery = StopReplayed
	case answer.Status == steerApplied:
		out.Delivery = StopDelivered
		// Delivered means it is part of that turn, so a parent intent reads as a
		// message that went out — the same thing the ordinary mid-turn path does
		// when the turn takes it. Stored without a receipt of its own: the turn's
		// receipt belongs to the request that started it.
		//
		// A handed-over request's turn is the **monitor's** conversation, not
		// this one, so nothing is stored for it: a bubble in the person's chat
		// would claim they said something there.
		if target.lane == RequestLaneParent {
			sent, aErr := e.store.AppendMessage(context.WithoutCancel(ctx), userID, conv.ID, RoleUser, words)
			if aErr != nil {
				e.logger.Error("chat: save a delivered stop intent", "user", userID, "err", aErr)
			} else {
				out.Message = &sent
			}
		}
	default:
		out.Delivery = StopRefused
		out.Reason = strings.TrimSpace(answer.Reason)
	}
	if out.Delivery != StopRefused {
		// Only a delivery is remembered, and that matters twice over.
		//
		// A remembered refusal would come back as `replayed` on the retry, which
		// reads as "the turn was told" — the exact confusion between a delivery
		// and an ending that the two fields above exist to prevent. And there is
		// nothing to be idempotent about: the words never reached a turn, so
		// asking again is one question, not two instructions. The answer the
		// second ask gets is also the better one, because the request has
		// meanwhile moved and the fresh refusal says where it is now.
		e.rememberStop(intentKey, stopRecord{text: words, outcome: out})
	}
	return out, nil
}

// requestRead is what asking about one row's receipt answered.
type requestRead struct {
	state steerTarget
	err   error
}

// receiptsUnreadable is whether a read's failure is about the session rather
// than about the one receipt it asked for.
func receiptsUnreadable(err error) bool {
	return errors.Is(err, ErrStopUnsupported) || errors.Is(err, ErrStopUnavailable)
}

// readRequestStates asks about every row's receipt, requestStateReads at a
// time, and answers in the order of rows.
//
// Reads start in row order and none starts after one has said the session
// cannot be asked at all. Those already started are left to finish, so the
// first such answer in row order is the one reading them in turn would reach.
func (e *Engine) readRequestStates(ctx context.Context, conv Session, rows []Message) []requestRead {
	out := make([]requestRead, len(rows))
	slots := make(chan struct{}, requestStateReads)
	var (
		wg         sync.WaitGroup
		unreadable atomic.Bool
	)
	for i, row := range rows {
		ticket, _, ok := row.Receipt()
		if !ok {
			continue
		}
		slots <- struct{}{}
		if unreadable.Load() {
			break
		}
		wg.Add(1)
		go func() {
			defer wg.Done()
			defer func() { <-slots }()
			state, err := e.readRequestState(ctx, conv.PlatformSessionID, ticket, conv.transcriptOffset)
			out[i] = requestRead{state: state, err: err}
			if receiptsUnreadable(err) {
				unreadable.Store(true)
			}
		}()
	}
	wg.Wait()
	return out
}

// readRequestState asks the session's own run where one receipt stands.
//
// It reads with the conversation's current cursor rather than from the start:
// the answer wanted is the receipt's, and the output beside it is a page this
// caller throws away. Nothing here stores a cursor — the catch-up owns that,
// and moving it from a read taken to answer a picker would skip turns the
// history has not stored yet.
func (e *Engine) readRequestState(
	ctx context.Context, sessionID, ticket string, offset int64,
) (steerTarget, error) {
	body, _ := json.Marshal(map[string]any{"ticket": ticket, "offset": offset})
	status, raw, err := e.platform.Do(ctx, http.MethodPost, "/sessions/"+url.PathEscape(sessionID)+"/read", body)
	if err != nil {
		return steerTarget{}, fmt.Errorf("read a request's receipt: %w", err)
	}
	switch status {
	case http.StatusOK:
	case http.StatusNotImplemented, http.StatusBadRequest:
		// A session whose pod does not resolve receipts on this path. Answering
		// about the page it did return would be answering about the whole
		// conversation when one request was asked about.
		return steerTarget{}, ErrStopUnsupported
	case http.StatusConflict, http.StatusNotFound:
		return steerTarget{}, ErrStopUnavailable
	default:
		return steerTarget{}, platformError("read", status, raw)
	}
	var decoded struct {
		Turn *steerTarget `json:"turn"`
	}
	if err := json.Unmarshal(raw, &decoded); err != nil {
		return steerTarget{}, fmt.Errorf("decode a request's receipt: %w", err)
	}
	if decoded.Turn == nil {
		// The pod answered its page and said nothing about the receipt. That is
		// a platform that does not resolve receipts here, not a request in an
		// unclear state.
		return steerTarget{}, ErrStopUnsupported
	}
	return *decoded.Turn, nil
}

// requestFrom is the one place a platform receipt state becomes one of this
// package's. Keeping it in one function is what makes Stoppable and State
// agree everywhere: a word the platform adds later maps to RequestUnknown and
// is not stoppable, rather than falling through to whatever the last reader
// assumed.
func requestFrom(row Message, target steerTarget) InFlightRequest {
	out := InFlightRequest{
		Key:       parentRequestKey(row.ID),
		Lane:      RequestLaneParent,
		MessageID: row.ID,
		Content:   row.Content,
		CreatedAt: row.CreatedAt,
		Seq:       target.Seq,
	}
	return withTargetState(out, target)
}

// requestFromTarget is the same mapping for a target this server resolved by
// key, so a handed-over request's echo is built from its own lane rather than
// from a conversation row it does not have.
func requestFromTarget(t stopTarget, target steerTarget) InFlightRequest {
	out := InFlightRequest{
		Key:       requestKeyOf(t),
		Lane:      t.lane,
		MessageID: t.messageID,
		Content:   t.content,
		Seq:       target.Seq,
	}
	if out.Seq == 0 {
		out.Seq = t.seq
	}
	return withTargetState(out, target)
}

func requestKeyOf(t stopTarget) string {
	if t.lane == RequestLaneParent {
		return parentRequestKey(t.messageID)
	}
	return ""
}

// withTargetState is the one place a platform receipt state becomes one of this
// package's.
func withTargetState(out InFlightRequest, target steerTarget) InFlightRequest {
	switch target.State {
	case platformTicketRunning:
		out.State, out.Stoppable = RequestRunning, true
	case platformTicketQueued:
		out.State = RequestQueued
	case platformTicketDone:
		out.State, out.EndStatus = RequestDone, target.EndStatus
	case platformTicketUnknownRun:
		out.State = RequestLost
	case platformTicketExpired:
		out.State = RequestExpired
	case platformTicketAbsent:
		out.State = RequestAbsent
	default:
		out.State = RequestUnknown
	}
	return out
}
