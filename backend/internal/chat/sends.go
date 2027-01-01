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

// openSendLimit is how long a direct send the platform has no turn for is
// still asked about. It outlasts any write still on its way there.
const openSendLimit = time.Hour

// sendRequest is one logical request exactly as it goes out, and what to
// record once the platform took it.
type sendRequest struct {
	Content string `json:"content"`
	// Text is the payload: a write repeated under its key has to be the same.
	Text        string       `json:"text"`
	Attachments []Attachment `json:"attachments,omitempty"`
	// Own is the digests of the message's own files, without the notes'.
	Own     []string `json:"own,omitempty"`
	Notes   []int64  `json:"notes,omitempty"`
	TopicID int64    `json:"topic_id,omitempty"`
	Kind    string   `json:"kind,omitempty"`
	Run     int64    `json:"run,omitempty"`
	// Queued is the waiting message this is, if it is one.
	Queued *QueuedMessage `json:"queued,omitempty"`
}

func (r sendRequest) origin() turnOrigin {
	return turnOrigin{topicID: r.TopicID, kind: r.Kind, run: r.Run, ok: true}
}

func newSendRequest(out outgoing, content string, own []Attachment) sendRequest {
	return sendRequest{Content: content, Text: out.text, Attachments: out.attachments, Own: digestsOf(own), Notes: out.notes,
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
	offset    int64  // how far that session's transcript was read before
	createdAt int64
	req       sendRequest
}

func queuedKey(id string) string { return "chat-" + id }

type sendFate int

const (
	// fateUnknown is a platform that keeps no keys, a session that is gone or
	// went back to an older state, or one that could not be asked.
	fateUnknown sendFate = iota
	fateTaken
	// fateNotTaken is the platform having no turn for the key, or one it
	// dropped before running it.
	fateNotTaken
)

// askSend asks the session what became of a send.
func (e *Engine) askSend(ctx context.Context, s openSend) (sendFate, writeReceipt, error) {
	body, _ := json.Marshal(map[string]any{"offset": math.MaxInt32, "turnKey": s.key})
	status, raw, err := e.platform.Do(ctx, http.MethodPost, "/sessions/"+url.PathEscape(s.sessionID)+"/read", body)
	if err != nil {
		return fateUnknown, writeReceipt{}, err
	}
	if status != http.StatusOK {
		return fateUnknown, writeReceipt{}, &PlatformError{Op: "read", Status: status}
	}
	var out struct {
		NextOffset int64 `json:"nextOffset"`
		Turn       *struct {
			TurnKey string `json:"turn_key"`
			Ticket  string `json:"ticket"`
			Seq     int    `json:"seq"`
			State   string `json:"state"`
		} `json:"turn"`
	}
	if err := json.Unmarshal(raw, &out); err != nil {
		return fateUnknown, writeReceipt{}, fmt.Errorf("decode turn key read: %w", err)
	}
	if out.Turn == nil || out.Turn.TurnKey != s.key {
		return fateUnknown, writeReceipt{}, nil
	}
	switch out.Turn.State {
	case platformTicketQueued, platformTicketRunning, platformTicketDone:
		if out.Turn.Ticket != "" {
			return fateTaken, writeReceipt{Ticket: out.Turn.Ticket, Seq: max(out.Turn.Seq, 0)}, nil
		}
	case "not_started":
		return fateNotTaken, writeReceipt{}, nil
	case platformTicketAbsent:
		// Absent proves nothing in a session restored to before the write.
		if out.NextOffset >= s.offset {
			return fateNotTaken, writeReceipt{}, nil
		}
	}
	return fateUnknown, writeReceipt{}, nil
}

// post writes one request to the session and records it once the platform took
// it, opening a session when there is none. fresh is a request not written
// before. An error leaves the request open unless the platform certainly did
// not take it.
func (e *Engine) post(ctx context.Context, userID, convID int64, s openSend, fresh bool) (openSend, Message, error) {
	save := context.WithoutCancel(ctx)
	drop := func() {
		if !fresh {
			return
		}
		if err := e.store.dropSend(save, s.key); err != nil {
			e.logger.Error("chat: drop refused send", "user", userID, "err", err)
		}
	}
	open := func() (err error) {
		s.sessionID, s.offset, err = e.openSession(ctx, userID, convID)
		return err
	}
	if s.sessionID == "" {
		if err := open(); err != nil {
			return s, Message{}, err
		}
	}
	s.createdAt = e.now().Unix()
	if err := e.store.saveSend(save, userID, convID, s); err != nil {
		return s, Message{}, err
	}
	sent, status, body, err := e.writeWithAttachments(ctx, s.sessionID, s.key, s.req.Text, s.req.Attachments)
	if err == nil && status == http.StatusNotFound {
		// The platform session is gone (deleted or reclaimed): start a new one.
		// The photos went to the old pod, so they are uploaded again to the new
		// one before the write that names them — content addressing on the
		// platform side makes a repeat upload the same file (AC-J5).
		if err := open(); err != nil {
			drop()
			return s, Message{}, err
		}
		if err := e.store.saveSend(save, userID, convID, s); err != nil {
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
			drop()
			return s, Message{}, err
		}
		fate, kept, askErr := e.askSend(save, s)
		if fate != fateTaken {
			e.logger.Warn("chat: write left unanswered", "user", userID, "session", s.sessionID, "fate", int(fate), "err", askErr)
			return s, Message{}, err
		}
		receipt = kept
	}
	// Stored only once the platform took it, so a failed send leaves no
	// message without a reply; and stored even if the client went away. The
	// receipt is stored with it, because the row is what a later intent names
	// and a receipt kept only in memory would be gone after a restart while
	// the turn it names is still running.
	e.setOrigin(userID, s.req.origin(), receipt.Seq == 0)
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
		if mErr := e.store.markTopicDelivered(ctx, s.req.TopicID, s.req.Notes, true); mErr != nil {
			e.logger.Error("chat: mark topic delivered", "user", userID, "topic", s.req.TopicID, "err", mErr)
		}
	}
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
		fate, receipt, askErr := e.askSend(ctx, s)
		if fate == fateTaken {
			if _, err := e.recordSend(ctx, userID, convID, s, receipt); err != nil {
				return false, err
			}
			continue
		}
		old := e.now().Unix()-s.createdAt > int64(openSendLimit/time.Second)
		var refused *PlatformError
		if askErr != nil && !old && !(errors.As(askErr, &refused) && !transientRead(refused.Status)) {
			return false, askErr
		}
		sure = sure && fate == fateNotTaken
		switch {
		case s.req.Queued != nil:
			// Back where the person saw it waiting, if a restart lost it from
			// there. Its next dispatch asks again before it writes.
			if err := e.store.requeueSend(ctx, userID, convID, *s.req.Queued); err != nil {
				return false, err
			}
		case old:
			e.logger.Warn("chat: gave up on an unanswered write", "user", userID, "session", s.sessionID, "err", askErr)
			if err := e.store.dropSend(ctx, s.key); err != nil {
				return false, err
			}
		}
	}
	return sure, nil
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

// saveSend writes an open send down, or where it is written to now.
func (s *Store) saveSend(ctx context.Context, userID, convID int64, o openSend) error {
	raw, err := json.Marshal(o.req)
	if err != nil {
		return fmt.Errorf("encode chat send: %w", err)
	}
	if _, err := s.db.ExecContext(ctx,
		`INSERT INTO chat_sends (turn_key, user_id, session_id, platform_session_id, transcript_offset, request, created_at)
		 VALUES (?, ?, ?, ?, ?, ?, ?)
		 ON CONFLICT (turn_key) DO UPDATE SET platform_session_id = excluded.platform_session_id,
		        transcript_offset = excluded.transcript_offset, created_at = excluded.created_at`,
		o.key, userID, convID, o.sessionID, o.offset, string(raw), o.createdAt); err != nil {
		return fmt.Errorf("save chat send: %w", err)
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
		`SELECT turn_key, platform_session_id, transcript_offset, created_at, request FROM chat_sends
		 WHERE user_id = ? AND session_id = ? ORDER BY created_at, rowid`, userID, convID)
	if err != nil {
		return nil, fmt.Errorf("list chat sends: %w", err)
	}
	defer func() { _ = rows.Close() }()
	var out []openSend
	for rows.Next() {
		var o openSend
		var raw string
		if err := rows.Scan(&o.key, &o.sessionID, &o.offset, &o.createdAt, &raw); err != nil {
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
		func(tx *sql.Tx) error {
			res, err := tx.ExecContext(ctx, `DELETE FROM chat_sends WHERE turn_key = ? AND user_id = ? AND session_id = ?`, o.key, userID, convID)
			if err != nil {
				return fmt.Errorf("close chat send: %w", err)
			}
			if n, _ := res.RowsAffected(); n == 0 {
				return errors.New("the chat send is already recorded")
			}
			if o.req.Queued == nil {
				return nil
			}
			if _, err := tx.ExecContext(ctx,
				`UPDATE chat_sessions SET queued_id = NULL, queued_content = NULL, queued_at = NULL, queued_attachments = NULL, queued_topic_id = NULL
				 WHERE id = ? AND user_id = ? AND queued_id = ?`, convID, userID, o.req.Queued.ID); err != nil {
				return fmt.Errorf("clear sent queued message: %w", err)
			}
			return nil
		})
}

// requeueSend puts a waiting message back unless something waits already.
func (s *Store) requeueSend(ctx context.Context, userID, convID int64, q QueuedMessage) error {
	waiting, err := s.GetQueued(ctx, userID, convID)
	if err != nil || waiting != nil {
		return err
	}
	_, err = s.setQueued(ctx, userID, convID, q)
	return err
}

// cancelSend makes an open send of a waiting message one that is never written
// again. What the platform already took still shows.
func (s *Store) cancelSend(ctx context.Context, userID int64, queuedID string) error {
	if _, err := s.db.ExecContext(ctx,
		`UPDATE chat_sends SET request = json_remove(request, '$.queued') WHERE turn_key = ? AND user_id = ?`,
		queuedKey(queuedID), userID); err != nil {
		return fmt.Errorf("cancel chat send: %w", err)
	}
	return nil
}
