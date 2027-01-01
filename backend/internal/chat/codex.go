package chat

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/dlddu/pocket-aide/backend/internal/sessions"
)

// PRD-1 AC1·AC4 (2026-11-06 결정): the chat tab is one long-lived codex
// session per user on session-platform, called as the chat tab's tenant. The
// platform session holds the conversation; this package keeps the readable
// history in chat_messages and follows each turn in the platform transcript,
// whose turns are framed by `\x1esession-platform input|output|end seq=N` lines.

const (
	// workloadCodex is the name a create request gives session-platform's chat
	// Codex type. The platform takes it but has listed the session as
	// codex-manager since its 2026-11-17 rename (session-platform AC-J1), and
	// called the type "codex" before 2026-11-07. Adoption reads the list, so
	// it accepts all three.
	workloadCodex        = "codex-chat"
	workloadCodexManager = "codex-manager"
	legacyWorkloadCodex  = "codex"
	// chatPlugin is the marketplace bundle whose skills the chat session runs
	// with. The platform installs only what the create request names — it has
	// no default for codex-chat since session-platform AC-A5 (2026-11-14).
	chatPlugin   = "codex-session"
	turnSentinel = 0x1e
	turnLead     = "session-platform "
	// turnStatusOK is the one status= value on an end marker that means the
	// turn ran to its end (session-platform claudeTurnStatus: ok · timeout ·
	// canceled · error). Every other value, and a turn whose end marker never
	// came, is a reply the user must not read as the session's answer.
	turnStatusOK = "ok"
	defaultPoll  = 700 * time.Millisecond
	emptyReply   = "(응답이 비어 있습니다)"
	// brokenReply stands in when an interrupted turn produced nothing at all.
	// An empty failure has to read as a failure: the text for an empty but
	// finished turn would claim the session answered with nothing.
	brokenReply = "응답을 끝까지 받지 못했습니다. 잠시 뒤 다시 시도해 주세요."
	// interruptedNote closes a partial answer that stopped short. The apps that
	// predate Message.Interrupted draw content and nothing else, so a turn's
	// own mark is the only place the user can see it was cut off.
	interruptedNote = "중단됨"
	// interruptedTail is the note as a paragraph of its own. It is the only
	// form this server ever writes, which is what makes it safe to read back:
	// an answer whose own prose ends in the word ("다운로드가 중단됨") is not a
	// marked answer, and still gets a mark of its own.
	interruptedTail = "\n\n" + interruptedNote
	// steerApplied is session-platform's answer when the running turn took a
	// mid-turn message (AC-J9); anything else means it did not.
	steerApplied = "applied"
	// retryHold spaces out dispatches of a queued message whose last one
	// failed. The apps poll GET /api/chat about once a second while they
	// wait, and each poll could otherwise re-send to a refusing platform.
	retryHold = 30 * time.Second
	// defaultFollowOutage is how long the platform may stay unreadable before
	// a follow stops waiting for the turn it is following. A single failed
	// read is not the end of a turn: the platform answers 5xx or times out
	// for a few seconds while its control plane or the API server behind it
	// hiccups, and the turn goes on writing meanwhile (2026-12-01: one 500 at
	// 07:58 cut a three-hour turn off the chat screen while it kept running).
	defaultFollowOutage = 10 * time.Minute
	// followBackoffMax caps the wait between reads while the platform is
	// failing, so a recovered platform is noticed within this long.
	followBackoffMax = 30 * time.Second
	// defaultCatchUpEvery spaces out the transcript reads a re-read of the
	// chat makes (CatchUp). The idle poll is 15 s, so this lets every idle
	// poll look; what it holds back is a burst of sync taps, each of which
	// would otherwise be a platform read.
	defaultCatchUpEvery = 10 * time.Second
)

var (
	ErrBusy            = errors.New("a reply is still in progress")
	ErrNoConversation  = errors.New("no codex session yet")
	ErrQueueFull       = errors.New("a message is already queued")
	ErrNoQueuedMessage = errors.New("no message queued")
)

// PlatformError is a session-platform answer the caller should relay.
// AuthPoolExhausted marks the 503 for exhausted login slots, which the app
// shows differently from an unreachable platform.
type PlatformError struct {
	Op                string
	Status            int
	AuthPoolExhausted bool
}

func platformError(op string, status int, body []byte) *PlatformError {
	return &PlatformError{Op: op, Status: status, AuthPoolExhausted: sessions.AuthPoolExhausted(status, body)}
}

func (e *PlatformError) Error() string {
	return fmt.Sprintf("session platform %s: status %d", e.Op, e.Status)
}

// Platform is the slice of *sessions.Client the engine uses.
type Platform interface {
	Do(ctx context.Context, method, path string, body []byte) (int, []byte, error)
	// Upload streams a binary body — one photo — to the platform. It is
	// separate from Do because Do takes the body as bytes, and a 10 MiB photo
	// held whole in memory per send is exactly what streaming avoids.
	Upload(ctx context.Context, path string, body io.Reader) (int, []byte, error)
}

// Pending is a reply still being written.
//
// quiet marks a hold that is not a reply at all — an action that needs the
// session to itself for a moment (ArchiveSession). Pending leaves those out,
// because an app that drew one would show a reply being written where none is.
type Pending struct {
	Content   string `json:"content"`
	StartedAt int64  `json:"started_at"`
	// TopicID is the topic the reply belongs to; zero is a general one.
	TopicID int64 `json:"topic_id,omitempty"`

	quiet      bool
	origin     turnOrigin
	unnumbered bool
}

// PluginRefresh is session-platform's answer to a plugin refresh.
type PluginRefresh struct {
	State    string   `json:"state"`
	Revision string   `json:"revision,omitempty"`
	Added    []string `json:"added"`
	Updated  []string `json:"updated"`
	Removed  []string `json:"removed"`
}

type Engine struct {
	store    *Store
	platform Platform
	// attachments holds this server's transfer copies of a message's photos
	// until the write that names them goes out (attachments.go). Nil in a
	// deployment without them: a message that names one is then refused rather
	// than sent with its photos missing.
	attachments *Attachments
	logger      *slog.Logger
	poll        time.Duration
	now         func() time.Time
	// followOutage is how long a follow keeps retrying a platform that stays
	// unreadable before it gives the turn up (defaultFollowOutage).
	followOutage time.Duration

	mu    sync.Mutex
	turns map[int64]*Pending
	// materials holds what has been folded of each task's turns for the review
	// answer (task_materials.go), keyed by task id. In memory only and a saving
	// rather than a source: a restart costs the next read one walk of the turns
	// it would otherwise have resumed.
	materials map[string]materialsFold
	// retryAfter holds off the next dispatch of a message whose last one
	// failed, so a platform that keeps refusing is not hammered once per
	// poll. In memory only: a restart just means one earlier retry.
	retryAfter map[int64]time.Time
	// caughtUp is when CatchUp last read each user's transcript, and
	// catchUpEvery how long it waits before reading it again. In memory only:
	// a restart just means the next poll reads.
	caughtUp     map[int64]time.Time
	catchUpEvery time.Duration
	// stops is what each stop intent id already did, so a retry of the same
	// words answers from the first attempt instead of taking a second hop
	// (stop.go). stopOrder keeps the table bounded oldest-first. In memory
	// only: the durable guard is the platform's own replay of an identical
	// intent for the same receipt.
	stops     map[stopKey]stopRecord
	stopOrder []stopKey
	// sending holds the sends being made, so one key is sent by one request at
	// a time and mid-turn messages keep their order (send_keys.go).
	sending map[string]chan struct{}
	running sync.WaitGroup
}

func NewEngine(store *Store, platform Platform, logger *slog.Logger) *Engine {
	if logger == nil {
		logger = slog.Default()
	}
	return &Engine{
		store: store, platform: platform, logger: logger,
		poll: defaultPoll, now: time.Now, followOutage: defaultFollowOutage,
		turns: map[int64]*Pending{}, retryAfter: map[int64]time.Time{},
		caughtUp: map[int64]time.Time{}, catchUpEvery: defaultCatchUpEvery,
	}
}

// WithCatchUpEvery sets how long CatchUp waits between transcript reads, for
// tests.
func (e *Engine) WithCatchUpEvery(d time.Duration) *Engine {
	e.catchUpEvery = d
	return e
}

// WithAttachments gives the engine the store its sends upload photos from
// (attachments.go). Without it a message naming an attachment is refused.
func (e *Engine) WithAttachments(a *Attachments) *Engine {
	e.attachments = a
	return e
}

// Attachments is the store sends upload from, for the handlers that put photos
// into it and take them out again.
func (e *Engine) Attachments() *Attachments { return e.attachments }

// WithPoll shortens the transcript poll for tests.
func (e *Engine) WithPoll(d time.Duration) *Engine {
	e.poll = d
	return e
}

// WithFollowOutage shortens how long a follow rides out an unreadable
// platform, for tests.
func (e *Engine) WithFollowOutage(d time.Duration) *Engine {
	e.followOutage = d
	return e
}

// Wait blocks until every background turn has finished.
func (e *Engine) Wait() { e.running.Wait() }

// turnContext is what a background follow runs under. It is detached from the
// request that started the turn, because the reply outlives that HTTP call,
// and it carries no deadline of its own: a turn takes as long as the session
// takes to answer it, and this server must not declare an answer cut short
// while the platform is still writing it (PRD-1 AC1). Receiving a reply had a
// 40 minute limit until 2026-11-27, which is exactly that mistake — a session
// still working past it had the text it had produced stored as an interrupted
// answer, and the rest of the answer thrown away.
//
// What does end a follow is the platform's own word on the turn (an end marker
// whose status is not ok — canceled, error, the platform's own timeout), a
// read the platform refuses outright (the session is gone), or the platform
// staying unreadable for followOutage. A read that merely fails — a 5xx, a
// timeout, a dropped connection — is retried: until 2026-12-01 one such read
// ended the follow, and the rest of a turn still running was never shown.
// Each read is bounded by the platform client's per-request timeout.
func turnContext(ctx context.Context) context.Context {
	return context.WithoutCancel(ctx)
}

// Pending returns the reply in progress for userID, if any.
func (e *Engine) Pending(userID int64) *Pending {
	e.mu.Lock()
	defer e.mu.Unlock()
	if p, ok := e.turns[userID]; ok && !p.quiet {
		copied := *p
		copied.Content = hideTopicReport(copied.Content)
		return &copied
	}
	return nil
}

func (e *Engine) claim(userID int64) bool { return e.hold(userID, false) }

// claimQuiet takes the same one-at-a-time hold as claim for something that is
// not a reply, so no turn can start under it and the apps are not told a reply
// is being written.
func (e *Engine) claimQuiet(userID int64) bool { return e.hold(userID, true) }

func (e *Engine) hold(userID int64, quiet bool) bool {
	e.mu.Lock()
	defer e.mu.Unlock()
	if _, busy := e.turns[userID]; busy {
		return false
	}
	e.turns[userID] = &Pending{StartedAt: e.now().Unix(), quiet: quiet}
	return true
}

func (e *Engine) release(userID int64) {
	e.mu.Lock()
	delete(e.turns, userID)
	e.mu.Unlock()
}

func (e *Engine) appendPending(userID int64, text string) {
	e.mu.Lock()
	if p, ok := e.turns[userID]; ok {
		p.Content += text
	}
	e.mu.Unlock()
}

// resetPending clears a still-claimed turn's accumulated preview text before
// a dequeued message starts a new one in its place.
func (e *Engine) resetPending(userID int64) {
	e.mu.Lock()
	if p, ok := e.turns[userID]; ok {
		p.Content = ""
		p.TopicID, p.origin, p.unnumbered = 0, turnOrigin{}, false
		p.StartedAt = e.now().Unix()
	}
	e.mu.Unlock()
}

// Send stores the user's message, hands it to the codex session and follows
// the reply in the background; the reply lands in chat_messages when the
// turn ends. One turn per user at a time.
func (e *Engine) Send(ctx context.Context, userID int64, content string, attachments ...Attachment) (Message, error) {
	return e.send(ctx, userID, 0, content, attachments, "")
}

// send writes content as its own turn. sendID names a send the app has a key
// for; one already made is errSendKnown.
func (e *Engine) send(ctx context.Context, userID, topicID int64, content string, attachments []Attachment, sendID string) (Message, error) {
	if !e.claim(userID) {
		return Message{}, ErrBusy
	}
	started := false
	defer func() {
		if !started {
			e.release(userID)
		}
	}()
	conv, err := e.store.Conversation(ctx, userID)
	if err != nil {
		return Message{}, err
	}
	sessionID, offset := conv.PlatformSessionID, conv.transcriptOffset
	if sessionID != "" {
		// A turn this server lost track of (a restart mid-reply, or a follow
		// that gave up while the turn kept running) is finished first, so the
		// new prompt's reply is never attributed to it — and a turn still
		// running is followed again instead of having a new one queued behind
		// it with nothing on screen.
		offset, err = e.catchUp(ctx, userID, conv.ID, sessionID, offset, conv.transcriptDelivered)
		if errors.Is(err, errBusyHandedOff) {
			started = true // the background follower releases the claim
			return Message{}, ErrBusy
		}
		if err != nil {
			return Message{}, err
		}
	}
	e.setOrigin(userID, turnOrigin{topicID: topicID, ok: true}, false)
	var o openSend
	again := false
	if sendID != "" {
		o, again, err = e.keyedSend(ctx, userID, conv.ID, sendID)
		if err != nil {
			return Message{}, err
		}
	}
	if !again {
		out, err := e.compose(ctx, userID, turnOrigin{topicID: topicID}, content, attachments)
		if err != nil {
			return Message{}, err
		}
		req := newSendRequest(out, content, attachments)
		if sendID != "" {
			o = openSend{key: queuedKey(sendID), sessionID: sessionID, req: req, keyed: true}
			if sessionID != "" {
				// What an absent turn is judged against if the answer is lost.
				if answer, err := e.askSend(ctx, o); err == nil {
					o.epoch = answer.epoch
				}
			}
		} else if o, again, err = e.resend(ctx, userID, conv.ID, sessionID, req); err != nil {
			return Message{}, err
		} else if !again {
			id, err := randomID()
			if err != nil {
				return Message{}, err
			}
			o = openSend{key: queuedKey(id), sessionID: sessionID, req: req}
		}
	}
	o.offset = offset
	o, msg, err := e.post(ctx, userID, conv.ID, o, !again)
	if err != nil {
		return Message{}, err
	}
	sessionID, offset = o.sessionID, o.offset
	started = true
	e.running.Add(1)
	go func() {
		defer e.running.Done()
		defer e.release(userID)
		e.finishTurn(turnContext(ctx), userID, conv.ID, sessionID, offset, 0)
	}()
	return msg, nil
}

// finishTurn follows the turn at offset to its end and stores its reply.
// delivered is non-zero when that turn was given up on before and its output
// up to there is already stored: only what follows it becomes this reply.
func (e *Engine) finishTurn(ctx context.Context, userID, convID int64, sessionID string, offset, delivered int64) {
	f := &turnFollower{skipUntil: delivered}
	save := context.WithoutCancel(ctx)
	shown := false
	next, err := e.follow(ctx, sessionID, offset, f, func(text string) {
		// The turn that answers first is not always the one just sent: the
		// session may have started one of its own in between.
		if !shown {
			shown = true
			e.showOrigin(userID, e.turnOrigin(save, userID, convID, f, nil))
		}
		e.appendPending(userID, text)
	})
	// A topic report that had only begun to arrive was not shown, so it is not
	// delivered either: picking the turn up again reads it from its start.
	raw := f.reply.String()
	hidden := int64(len(raw) - len(hideTopicReport(raw)))
	if saveErr := e.saveReply(save, userID, convID, sessionID, f, err); saveErr != nil {
		e.logger.Error("chat: save codex reply", "user", userID, "err", saveErr)
	}
	if err != nil {
		// What arrived is stored above as an interrupted answer, but the
		// turn may well still be running: the platform was only unreadable.
		// The offset goes back to the turn's own input marker, so the next
		// catch-up recognises it and follows it again, and delivered records
		// how much of it the user already has — the turn is picked up again
		// rather than skipped, and nothing of it is stored twice. A follow
		// that never reached the turn's marker delivered nothing of it, and
		// keeps reading from where it stopped — unless it was picking a
		// given-up turn back up and failed before reaching it again, which
		// leaves that turn exactly as it was. delivered never moves back: a
		// picked-up turn that fails again early has stored nothing new.
		var saveErr error
		switch {
		case f.started():
			saveErr = e.store.SetAbandoned(save, userID, convID, sessionID, f.startedAt, max(f.base-hidden, delivered))
		case delivered > 0:
			saveErr = e.store.SetAbandoned(save, userID, convID, sessionID, offset, delivered)
		default:
			saveErr = e.store.SetPlatform(save, userID, convID, sessionID, f.base)
		}
		if saveErr != nil {
			e.logger.Error("chat: save transcript offset", "user", userID, "err", saveErr)
		}
		e.logger.Warn("chat: codex turn did not finish", "user", userID, "session", sessionID, "err", err)
		return
	}
	if saveErr := e.store.SetPlatform(save, userID, convID, sessionID, next); saveErr != nil {
		e.logger.Error("chat: save transcript offset", "user", userID, "err", saveErr)
	}
	e.resetPending(userID)
	e.drainQueued(save, userID, convID)
}

// steer offers content to the turn in progress so it can change where that
// turn is going (session-platform AC-J9). applied is true only when the
// platform says the running turn took it, and false when it says it did not.
// An error is not knowing: the turn may have it. With a ticket only that turn
// takes it, and an identical message it already has is not given to it twice:
// that one was not taken either.
func (e *Engine) steer(ctx context.Context, sessionID, content, ticket string) (applied bool, err error) {
	// A caller that goes away must not cut the answer off: the platform then
	// forgets a delivery its turn may have taken.
	answer, status, err := e.steerPlatform(context.WithoutCancel(ctx), sessionID, content, ticket, 0, "")
	if err != nil {
		return false, err
	}
	switch {
	case status == http.StatusOK && answer.Status == steerApplied:
		return !answer.Replayed, nil
	case status == http.StatusConflict && steerAnswerLost(answer.Reason):
		return false, fmt.Errorf("session platform steer: %s", answer.Reason)
	case status >= 400 && status < 500 && status != http.StatusRequestTimeout:
		return false, nil
	default:
		return false, platformError("steer", status, answer.raw)
	}
}

// steerAnswerLost reports whether a rejection only says that nobody was left to
// answer. The platform reports a runner that ended after it was handed the
// message (data-plane/cmd/agent/codex_steer.go errSteerRunnerGone), and a codex
// that did (codex-runner/runner.mjs), the same way as a refusal.
func steerAnswerLost(reason string) bool {
	return strings.Contains(reason, "the runner stopped before it answered") || strings.Contains(reason, "codex app-server exited")
}

// steerAnswer is the platform's answer to one mid-turn message (AC-J9), and it
// says two different things: Status is what became of the **delivery**, Target
// is where the **request** it named stands. A turn that was given an intent to
// stop has not thereby stopped, so nothing but the target's own state and end
// status reports an ending.
type steerAnswer struct {
	Status   string       `json:"status"`
	Reason   string       `json:"reason"`
	Ticket   string       `json:"ticket"`
	Replayed bool         `json:"replayed"`
	Target   *steerTarget `json:"target"`

	// raw is the body as it arrived, for the error paths that relay it.
	raw []byte
}

// steerTarget is the receipt the platform resolved, in its own words. Keep the
// state vocabulary in step with dlddu/session-platform
// `data-plane/cmd/agent/turn_ticket.go`.
type steerTarget struct {
	Ticket    string `json:"ticket"`
	Epoch     string `json:"epoch"`
	Seq       int    `json:"seq"`
	State     string `json:"state"`
	EndStatus string `json:"endStatus"`
}

// steerPlatform is the one hop. ticket empty is AC-J9's original shape — the
// message goes to whichever turn is running — and is byte-for-byte the body
// this server has always sent, so the existing caller is unchanged. A ticket
// makes the platform resolve that receipt before writing anything and refuse,
// with the receipt's own state, rather than reaching another request's turn.
func (e *Engine) steerPlatform(
	ctx context.Context, sessionID, content, ticket string, seq int, lane string,
) (steerAnswer, int, error) {
	payload := map[string]any{"text": content}
	if ticket != "" {
		payload["ticket"] = ticket
		// The lane the receipt belongs to (platform AC-J9 2026-12-07). Only the
		// monitor's is named: the parent is the platform's default, so a parent
		// intent keeps the body it has always sent and a platform that predates
		// lanes still takes it.
		if lane == RequestLaneMonitor {
			payload["lane"] = lane
		}
		// Only when the write told us one. A turn number this server never
		// kept must not be invented: the platform holds a caller to a number
		// it supplies, and a wrong one is a refusal rather than a guess.
		if seq > 0 {
			payload["seq"] = seq
		}
	}
	body, _ := json.Marshal(payload)
	status, raw, err := e.platform.Do(ctx, http.MethodPost, "/sessions/"+url.PathEscape(sessionID)+"/steer", body)
	if err != nil {
		return steerAnswer{}, status, err
	}
	answer := steerAnswer{raw: raw}
	if status == http.StatusOK || status == http.StatusConflict {
		// Both carry a body; a pod too old to answer in JSON gives a line,
		// which leaves Status empty and is read as a rejection.
		var decoded steerAnswer
		if json.Unmarshal(raw, &decoded) == nil {
			decoded.raw = raw
			answer = decoded
		}
	}
	return answer, status, nil
}

// Queue is what a send does while a reply is in progress. It tries three
// things in order, and the first that works wins (PRD-1 AC1):
//
//  1. send it as its own turn, when no reply is in progress;
//  2. put it into the reply in progress, so that reply changes course
//     (session-platform AC-J9) — the message is then part of that turn and
//     shows up as a sent message;
//  3. hold it for right after, as the queued message the user can cancel.
//
// A message the reply in progress may have taken without saying so is held
// too, as QueuedUnconfirmed, and never sent by itself.
//
// At most one message waits at a time; a second arrival while one is already
// queued is ErrQueueFull.
func (e *Engine) Queue(ctx context.Context, userID int64, content string, attachments ...Attachment) (Message, *QueuedMessage, error) {
	return e.QueueInTopic(ctx, userID, 0, content, attachments...)
}

// QueueInTopic is Queue for a message sent in a topic, which has to be the
// active one. Zero is a general message.
func (e *Engine) QueueInTopic(ctx context.Context, userID, topicID int64, content string, attachments ...Attachment) (Message, *QueuedMessage, error) {
	return e.queueInTopic(ctx, userID, topicID, content, attachments, "")
}

// queueInTopic is QueueInTopic for the send named sendID, when the app has a
// key for it.
func (e *Engine) queueInTopic(
	ctx context.Context, userID, topicID int64, content string, attachments []Attachment, sendID string,
) (Message, *QueuedMessage, error) {
	if topicID != 0 {
		topic, err := e.store.Topic(ctx, userID, topicID)
		if err != nil {
			return Message{}, nil, err
		}
		if topic.State != TopicActive {
			return Message{}, nil, ErrTopicNotActive
		}
	}
	msg, err := e.send(ctx, userID, topicID, content, attachments, sendID)
	if err == nil {
		return msg, nil, nil
	}
	if !errors.Is(err, ErrBusy) {
		return Message{}, nil, err
	}
	conv, cErr := e.store.Conversation(ctx, userID)
	if cErr != nil {
		return Message{}, nil, cErr
	}
	id := sendID
	if id == "" {
		if id, err = randomID(); err != nil {
			return Message{}, nil, err
		}
	} else if known, err := e.store.sendMade(ctx, userID, sendID); err != nil {
		return Message{}, nil, err
	} else if known {
		// The reply in progress may be this send's own.
		return Message{}, nil, errSendKnown
	}
	q := QueuedMessage{ID: id, Content: content, QueuedAt: e.now().Unix(), AttachmentIDs: attachmentIDs(attachments), TopicID: topicID}
	// The reply in progress may take the message and change course with it —
	// but mid-turn delivery carries text only, so a message with photos is not
	// offered to it at all. The platform refuses such a steer itself (422,
	// session-platform AC-J5), and this skips the round trip that would only be
	// refused: the message goes to the queue with its photos still attached.
	if conv.PlatformSessionID != "" && len(attachments) == 0 {
		unlock, err := e.lockSending(ctx, steerLock(userID))
		if err != nil {
			return Message{}, nil, err
		}
		defer unlock()
	}
	// A reply belongs to one topic, so a message from another one waits for it
	// to end instead of turning it. So does one sent while an investigation is
	// answered, or a turn the session started for a topic by itself. A topic's
	// message names the turn it is for: a turn the session starts in between is
	// then refused to it. Without a receipt to name, it waits. A general
	// message does the same once there are topics a turn could belong to. Before
	// that, and on a platform that never gave a receipt, it goes to whichever
	// turn is running, as it always has.
	running := e.Pending(userID)
	offer, ticket := running == nil || running.TopicID == topicID && running.origin.kind == "", ""
	if offer {
		names := true
		if topicID == 0 {
			if names, err = e.store.namesTurns(ctx, userID, conv.ID); err != nil {
				return Message{}, nil, err
			}
		}
		if names {
			if running != nil && running.origin.ok {
				ticket = running.origin.ticket
			}
			offer = ticket != ""
		}
	}
	if conv.PlatformSessionID != "" && len(attachments) == 0 && offer {
		if sent, held, err := e.steerOnce(ctx, userID, conv, q, ticket); err != nil || held != nil || sent.ID != 0 {
			return sent, held, err
		}
	}
	taken, sErr := e.store.queueMessage(ctx, userID, conv.ID, q)
	if sErr != nil {
		return Message{}, nil, sErr
	}
	if !taken {
		return Message{}, nil, ErrQueueFull
	}
	// The turn in progress may have ended between the busy check above and
	// the write just made, in which case nothing is left running to drain
	// this message — claim it ourselves and start its turn if so. Whichever
	// of this and the turn's own drainQueued call sees the row first wins;
	// claim() makes that exclusive.
	if e.claim(userID) {
		e.running.Add(1)
		go func() {
			defer e.running.Done()
			defer e.release(userID)
			e.drainQueued(context.WithoutCancel(ctx), userID, conv.ID)
		}()
	}
	return Message{}, &q, nil
}

// CancelQueued drops the queued message named by id, if it is still waiting
// — once drainQueued has taken it there is nothing left to cancel, and the
// caller sees ErrNoQueuedMessage rather than losing whatever took its place.
func (e *Engine) CancelQueued(ctx context.Context, userID int64, id string) error {
	conv, err := e.store.Conversation(ctx, userID)
	if err != nil {
		return err
	}
	cleared, err := e.store.ClearQueued(ctx, userID, conv.ID, id)
	if err != nil {
		return err
	}
	if !cleared {
		return ErrNoQueuedMessage
	}
	e.forgetRetry(userID)
	return nil
}

// ResumeQueued dispatches a message left waiting with no turn running behind
// it — what a restart leaves, since the turn that would have drained it died
// with the process. The apps' GET /api/chat poll is what calls this, so the
// wait resumes without the user having to send anything.
func (e *Engine) ResumeQueued(ctx context.Context, userID, convID int64) {
	if !e.retryDue(userID) {
		return
	}
	queued, err := e.store.GetQueued(ctx, userID, convID)
	if err != nil || queued == nil {
		return
	}
	if !e.claim(userID) {
		return // a turn is running; its own drainQueued will take this one
	}
	e.running.Add(1)
	go func() {
		defer e.running.Done()
		defer e.release(userID)
		e.drainQueued(turnContext(ctx), userID, convID)
	}()
}

func (e *Engine) retryDue(userID int64) bool {
	e.mu.Lock()
	defer e.mu.Unlock()
	return !e.now().Before(e.retryAfter[userID])
}

func (e *Engine) holdRetry(userID int64) {
	e.mu.Lock()
	e.retryAfter[userID] = e.now().Add(retryHold)
	e.mu.Unlock()
}

func (e *Engine) forgetRetry(userID int64) {
	e.mu.Lock()
	delete(e.retryAfter, userID)
	e.mu.Unlock()
}

// drainQueued sends the message waiting behind the turn that just ended, if
// any, and follows its reply the same way a fresh Send would. The claim for
// userID must already be held by the caller.
func (e *Engine) drainQueued(ctx context.Context, userID, convID int64) {
	// A turn given up on mid-way may still be running. The waiting message
	// goes after it, as it would have had the follow never stopped: follow
	// that turn first, and its own end drains the queue.
	if conv, err := e.store.GetSession(ctx, userID, convID); err == nil && conv.PlatformSessionID != "" && conv.transcriptDelivered > 0 {
		e.finishTurn(ctx, userID, convID, conv.PlatformSessionID, conv.transcriptOffset, conv.transcriptDelivered)
		return
	}
	queued, err := e.store.GetQueued(ctx, userID, convID)
	if err != nil {
		e.logger.Error("chat: queued message", "user", userID, "err", err)
		return
	}
	if queued == nil {
		e.startInvestigation(ctx, userID, convID)
		return
	}
	// The message stays where it waits until post hands it over to a send, so
	// nothing that goes wrong before then can lose it. A message that did not
	// go out waits for the next turn end or poll.
	conv, err := e.store.GetSession(ctx, userID, convID)
	if err != nil {
		e.logger.Error("chat: dequeue lookup conversation", "user", userID, "err", err)
		e.holdRetry(userID)
		return
	}
	o, again, err := e.queuedSend(ctx, userID, convID, conv, queued)
	if err != nil {
		e.logger.Error("chat: prepare dequeued message", "user", userID, "err", err)
		e.holdRetry(userID)
		return
	}
	if again && o.refused && o.attempts >= maxSendAttempts {
		return
	}
	if o.req.Steer {
		// The turn it was offered to may have it. It is the person's to cancel.
		e.holdRetry(userID)
		e.startInvestigation(ctx, userID, convID)
		return
	}
	// The session is asked first, always: what it says now is what an absent
	// turn can be judged against if the answer to the write is lost.
	if o.sessionID != "" {
		answer, err := e.askSend(ctx, o)
		var gone *PlatformError
		switch {
		case err != nil && !again && errors.As(err, &gone) && gone.Status == http.StatusNotFound:
			// post opens a new session.
		case err != nil:
			e.logger.Warn("chat: session unreadable; the message keeps waiting", "user", userID, "session", o.sessionID, "err", err)
			e.holdRetry(userID)
			return
		case answer.fate == fateTaken:
			// Its turn is read like one the session ran by itself, by the next
			// catch-up: it may have ended long ago.
			e.forgetRetry(userID)
			if _, err := e.recordSend(ctx, userID, convID, o, answer.receipt); err != nil {
				e.logger.Error("chat: save dequeued message", "user", userID, "err", err)
			}
			return
		case again && !o.refused && (answer.fate != fateNotTaken || o.attempts >= maxSendAttempts):
			e.logger.Warn("chat: message may have gone out; holding it", "user", userID, "session", o.sessionID, "fate", int(answer.fate))
			e.holdRetry(userID)
			return
		}
		o.epoch, o.refused = answer.epoch, o.refused || answer.fate == fateNotTaken
	}
	if again && o.sessionID != conv.PlatformSessionID {
		o.sessionID, o.epoch = conv.PlatformSessionID, ""
	}
	o.offset = conv.transcriptOffset
	e.setOrigin(userID, turnOrigin{topicID: queued.TopicID, ok: true}, false)
	// A dequeued message is its own turn, so it gets its own receipt and can
	// be named as its own request — the same as one sent straight away.
	// The photos resolved for this dispatch are recorded with it: a message
	// that waited behind a turn is no less the sender's for having waited, and
	// a re-open has to name what it carried the same way.
	o, _, err = e.post(ctx, userID, convID, o, !again)
	switch {
	case errors.Is(err, errNotWaiting):
		return
	case err != nil:
		e.logger.Error("chat: dequeued message write failed", "user", userID, "err", err)
		e.holdRetry(userID)
		return
	}
	e.forgetRetry(userID)
	e.finishTurn(ctx, userID, convID, o.sessionID, o.offset, 0)
}

// queuedSend is the request a waiting message goes out as. again is one that
// was written before: it goes out exactly as it did then.
func (e *Engine) queuedSend(ctx context.Context, userID, convID int64, conv Session, queued *QueuedMessage) (o openSend, again bool, err error) {
	open, err := e.store.openSends(ctx, userID, convID)
	if err != nil {
		return openSend{}, false, err
	}
	for _, o := range open {
		if o.key == queuedKey(queued.ID) {
			return o, true, nil
		}
	}
	// The photos this message was queued with are resolved again here rather
	// than carried in memory: the turn that queued them may have died with the
	// process, and the ids in the row are what survived (attachments.go).
	attachments, err := e.queuedAttachments(ctx, userID, convID, queued)
	if err != nil {
		return openSend{}, false, err
	}
	out, err := e.compose(ctx, userID, turnOrigin{topicID: queued.TopicID}, queued.Content, attachments)
	if err != nil {
		return openSend{}, false, err
	}
	req := newSendRequest(out, queued.Content, attachments)
	req.Queued = queued
	return openSend{key: queuedKey(queued.ID), sessionID: conv.PlatformSessionID, req: req}, false, nil
}

// CatchUp brings into the history the turns the session ran without a send
// from this server behind them — a scheduled loop waking the session, most
// often — so a re-read of the chat shows them (PRD-1 AC1, 2026-12-03 개정).
// Until then only a send read the transcript, so such a turn stayed out of
// the history until the user next sent something, and the chat said nothing
// new however often it was re-read.
//
// It reads the same way a send's catch-up does: finished turns are stored as
// replies, and a turn still running is followed in the background, its text
// showing as the reply in progress. It does nothing while a turn of this
// server is running (that turn's follow stores everything), when the
// conversation has no session yet, or when the transcript was read less than
// catchUpEvery ago.
//
// It never wakes an archived session: a read of a snapshot session restores
// it, which is the user's explicit act (PRD-12 AC9), so the session's state is
// looked up first — a passive call — and only an active or idle session is
// read. A read does promote an idle session to active; that is the price of
// seeing what it did, paid at most once per catchUpEvery and only while the
// chat screen is polling.
func (e *Engine) CatchUp(ctx context.Context, userID int64) {
	if e.platform == nil || !e.catchUpDue(userID) {
		return
	}
	if !e.claim(userID) {
		return
	}
	handedOff := false
	defer func() {
		if !handedOff {
			e.release(userID)
		}
	}()
	e.markCaughtUp(userID)
	conv, err := e.store.Conversation(ctx, userID)
	if err != nil || conv.PlatformSessionID == "" {
		return
	}
	if !e.readable(ctx, conv.PlatformSessionID) {
		return
	}
	_, err = e.catchUp(ctx, userID, conv.ID, conv.PlatformSessionID, conv.transcriptOffset, conv.transcriptDelivered)
	switch {
	case errors.Is(err, errBusyHandedOff):
		handedOff = true // the background follower releases the claim
	case err != nil:
		e.logger.Warn("chat: catch up on the session's own turns", "user", userID, "session", conv.PlatformSessionID, "err", err)
	}
}

func (e *Engine) catchUpDue(userID int64) bool {
	e.mu.Lock()
	defer e.mu.Unlock()
	last, ok := e.caughtUp[userID]
	return !ok || !e.now().Before(last.Add(e.catchUpEvery))
}

func (e *Engine) markCaughtUp(userID int64) {
	e.mu.Lock()
	e.caughtUp[userID] = e.now()
	e.mu.Unlock()
}

// readable says whether reading sessionID's transcript leaves the session
// where it is, short of promoting an idle one: only an active or idle session
// is. Anything else — a snapshot, a session the platform no longer has, an
// answer that cannot be read — is not, and is left alone.
func (e *Engine) readable(ctx context.Context, sessionID string) bool {
	status, raw, err := e.platform.Do(ctx, http.MethodGet, "/sessions/"+url.PathEscape(sessionID), nil)
	if err != nil || status != http.StatusOK {
		return false
	}
	var s sessions.Session
	if json.Unmarshal(raw, &s) != nil {
		return false
	}
	return s.State == "active" || s.State == "idle"
}

// catchUp reads what the transcript holds past offset. Finished turns are
// saved as replies; an unfinished one is followed in the background and the
// caller is told the user is busy. delivered is the transcript's
// transcriptDelivered: output before it is already stored and is not stored
// again.
func (e *Engine) catchUp(ctx context.Context, userID, convID int64, sessionID string, offset, delivered int64) (int64, error) {
	// A send whose answer was lost may be one of the turns about to be read.
	if _, err := e.settleSends(ctx, userID, convID); err != nil {
		return offset, err
	}
	payload, _, status, err := e.read(ctx, sessionID, offset)
	if err != nil {
		return offset, err
	}
	if status == http.StatusNotFound {
		return offset, nil
	}
	if status != http.StatusOK {
		return offset, &PlatformError{Op: "read", Status: status}
	}
	// Once the read is in hand, its turns and the offset past them are stored
	// even if the caller goes away: a poll the app abandoned half way must not
	// leave turns stored with the offset still before them, or the next
	// catch-up stores them a second time.
	save := context.WithoutCancel(ctx)
	pos := offset
	data := []byte(payload)
	for {
		f := &turnFollower{base: pos, skipUntil: delivered}
		done := f.feed(data, nil)
		if !f.started() {
			break
		}
		if !done {
			// Still running: follow it from where it started.
			turnStart := f.startedAt
			// The turns stored above are consumed before the hand-off, not
			// after it. The background follow can end in an error, which
			// leaves the offset where that follow found it — and the next
			// catch-up would then read these finished turns again and store
			// every one of them a second time.
			if turnStart != offset {
				if err := e.store.SetPlatform(save, userID, convID, sessionID, turnStart); err != nil {
					return offset, err
				}
			}
			e.showOrigin(userID, e.turnOrigin(save, userID, convID, f, nil))
			e.running.Add(1)
			go func() {
				defer e.running.Done()
				defer e.release(userID)
				e.finishTurn(turnContext(ctx), userID, convID, sessionID, turnStart, delivered)
			}()
			return turnStart, errBusyHandedOff
		}
		// Read out of the transcript rather than followed live, but the same
		// turn either way: history and the live path get one rule.
		if err := e.saveReply(save, userID, convID, sessionID, f, nil); err != nil {
			return offset, err
		}
		data = data[f.end-pos:]
		pos = f.end
	}
	if pos != offset {
		if err := e.store.SetPlatform(save, userID, convID, sessionID, pos); err != nil {
			return offset, err
		}
	}
	return pos, nil
}

// errBusyHandedOff is ErrBusy after the claim passed to a background follower.
var errBusyHandedOff = fmt.Errorf("%w (resuming an earlier turn)", ErrBusy)

func (e *Engine) follow(ctx context.Context, sessionID string, offset int64, f *turnFollower, emit func(string)) (int64, error) {
	f.base = offset
	cursor := offset
	var failingSince time.Time
	backoff := e.poll
	for {
		wait := e.poll
		payload, next, status, err := e.read(ctx, sessionID, cursor)
		if err == nil && status == http.StatusOK {
			if !failingSince.IsZero() {
				e.logger.Info("chat: transcript readable again", "session", sessionID, "after", e.now().Sub(failingSince))
				failingSince, backoff = time.Time{}, e.poll
			}
			if f.feed([]byte(payload), emit) {
				return f.end, nil
			}
			cursor = next
		} else {
			if ctxErr := ctx.Err(); ctxErr != nil {
				return 0, ctxErr
			}
			if err == nil {
				err = &PlatformError{Op: "read", Status: status}
			}
			if !transientRead(status) {
				return 0, err
			}
			now := e.now()
			if failingSince.IsZero() {
				failingSince = now
				e.logger.Warn("chat: transcript read failed; retrying", "session", sessionID, "err", err)
			}
			if now.Sub(failingSince) >= e.followOutage {
				return 0, err
			}
			wait, backoff = backoff, min(backoff*2, followBackoffMax)
		}
		select {
		case <-ctx.Done():
			return 0, ctx.Err()
		case <-time.After(wait):
		}
	}
}

// transientRead reports whether a failed transcript read is worth retrying.
// status is 0 when no answer arrived at all (a dropped connection, a client
// timeout, a body that would not decode). A missing session (404) or any other
// refusal of the request itself will not change by asking again.
func transientRead(status int) bool {
	switch {
	case status == 0, status == http.StatusRequestTimeout, status == http.StatusTooManyRequests:
		return true
	case status >= 300 && status < 400, status >= 500:
		return true
	}
	return false
}

func (e *Engine) read(ctx context.Context, sessionID string, offset int64) (string, int64, int, error) {
	body, _ := json.Marshal(map[string]int64{"offset": offset})
	status, raw, err := e.platform.Do(ctx, http.MethodPost, "/sessions/"+url.PathEscape(sessionID)+"/read", body)
	if err != nil || status != http.StatusOK {
		return "", 0, status, err
	}
	var out struct {
		Payload    string `json:"payload"`
		NextOffset int64  `json:"nextOffset"`
	}
	if err := json.Unmarshal(raw, &out); err != nil {
		return "", 0, 0, fmt.Errorf("decode read: %w", err)
	}
	return out.Payload, out.NextOffset, status, nil
}

// queuedAttachments resolves the photos a waiting message was queued with.
//
// A copy the 24-hour sweep has already dropped is the one case where a queued
// message cannot go out as it was. Rather than send the words without the
// picture — the thing this whole path exists to prevent — the dispatch fails
// and the message stays queued, which is what the apps already show as waiting.
func (e *Engine) queuedAttachments(ctx context.Context, userID, convID int64, queued *QueuedMessage) ([]Attachment, error) {
	if len(queued.AttachmentIDs) == 0 {
		return nil, nil
	}
	if e.attachments == nil {
		return nil, errors.New("chat attachments are not configured")
	}
	return e.attachments.Resolve(ctx, userID, convID, queued.AttachmentIDs)
}

// writeWithAttachments is the whole of a message's delivery when it carries
// photos: upload each one to the session's own pod, then write the message
// naming the digests the pod answered with (session-platform AC-J5).
//
// The order matters and is not an implementation detail — the write is what
// binds a photo to a turn, so a photo has to be in the pod before the write
// that names it. An upload that fails fails the whole send, which is what puts
// the message back in the queue with its photos still attached rather than
// delivering the words without the picture. sent is whether the write itself was
// attempted: before it the platform cannot have taken the message.
func (e *Engine) writeWithAttachments(ctx context.Context, sessionID, key, content string, attachments []Attachment) (sent bool, status int, body []byte, err error) {
	if len(attachments) == 0 {
		status, body, err = e.write(ctx, sessionID, key, content)
		return true, status, body, err
	}
	if e.attachments == nil {
		return false, 0, nil, errors.New("chat attachments are not configured")
	}
	digests := make([]string, 0, len(attachments))
	for _, att := range attachments {
		digest, status, body, err := e.uploadAttachment(ctx, sessionID, att)
		if err != nil {
			return false, 0, nil, err
		}
		if status != http.StatusOK {
			// 404 is answered by the caller, which opens a new session and tries
			// the whole upload-then-write again; everything else is the sender's
			// or the platform's and is relayed as it stands.
			return false, status, body, nil
		}
		digests = append(digests, digest)
	}
	status, body, err = e.writeNamingAttachments(ctx, sessionID, key, content, digests)
	return true, status, body, err
}

// uploadAttachment streams one stored photo to the session's pod and returns
// the digest the pod computed. The bytes go straight from the file to the
// request body — they are never held whole in memory here, and never logged.
func (e *Engine) uploadAttachment(ctx context.Context, sessionID string, att Attachment) (string, int, []byte, error) {
	file, err := e.attachments.Open(att)
	if err != nil {
		return "", 0, nil, err
	}
	defer func() { _ = file.Close() }()
	// The name rides along as a label: the platform introduces a document's
	// extracted text to the model under it ("[첨부 문서: 계약서.pdf]"), and a
	// turn carrying two contracts is only answerable if they can be told apart.
	// It is sanitised on both sides and reaches no path (AC-J5).
	path := "/sessions/" + url.PathEscape(sessionID) + "/attachments?filename=" + url.QueryEscape(att.Filename)
	status, raw, err := e.platform.Upload(ctx, path, file)
	if err != nil {
		return "", 0, nil, err
	}
	if status != http.StatusOK {
		return "", status, raw, nil
	}
	var out struct {
		Attachment struct {
			Digest string `json:"digest"`
			Bytes  int64  `json:"bytes"`
		} `json:"attachment"`
	}
	if err := json.Unmarshal(raw, &out); err != nil || out.Attachment.Digest == "" {
		return "", 0, nil, fmt.Errorf("decode attachment upload: %w", err)
	}
	// The pod reports what it stored. A different count than this server sent
	// means the photo did not arrive whole, and showing the model a truncated
	// picture is worse than refusing.
	if out.Attachment.Bytes != att.Bytes {
		return "", 0, nil, fmt.Errorf("attachment %s arrived as %d bytes, sent %d", att.ID, out.Attachment.Bytes, att.Bytes)
	}
	return out.Attachment.Digest, status, raw, nil
}

// writeNamingAttachments is the write that shows the turn its photos.
func (e *Engine) writeNamingAttachments(ctx context.Context, sessionID, key, content string, digests []string) (int, []byte, error) {
	body, _ := json.Marshal(map[string]any{"payload": content, "turnKey": key, "attachments": digests})
	return e.platform.Do(ctx, http.MethodPost, "/sessions/"+url.PathEscape(sessionID)+"/write", body)
}

func (e *Engine) write(ctx context.Context, sessionID, key, content string) (int, []byte, error) {
	body, _ := json.Marshal(map[string]string{"payload": content, "turnKey": key})
	return e.platform.Do(ctx, http.MethodPost, "/sessions/"+url.PathEscape(sessionID)+"/write", body)
}

// writeReceipt is the receipt a write answered with (session-platform AC-N11):
// the name a later intent can use for *this* request. A platform that does not
// answer one leaves it empty, and the request is then one this server cannot
// name — which stop.go says rather than guesses.
type writeReceipt struct {
	Ticket string `json:"ticket"`
	Seq    int    `json:"accepted_seq"`
}

func decodeWriteReceipt(raw []byte) writeReceipt {
	var out writeReceipt
	if json.Unmarshal(raw, &out) != nil {
		return writeReceipt{}
	}
	if out.Seq < 0 {
		out.Seq = 0
	}
	return out
}

func sessionName(userID int64) string {
	return "pocket-aide-chat-" + strconv.FormatInt(userID, 10)
}

func randomID() (string, error) {
	b := make([]byte, 16)
	if _, err := rand.Read(b); err != nil {
		return "", fmt.Errorf("read random: %w", err)
	}
	return hex.EncodeToString(b), nil
}

// openSession gives the conversation a codex session. Creating one can
// outlast the gateway in front of the platform (a cold control plane, a pod
// pulling its image) while the session is still made, so a session already
// carrying this user's name is adopted — before creating, and again when a
// create fails — instead of leaving it orphaned. An adopted session is read
// from its current end.
//
// It does not stop when the caller goes away: the platform finishes the create
// regardless, and a session nobody recorded keeps the one login slot the next
// send needs.
func (e *Engine) openSession(ctx context.Context, userID, convID int64) (string, int64, error) {
	ctx = context.WithoutCancel(ctx)
	if id, end, ok := e.adoptSession(ctx, userID); ok {
		return id, end, e.store.SetPlatform(ctx, userID, convID, id, end)
	}
	body, _ := json.Marshal(map[string]any{"name": sessionName(userID), "workloadType": workloadCodex, "plugins": []string{chatPlugin}})
	status, raw, err := e.platform.Do(ctx, http.MethodPost, "/sessions", body)
	if err == nil && status != http.StatusCreated && status != http.StatusOK {
		err = platformError("create", status, raw)
	}
	if err != nil {
		if id, end, ok := e.adoptSession(ctx, userID); ok {
			e.logger.Warn("chat: adopted a codex session whose create failed", "user", userID, "session", id, "err", err)
			return id, end, e.store.SetPlatform(ctx, userID, convID, id, end)
		}
		return "", 0, err
	}
	var created struct {
		ID string `json:"id"`
	}
	if err := json.Unmarshal(raw, &created); err != nil || created.ID == "" {
		return "", 0, fmt.Errorf("decode created session: %w", err)
	}
	return created.ID, 0, e.store.SetPlatform(ctx, userID, convID, created.ID, 0)
}

// adoptSession finds the newest codex session named for userID among those
// the platform shows this caller, and where its transcript ends.
func (e *Engine) adoptSession(ctx context.Context, userID int64) (string, int64, bool) {
	status, raw, err := e.platform.Do(ctx, http.MethodGet, "/sessions", nil)
	if err != nil || status != http.StatusOK {
		return "", 0, false
	}
	var list struct {
		Sessions []struct {
			ID           string `json:"id"`
			Name         string `json:"name"`
			WorkloadType string `json:"workloadType"`
			CreatedAt    string `json:"createdAt"`
		} `json:"sessions"`
	}
	if json.Unmarshal(raw, &list) != nil {
		return "", 0, false
	}
	id, newest := "", time.Time{}
	for _, s := range list.Sessions {
		created, _ := time.Parse(time.RFC3339Nano, s.CreatedAt)
		if s.Name == sessionName(userID) && chatWorkload(s.WorkloadType) && (id == "" || created.After(newest)) {
			id, newest = s.ID, created
		}
	}
	if id == "" {
		return "", 0, false
	}
	_, end, status, err := e.read(ctx, id, 0)
	if err != nil || status != http.StatusOK {
		return "", 0, false
	}
	return id, end, true
}

// chatWorkload reports whether the platform's name for a listed session's type
// is one of the chat Codex type's.
func chatWorkload(name string) bool {
	return name == workloadCodexManager || name == workloadCodex || name == legacyWorkloadCodex
}

// RefreshPlugins asks the codex session to fetch its plugin skills again,
// keeping the conversation (session-platform AC-J7). Between turns only.
func (e *Engine) RefreshPlugins(ctx context.Context, userID int64) (PluginRefresh, error) {
	conv, err := e.store.Conversation(ctx, userID)
	if err != nil {
		return PluginRefresh{}, err
	}
	if conv.PlatformSessionID == "" {
		return PluginRefresh{}, ErrNoConversation
	}
	if !e.claim(userID) {
		return PluginRefresh{}, ErrBusy
	}
	defer e.release(userID)
	status, raw, err := e.platform.Do(ctx, http.MethodPost,
		"/sessions/"+url.PathEscape(conv.PlatformSessionID)+"/plugins/refresh", nil)
	if err != nil {
		return PluginRefresh{}, err
	}
	switch status {
	case http.StatusOK:
	case http.StatusConflict:
		return PluginRefresh{}, ErrBusy
	case http.StatusNotFound:
		return PluginRefresh{}, ErrNoConversation
	default:
		return PluginRefresh{}, &PlatformError{Op: "refresh plugins", Status: status}
	}
	var out PluginRefresh
	if err := json.Unmarshal(raw, &out); err != nil {
		return PluginRefresh{}, fmt.Errorf("decode plugin refresh: %w", err)
	}
	return out, nil
}

// maxTurnInput is how much of a turn's input a follower keeps: enough to read
// the line a platform event opens with.
const maxTurnInput = 512

// turnFollower picks the first turn out of transcript bytes fed to it in
// order. Marker lines start with the sentinel byte, which the platform strips
// from everything else it writes.
type turnFollower struct {
	stage     int // 0 before input, 1 before output, 2 in output, 3 done
	seq       string
	buf       []byte
	base      int64 // transcript offset of buf[0]
	startedAt int64 // offset of the turn's input marker
	end       int64 // offset just past the end marker
	// status is the status= field of the end marker that closed this turn,
	// taken only from the marker carrying the seq the input marker opened —
	// another turn's end says nothing about this one. Empty when the turn has
	// not ended, and also when it ended on a platform old enough to write no
	// status at all.
	status string
	reply  strings.Builder
	// input is the start of what opened the turn, and whole its output from the
	// beginning, including what skipUntil leaves out of reply.
	input []byte
	whole strings.Builder
	// skipUntil is the transcript position up to which this turn's output was
	// already stored when an earlier follow gave it up. Output before it is
	// neither emitted nor kept, so picking the turn up again yields only what
	// the user has not had yet.
	skipUntil int64
}

func (f *turnFollower) started() bool { return f.stage > 0 }

// resumed reports whether this follow picks up a turn an earlier follow gave
// up part way, so part of it is already stored. Such a follow starts at that
// turn's marker; one that has not got back to it yet is resuming it too.
func (f *turnFollower) resumed() bool {
	return f.skipUntil > 0 && (!f.started() || f.skipUntil > f.startedAt)
}

// feed consumes p and reports whether the turn ended. emit, when set, gets
// each piece of the turn's output as it arrives.
func (f *turnFollower) feed(p []byte, emit func(string)) bool {
	f.buf = append(f.buf, p...)
	for f.stage < 3 {
		i := bytes.IndexByte(f.buf, turnSentinel)
		if i < 0 {
			f.output(f.buf, emit)
			f.consume(len(f.buf))
			return false
		}
		f.output(f.buf[:i], emit)
		nl := bytes.IndexByte(f.buf[i:], '\n')
		if nl < 0 {
			f.consume(i)
			return false
		}
		markerAt := f.base + int64(i)
		kind, seq, status := parseMarker(string(f.buf[i+1 : i+nl]))
		f.consume(i + nl + 1)
		switch {
		case f.stage == 0 && kind == "input":
			f.stage, f.seq, f.startedAt = 1, seq, markerAt
		case f.stage == 1 && kind == "output" && seq == f.seq:
			f.stage = 2
		case f.stage == 2 && kind == "end" && seq == f.seq:
			f.stage, f.end, f.status = 3, f.base, status
		}
	}
	return true
}

func (f *turnFollower) output(p []byte, emit func(string)) {
	if f.stage == 1 {
		f.input = append(f.input, p[:min(len(p), maxTurnInput-len(f.input))]...)
	}
	if f.stage != 2 {
		return
	}
	f.whole.Write(p)
	// p starts at f.base: drop what an earlier follow already delivered.
	if skip := f.skipUntil - f.base; skip > 0 {
		if skip >= int64(len(p)) {
			return
		}
		p = p[skip:]
	}
	if len(p) == 0 {
		return
	}
	f.reply.Write(p)
	if emit != nil {
		emit(string(p))
	}
}

func (f *turnFollower) consume(n int) {
	f.buf = f.buf[n:]
	f.base += int64(n)
}

func parseMarker(header string) (kind, seq, status string) {
	if !strings.HasPrefix(header, turnLead) {
		return "", "", ""
	}
	fields := strings.Fields(strings.TrimPrefix(header, turnLead))
	if len(fields) == 0 {
		return "", "", ""
	}
	kind = fields[0]
	for _, field := range fields[1:] {
		if v, ok := strings.CutPrefix(field, "seq="); ok {
			seq = v
		}
		if v, ok := strings.CutPrefix(field, "status="); ok {
			status = v
		}
	}
	return kind, seq, status
}

// turnReply is what one turn becomes in the history. followErr is set when
// this server stopped following before the turn's end marker arrived — a read
// that failed. A turn merely running long is not one of those: the follow has
// no deadline of its own (turnContext).
//
// An interrupted turn keeps every byte it received and says so twice: in
// Message.Interrupted for readers that model the state, and in a trailing
// interruptedNote paragraph for the apps that draw content and nothing else.
//
// A turn picked up again after a follow gave it up already has its first part
// stored. What it adds is the reply now, and when it adds nothing there is no
// reply to store (ok is false): an empty or broken stand-in would only repeat
// that the turn was cut short.
func turnReply(f *turnFollower, followErr error) (reply string, interrupted, ok bool) {
	partial := strings.TrimSpace(f.reply.String())
	if f.resumed() && partial == "" {
		return "", false, false
	}
	finished := turnFinished(f, followErr)
	switch {
	case finished && partial == "":
		return emptyReply, false, true
	case finished:
		return partial, false, true
	case partial == "":
		return brokenReply, true, true
	default:
		return noteInterrupted(partial), true, true
	}
}

// turnFinished reports whether the turn ran to its end. A turn with no status=
// ended on a platform that wrote none, which only ever framed turns that ran to
// the end — so does old stored history.
func turnFinished(f *turnFollower, followErr error) bool {
	return followErr == nil && (f.status == "" || f.status == turnStatusOK)
}

// noteInterrupted marks a partial answer as cut short without rewriting what
// arrived before it. Only a note standing as the last paragraph counts as one
// already there, so a turn judged twice keeps the single mark it has while an
// answer whose prose merely ends in the word still gets its own.
func noteInterrupted(partial string) string {
	if partial == interruptedNote || strings.HasSuffix(partial, interruptedTail) {
		return partial
	}
	return partial + interruptedTail
}
