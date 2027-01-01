package chat

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"net/http"
	"net/url"
	"slices"
	"time"
)

// A send is written down before it goes out, under a key the platform keeps
// with the turn (session-platform AC-C3 turnKey). When the answer to the write
// is lost the key says whether the platform took it, so the message still gets
// its receipt and its topic. Only a waiting message is ever written again by
// this server, and only under its own key, which the platform runs once.
//
// The platform keeps the key before it queues the turn, in the same state tree
// as the turn's output. A session put back to an older state therefore forgets
// both, and a turn that ran may read absent. What rules that out is the agent's
// epoch: the same one before the write and after it means no restore between.

// openSendLimit is how long a direct send the platform has no turn for is
// still asked about. It outlasts any write still on its way there.
const openSendLimit = time.Hour

// maxSendAttempts bounds how often one waiting message is written.
const maxSendAttempts = 10

// The states of a waiting message that went out (QueuedMessage.State).
const (
	QueuedUnconfirmed = "unconfirmed"
	QueuedRefused     = "refused"
)

// errNotWaiting is a waiting message canceled, or taken elsewhere, before it
// was handed over.
var errNotWaiting = errors.New("the message is no longer waiting")

// sendRequest is one logical request exactly as it goes out, and what to
// record once the platform took it.
type sendRequest struct {
	Content string `json:"content"`
	// Text is the payload: a write repeated under its key has to be the same.
	Text string `json:"text"`
	// Context is the part of Text that depends on the session it is for.
	Context     string       `json:"context,omitempty"`
	Attachments []Attachment `json:"attachments,omitempty"`
	// Own is the digests of the message's own files, without the notes'.
	Own     []string `json:"own,omitempty"`
	Notes   []int64  `json:"notes,omitempty"`
	TopicID int64    `json:"topic_id,omitempty"`
	Kind    string   `json:"kind,omitempty"`
	Run     int64    `json:"run,omitempty"`
	// Queued is the waiting message this is, if it is one.
	Queued *QueuedMessage `json:"queued,omitempty"`
	// Steer is a message offered to the turn in progress instead of written as
	// its own. The platform keeps no key for it, so it is never asked about.
	Steer bool `json:"steer,omitempty"`
}

func (r sendRequest) origin() turnOrigin {
	return turnOrigin{topicID: r.TopicID, kind: r.Kind, run: r.Run, ok: true}
}

func newSendRequest(out outgoing, content string, own []Attachment) sendRequest {
	return sendRequest{Content: content, Text: out.text, Context: out.context, Attachments: out.attachments, Own: digestsOf(own), Notes: out.notes,
		TopicID: out.origin.topicID, Kind: out.origin.kind, Run: out.origin.run}
}

func digestsOf(files []Attachment) []string {
	var out []string
	for _, f := range files {
		out = append(out, f.SHA256)
	}
	return out
}

// openSend is a request whose receipt is not recorded.
type openSend struct {
	key       string
	sessionID string // the platform session it was written to
	offset    int64  // where its turn is looked for; not kept
	epoch     string // the agent's run right before the write, if known
	refused   bool   // the last write certainly was not taken
	attempts  int
	createdAt int64
	req       sendRequest
	keyed     bool // the app named it with a key of its own
}

func queuedKey(id string) string { return "chat-" + id }

type sendFate int

const (
	// fateUnknown is a platform that keeps no keys, a session that is gone or
	// went back to an older state, or one that could not be asked.
	fateUnknown sendFate = iota
	fateTaken
	// fateAbsent is a session with no turn for the key. None of the turns it
	// shows is this send's, but an older state may have been put back over one.
	fateAbsent
	// fateNotTaken is proof that it did not run: absent in the run the write
	// went to, or dropped by the platform before it started.
	fateNotTaken
)

type sendAnswer struct {
	fate    sendFate
	receipt writeReceipt
	epoch   string
}

// askSend asks the session what became of a send.
func (e *Engine) askSend(ctx context.Context, s openSend) (sendAnswer, error) {
	body, _ := json.Marshal(map[string]any{"offset": math.MaxInt32, "turnKey": s.key})
	status, raw, err := e.platform.Do(ctx, http.MethodPost, "/sessions/"+url.PathEscape(s.sessionID)+"/read", body)
	if err != nil {
		return sendAnswer{}, err
	}
	if status != http.StatusOK {
		return sendAnswer{}, &PlatformError{Op: "read", Status: status}
	}
	var out struct {
		Turn *struct {
			TurnKey string `json:"turn_key"`
			Ticket  string `json:"ticket"`
			Epoch   string `json:"epoch"`
			Seq     int    `json:"seq"`
			State   string `json:"state"`
		} `json:"turn"`
	}
	if err := json.Unmarshal(raw, &out); err != nil {
		return sendAnswer{}, fmt.Errorf("decode turn key read: %w", err)
	}
	if out.Turn == nil || out.Turn.TurnKey != s.key {
		return sendAnswer{}, nil
	}
	answer := sendAnswer{epoch: out.Turn.Epoch}
	switch out.Turn.State {
	case platformTicketQueued, platformTicketRunning, platformTicketDone:
		if out.Turn.Ticket != "" {
			answer.fate, answer.receipt = fateTaken, writeReceipt{Ticket: out.Turn.Ticket, Seq: max(out.Turn.Seq, 0)}
		}
	case "not_started":
		answer.fate = fateNotTaken
	case platformTicketAbsent:
		answer.fate = fateAbsent
		if s.epoch != "" && s.epoch == out.Turn.Epoch {
			answer.fate = fateNotTaken
		}
	}
	return answer, nil
}

// post writes one request to the session and records it once the platform took
// it, opening a session when there is none. fresh is a request not written
// before. An error leaves the request open unless the platform certainly did
// not take it.
func (e *Engine) post(ctx context.Context, userID, convID int64, s openSend, fresh bool) (openSend, Message, error) {
	save := context.WithoutCancel(ctx)
	// fail closes a write that did not go through: a waiting message goes back
	// to its place, and refused is the platform certainly not having taken it.
	fail := func(refused bool) {
		var err error
		switch {
		case s.req.Queued != nil:
			if refused && (fresh || s.refused) {
				err = e.store.refuseSend(save, s.key)
			}
			err = errors.Join(err, e.store.requeueSend(save, userID, convID, *s.req.Queued))
		case refused && fresh:
			err = e.store.dropSend(save, s.key)
		}
		if err != nil {
			e.logger.Error("chat: close failed send", "user", userID, "err", err)
		}
	}
	open := func() (err error) {
		if s.sessionID, s.offset, err = e.openSession(ctx, userID, convID); err != nil {
			return err
		}
		if s.req, err = e.withContext(ctx, userID, s.req, s.sessionID); err != nil || (s.req.Queued == nil && !s.keyed) {
			return err
		}
		if answer, err := e.askSend(ctx, s); err == nil {
			s.epoch = answer.epoch
		}
		return nil
	}
	if s.sessionID == "" {
		if err := open(); err != nil {
			return s, Message{}, err
		}
	}
	// Not while a message is being offered to the turn in progress: it would
	// reach this one instead.
	unlock, err := e.lockSending(ctx, steerLock(userID))
	if err != nil {
		return s, Message{}, err
	}
	defer unlock()
	s.createdAt = e.now().Unix()
	if err := e.store.saveSend(save, userID, convID, s, s.req.Queued != nil); err != nil {
		return s, Message{}, err
	}
	sent, status, body, err := e.writeWithAttachments(ctx, s.sessionID, s.key, s.req.Text, s.req.Attachments)
	if err == nil && status == http.StatusNotFound {
		// The platform session is gone (deleted or reclaimed): start a new one.
		// The photos went to the old pod, so they are uploaded again to the new
		// one before the write that names them — content addressing on the
		// platform side makes a repeat upload the same file (AC-J5).
		if err := open(); err != nil {
			fail(true)
			return s, Message{}, err
		}
		if err := e.store.saveSend(save, userID, convID, s, false); err != nil {
			return s, Message{}, err
		}
		sent, status, body, err = e.writeWithAttachments(ctx, s.sessionID, s.key, s.req.Text, s.req.Attachments)
	}
	receipt := decodeWriteReceipt(body)
	if err != nil || (status != http.StatusOK && status != http.StatusAccepted) {
		if err == nil {
			err = platformError("write", status, body)
		}
		refused := status >= 400 && status < 500 && status != http.StatusRequestTimeout
		if !sent || refused {
			fail(true)
			return s, Message{}, err
		}
		answer, askErr := e.askSend(save, s)
		if answer.fate != fateTaken {
			fail(false)
			e.logger.Warn("chat: write left unanswered", "user", userID, "session", s.sessionID, "fate", int(answer.fate), "err", askErr)
			return s, Message{}, err
		}
		receipt = answer.receipt
	}
	// Stored only once the platform took it, so a failed send leaves no
	// message without a reply; and stored even if the client went away. The
	// receipt is stored with it, because the row is what a later intent names
	// and a receipt kept only in memory would be gone after a restart while
	// the turn it names is still running.
	origin := s.req.origin()
	origin.ticket = receipt.Ticket
	e.setOrigin(userID, origin, receipt.Seq == 0)
	msg, err := e.recordSend(save, userID, convID, s, receipt)
	if err != nil {
		e.logger.Error("chat: save sent message", "user", userID, "err", err)
	}
	return s, msg, nil
}

// recordSend stores the message of a request the platform took, with the topic
// it was sent in, and closes the request.
func (e *Engine) recordSend(ctx context.Context, userID, convID int64, s openSend, receipt writeReceipt) (Message, error) {
	msg, err := e.store.recordSend(ctx, userID, convID, s, receipt)
	if err != nil {
		return Message{}, err
	}
	if s.req.TopicID != 0 && s.req.Kind != topicKindInvestigation {
		if mErr := e.store.markTopicDelivered(ctx, s.req.TopicID, s.req.Notes, s.sessionID); mErr != nil {
			e.logger.Error("chat: mark topic delivered", "user", userID, "topic", s.req.TopicID, "err", mErr)
		}
	}
	e.applyHeld(ctx, userID, convID)
	return msg, nil
}

// settleSends finds out about the sends whose answer was lost and records the
// ones the platform took. It writes nothing to the platform. sure is false
// when one of them may still be a turn of the session without this server
// knowing; err is set when asking again soon may tell. The claim must be held.
func (e *Engine) settleSends(ctx context.Context, userID, convID int64) (sure bool, err error) {
	ctx = context.WithoutCancel(ctx)
	open, err := e.store.openSends(ctx, userID, convID)
	if err != nil {
		return false, err
	}
	sure = true
	for _, s := range open {
		if s.refused || s.req.Steer {
			if s.req.Queued != nil {
				if err := e.store.requeueSend(ctx, userID, convID, *s.req.Queued); err != nil {
					return false, err
				}
			}
			continue
		}
		answer, askErr := e.askSend(ctx, s)
		if answer.fate == fateTaken {
			if _, err := e.recordSend(ctx, userID, convID, s, answer.receipt); err != nil {
				return false, err
			}
			continue
		}
		old := e.now().Unix()-s.createdAt > int64(openSendLimit/time.Second)
		var refused *PlatformError
		unreachable := askErr != nil && (!errors.As(askErr, &refused) || transientRead(refused.Status))
		if unreachable && !old {
			return false, askErr
		}
		sure = sure && answer.fate != fateUnknown
		switch {
		case s.req.Queued != nil:
			// Back where the person saw it waiting, if a restart lost it from
			// there. Its next dispatch asks again before it writes.
			if err := e.store.requeueSend(ctx, userID, convID, *s.req.Queued); err != nil {
				return false, err
			}
		case old && !unreachable:
			e.logger.Warn("chat: gave up on an unanswered write", "user", userID, "session", s.sessionID, "err", askErr)
			if err := e.store.giveUpSend(ctx, s.key); err != nil {
				return false, err
			}
		}
	}
	e.applyHeld(ctx, userID, convID)
	return sure, nil
}

// applyHeld applies what the held replies said to the topics they turned out
// to belong to. One that no open send can claim any more is judged as a turn
// the session ran by itself.
func (e *Engine) applyHeld(ctx context.Context, userID, convID int64) {
	err := func() error {
		held, err := e.store.heldReplies(ctx, convID)
		if err != nil || len(held) == 0 {
			return err
		}
		open, err := e.store.openSends(ctx, userID, convID)
		if err != nil {
			return err
		}
		claimed := slices.ContainsFunc(open, func(s openSend) bool { return !s.refused && !s.req.Steer })
		conv, err := e.store.GetSession(ctx, userID, convID)
		if err != nil {
			return err
		}
		for _, h := range held {
			if !h.origin.ok {
				if claimed {
					continue
				}
				h.origin = e.taskOrigin(ctx, userID, h.reply.TaskID, h.reply.Report)
			}
			e.applyReply(ctx, userID, h.origin, h.messageID, conv.PlatformSessionID, h.reply)
			if err := e.store.releaseReply(ctx, h); err != nil {
				return err
			}
		}
		return nil
	}()
	if err != nil {
		e.logger.Error("chat: held replies", "user", userID, "err", err)
	}
}

// sendsKnown is settleSends for a turn already in hand, which has to know whose
// it is before it is stored: it asks a few times.
func (e *Engine) sendsKnown(ctx context.Context, userID, convID int64) bool {
	wait := e.poll
	for try := 0; ; try++ {
		sure, err := e.settleSends(ctx, userID, convID)
		if err == nil || try == 4 {
			if err != nil {
				e.logger.Error("chat: unanswered writes", "user", userID, "err", err)
			}
			return sure
		}
		time.Sleep(wait)
		wait = min(wait*2, followBackoffMax)
	}
}

// resend is the open direct send the person is repeating, if any. Writing it
// under its first key is what keeps a write still on its way from running too.
func (e *Engine) resend(ctx context.Context, userID, convID int64, sessionID string, req sendRequest) (openSend, bool, error) {
	open, err := e.store.openSends(ctx, userID, convID)
	if err != nil {
		return openSend{}, false, err
	}
	for _, s := range open {
		if s.req.Queued == nil && s.sessionID == sessionID && s.req.Content == req.Content && s.req.TopicID == req.TopicID &&
			s.req.Kind == req.Kind && s.req.Run == req.Run && slices.Equal(s.req.Own, req.Own) {
			return s, true, nil
		}
	}
	return openSend{}, false, nil
}

// saveSend writes an open send down right before it goes out. take also takes
// its waiting message out of its place in the same step, so at every moment the
// message is in one of the two, and a cancel or another taker wins or loses as
// a whole.
func (s *Store) saveSend(ctx context.Context, userID, convID int64, o openSend, take bool) error {
	raw, err := json.Marshal(o.req)
	if err != nil {
		return fmt.Errorf("encode chat send: %w", err)
	}
	return s.inTx(ctx, func(tx *sql.Tx) error {
		if take {
			if taken, err := clearWaiting(ctx, tx, userID, convID, o.req.Queued.ID); err != nil {
				return err
			} else if !taken {
				return errNotWaiting
			}
		}
		if _, err := tx.ExecContext(ctx,
			`INSERT INTO chat_sends (turn_key, user_id, session_id, platform_session_id, epoch, request, created_at)
			 VALUES (?, ?, ?, ?, ?, ?, ?)
			 ON CONFLICT (turn_key) DO UPDATE SET platform_session_id = excluded.platform_session_id,
			        request = json_set(request, '$.text', json_extract(excluded.request, '$.text')),
			        epoch = excluded.epoch, created_at = excluded.created_at, state = 'sent', attempts = attempts + ?`,
			o.key, userID, convID, o.sessionID, o.epoch, string(raw), o.createdAt, take); err != nil {
			return fmt.Errorf("save chat send: %w", err)
		}
		return nil
	})
}

// refuseSend notes that the last write of a waiting message was not taken.
func (s *Store) refuseSend(ctx context.Context, key string) error {
	if _, err := s.db.ExecContext(ctx, `UPDATE chat_sends SET state = 'refused' WHERE turn_key = ?`, key); err != nil {
		return fmt.Errorf("refuse chat send: %w", err)
	}
	return nil
}

func (s *Store) dropSend(ctx context.Context, key string) error {
	if _, err := s.db.ExecContext(ctx, `DELETE FROM chat_sends WHERE turn_key = ?`, key); err != nil {
		return fmt.Errorf("drop chat send: %w", err)
	}
	return nil
}

func (s *Store) openSends(ctx context.Context, userID, convID int64) ([]openSend, error) {
	rows, err := s.db.QueryContext(ctx,
		`SELECT turn_key, platform_session_id, epoch, state = 'refused', attempts, created_at, request FROM chat_sends
		 WHERE user_id = ? AND session_id = ? ORDER BY created_at, rowid`, userID, convID)
	if err != nil {
		return nil, fmt.Errorf("list chat sends: %w", err)
	}
	defer func() { _ = rows.Close() }()
	var out []openSend
	for rows.Next() {
		var o openSend
		var raw string
		if err := rows.Scan(&o.key, &o.sessionID, &o.epoch, &o.refused, &o.attempts, &o.createdAt, &raw); err != nil {
			return nil, fmt.Errorf("scan chat send: %w", err)
		}
		if err := json.Unmarshal([]byte(raw), &o.req); err != nil {
			return nil, fmt.Errorf("decode chat send: %w", err)
		}
		out = append(out, o)
	}
	return out, rows.Err()
}

// recordSend stores the message and closes the send in one step, so however
// many paths learn of the receipt the message is stored once.
func (s *Store) recordSend(ctx context.Context, userID, convID int64, o openSend, receipt writeReceipt) (Message, error) {
	return s.appendMessageWith(ctx, userID, convID, RoleUser, o.req.Content, false, receipt.Ticket, receipt.Seq, o.req.Attachments, o.req.origin(),
		func(tx *sql.Tx, messageID int64) error {
			if err := answerKey(ctx, tx, o.key, messageID); err != nil {
				return err
			}
			res, err := tx.ExecContext(ctx, `DELETE FROM chat_sends WHERE turn_key = ? AND user_id = ? AND session_id = ?`, o.key, userID, convID)
			if err != nil {
				return fmt.Errorf("close chat send: %w", err)
			}
			if n, _ := res.RowsAffected(); n == 0 {
				return errors.New("the chat send is already recorded")
			}
			if o.req.Queued != nil {
				if _, err := clearWaiting(ctx, tx, userID, convID, o.req.Queued.ID); err != nil {
					return err
				}
			}
			// A reply held back because this send was open is its reply if it
			// has its number. Two finished turns with that number are two runs
			// of the session, and neither can be told to be this one.
			if receipt.Seq == 0 {
				return nil
			}
			if _, err := tx.ExecContext(ctx,
				`UPDATE chat_messages SET topic_id = NULLIF(?1, 0), topic_kind = ?2, topic_run = ?3,
				        topic_held = CASE WHEN ?1 = 0 THEN '' ELSE topic_held END
				 WHERE session_id = ?4 AND role = 'assistant' AND platform_seq = ?5 AND topic_held <> '' AND topic_id IS NULL
				   AND (SELECT COUNT(*) FROM chat_messages h WHERE h.session_id = ?4 AND h.platform_seq = ?5
				        AND h.topic_held <> '' AND h.topic_id IS NULL AND h.interrupted = 0) <= 1`,
				o.req.TopicID, o.req.Kind, o.req.Run, convID, receipt.Seq); err != nil {
				return fmt.Errorf("attach held replies: %w", err)
			}
			return nil
		})
}

// requeueSend puts the waiting message of an open send back in its place, unless
// it was canceled meanwhile or something waits there.
func (s *Store) requeueSend(ctx context.Context, userID, convID int64, q QueuedMessage) error {
	if _, err := s.db.ExecContext(ctx,
		`UPDATE chat_sessions SET queued_id = ?, queued_content = ?, queued_at = ?, queued_attachments = ?, queued_topic_id = NULLIF(?, 0)
		 WHERE id = ? AND user_id = ? AND queued_content IS NULL
		   AND EXISTS (SELECT 1 FROM chat_sends WHERE turn_key = ? AND user_id = ? AND json_extract(request, '$.queued.id') = ?)`,
		q.ID, q.Content, q.QueuedAt, encodeAttachmentIDs(q.AttachmentIDs), q.TopicID, convID, userID, queuedKey(q.ID), userID, q.ID); err != nil {
		return fmt.Errorf("requeue chat send: %w", err)
	}
	return nil
}

// heldReply is what a reply of unsettled origin said, kept with it.
type heldReply struct {
	Report   *topicReport `json:"report,omitempty"`
	Result   string       `json:"result"`
	Finished bool         `json:"finished"`
	TaskID   string       `json:"task_id,omitempty"`
}

type heldRow struct {
	messageID int64
	origin    turnOrigin
	reply     heldReply
}

// heldReplies lists the replies whose report is still to be applied. origin.ok
// is false for one whose send is not known.
func (s *Store) heldReplies(ctx context.Context, convID int64) ([]heldRow, error) {
	rows, err := s.db.QueryContext(ctx,
		`SELECT id, COALESCE(topic_id, 0), topic_kind, topic_run, topic_held FROM chat_messages
		 WHERE session_id = ? AND topic_held <> '' ORDER BY id`, convID)
	if err != nil {
		return nil, fmt.Errorf("list held replies: %w", err)
	}
	defer func() { _ = rows.Close() }()
	var out []heldRow
	for rows.Next() {
		var h heldRow
		var raw string
		if err := rows.Scan(&h.messageID, &h.origin.topicID, &h.origin.kind, &h.origin.run, &raw); err != nil {
			return nil, fmt.Errorf("scan held reply: %w", err)
		}
		if err := json.Unmarshal([]byte(raw), &h.reply); err != nil {
			return nil, fmt.Errorf("decode held reply: %w", err)
		}
		h.origin.ok = h.origin.topicID != 0
		out = append(out, h)
	}
	return out, rows.Err()
}

// releaseReply settles where a held reply belongs.
func (s *Store) releaseReply(ctx context.Context, h heldRow) error {
	if _, err := s.db.ExecContext(ctx,
		`UPDATE chat_messages SET topic_id = NULLIF(?, 0), topic_kind = ?, topic_run = ?, topic_held = '' WHERE id = ?`,
		h.origin.topicID, h.origin.kind, h.origin.run, h.messageID); err != nil {
		return fmt.Errorf("release held reply: %w", err)
	}
	return nil
}

// holdReport replaces what the last held part of the turn numbered seq said.
func (s *Store) holdReport(ctx context.Context, convID int64, seq int, held string) error {
	if _, err := s.db.ExecContext(ctx,
		`UPDATE chat_messages SET topic_held = ? WHERE id =
		   (SELECT MAX(id) FROM chat_messages WHERE session_id = ? AND platform_seq = ? AND topic_held <> '' AND topic_id IS NULL)`,
		held, convID, seq); err != nil {
		return fmt.Errorf("hold chat report: %w", err)
	}
	return nil
}
