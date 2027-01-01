package chat

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"strconv"
	"strings"
)

// An app names a send with a key of its own, so that repeating the request
// after a lost answer is answered with what the first one came to. The key maps
// to a send id, which is also the send's turnKey on the platform and the id it
// waits under, so every path of one send shares one name.

// The states of a send the app has a key for.
const (
	// SendSent is stored in the conversation: the platform took it.
	SendSent = "sent"
	// SendQueued waits, or is on its way out of the queue.
	SendQueued = "queued"
	// SendUnconfirmed went out without an answer and may be running. Nothing
	// writes it again before it is proven not to have been taken.
	SendUnconfirmed = "unconfirmed"
	// SendRefused waits but was turned down too often to be tried again.
	SendRefused = "refused"
	// SendCanceled was canceled before it was known to be taken.
	SendCanceled = "canceled"
)

var (
	// ErrSendKeyReused is a key used again for a different request.
	ErrSendKeyReused = errors.New("this client_key was used for a different request")
	// errSendKnown is a send already made, whose state the store has.
	errSendKnown = errors.New("this message was already sent")
)

// SendInput is one send as the app asks for it.
type SendInput struct {
	// Key is the app's own name for it; empty is an app that has none.
	Key           string
	TopicID       int64
	Content       string
	AttachmentIDs []string
}

func (in SendInput) digest() string {
	return KeyDigest(in.Key, in.TopicID, in.Content, append([]string{}, in.AttachmentIDs...))
}

// KeyDigest is what is kept of a request to tell a repeat of its key from
// another use of it.
func KeyDigest(key string, request ...any) string {
	raw, _ := json.Marshal(append([]any{key}, request...))
	sum := sha256.Sum256(raw)
	return hex.EncodeToString(sum[:])
}

// SendResult is what a send came to. At most one of Message and Queued is set.
type SendResult struct {
	Message *Message
	Queued  *QueuedMessage
	State   string
	// Replayed is an answer from what an earlier request with the key did.
	Replayed bool
}

// SendOnce is QueueInTopic for a send the app may repeat. files resolves the
// attachments, and is only asked when something is going out: a repeat is
// answered even after the topic moved on or the files were swept.
func (e *Engine) SendOnce(ctx context.Context, userID int64, in SendInput, files func() ([]Attachment, error)) (SendResult, error) {
	if in.Key == "" {
		attachments, err := files()
		if err != nil {
			return SendResult{}, err
		}
		msg, queued, err := e.QueueInTopic(ctx, userID, in.TopicID, in.Content, attachments...)
		if err != nil {
			return SendResult{}, err
		}
		if queued != nil {
			return SendResult{Queued: queued}, nil
		}
		return SendResult{Message: &msg}, nil
	}
	conv, err := e.store.Conversation(ctx, userID)
	if err != nil {
		return SendResult{}, err
	}
	unlock, err := e.lockSending(ctx, "key/"+strconv.FormatInt(conv.ID, 10)+"/"+in.Key)
	if err != nil {
		return SendResult{}, err
	}
	defer unlock()
	k, used, err := e.store.sendKey(ctx, conv.ID, in.Key)
	if err != nil {
		return SendResult{}, err
	}
	var attachments []Attachment
	if used {
		if k.digest != in.digest() {
			return SendResult{}, ErrSendKeyReused
		}
		out, direct, err := e.store.sendResult(ctx, userID, conv.ID, k)
		if err != nil {
			return SendResult{}, err
		}
		if out.State != "" && !direct {
			out.Replayed = true
			return out, nil
		}
		if direct {
			// Its turn is looked for, and it goes out again only if the
			// platform proves it never ran.
			_, sErr := e.send(ctx, userID, in.TopicID, in.Content, nil, k.sendID)
			if sErr != nil && !errors.Is(sErr, errSendKnown) && !errors.Is(sErr, ErrBusy) {
				e.logger.Warn("chat: repeated send still unanswered", "user", userID, "err", sErr)
			}
			out, _, err := e.store.sendResult(context.WithoutCancel(ctx), userID, conv.ID, k)
			out.Replayed = true
			return out, err
		}
	}
	if attachments, err = files(); err != nil {
		return SendResult{}, err
	}
	if !used {
		if k.sendID, err = randomID(); err != nil {
			return SendResult{}, err
		}
		k.key, k.digest = in.Key, in.digest()
		if err := e.store.saveSendKey(ctx, conv.ID, k, e.now().Unix()); err != nil {
			return SendResult{}, err
		}
	}
	_, _, sendErr := e.queueInTopic(ctx, userID, in.TopicID, in.Content, attachments, k.sendID)
	// The store says what it came to even when the request failed: a write
	// without an answer is not a failure to be repeated under a new key.
	save := context.WithoutCancel(ctx)
	if k, _, err = e.store.sendKey(save, conv.ID, in.Key); err != nil {
		return SendResult{}, err
	}
	out, _, err := e.store.sendResult(save, userID, conv.ID, k)
	if err != nil {
		return SendResult{}, err
	}
	if out.State == "" {
		if sendErr == nil {
			sendErr = errors.New("the send left no record")
		}
		return SendResult{}, sendErr
	}
	return out, nil
}

// lockSending takes name for one request at a time. One server process runs, so
// this is enough; what has to survive it is in the store.
func (e *Engine) lockSending(ctx context.Context, name string) (unlock func(), err error) {
	for {
		e.mu.Lock()
		held, busy := e.sending[name]
		if !busy {
			if e.sending == nil {
				e.sending = map[string]chan struct{}{}
			}
			done := make(chan struct{})
			e.sending[name] = done
			e.mu.Unlock()
			return func() {
				e.mu.Lock()
				delete(e.sending, name)
				e.mu.Unlock()
				close(done)
			}, nil
		}
		e.mu.Unlock()
		select {
		case <-held:
		case <-ctx.Done():
			return nil, ctx.Err()
		}
	}
}

// steerLock is held while a message is offered to the turn in progress, and
// while a turn of this server's starts, so the turn it was meant for is the one
// that is up.
func steerLock(userID int64) string { return "steer/" + strconv.FormatInt(userID, 10) }

// keyedSend is the send named sendID if it was written before and certainly did
// not run, to be written again under its turnKey. errSendKnown is one that was
// recorded, or may still run.
func (e *Engine) keyedSend(ctx context.Context, userID, convID int64, sendID string) (openSend, bool, error) {
	open, err := e.store.openSends(ctx, userID, convID)
	if err != nil {
		return openSend{}, false, err
	}
	for _, o := range open {
		if o.key != queuedKey(sendID) {
			continue
		}
		answer, err := e.askSend(ctx, o)
		if err != nil || answer.fate != fateNotTaken || o.req.Queued != nil {
			return openSend{}, false, errSendKnown
		}
		o.epoch, o.keyed = answer.epoch, true
		return o, true, nil
	}
	made, err := e.store.sendMade(ctx, userID, sendID)
	if err == nil && made {
		err = errSendKnown
	}
	return openSend{}, false, err
}

// steerOnce offers q to the turn in progress. It is the stored message when the
// turn took it, and q held as unconfirmed when nobody can say whether it did:
// the platform keeps no key for a mid-turn message, and gives a repeat a new id
// of its own, so a second try could reach the turn twice. Neither is a turn
// that did not take it. ticket, when given, is the only turn it may reach.
func (e *Engine) steerOnce(ctx context.Context, userID int64, conv Session, q QueuedMessage, ticket string) (Message, *QueuedMessage, error) {
	o := openSend{key: queuedKey(q.ID), sessionID: conv.PlatformSessionID, createdAt: e.now().Unix(),
		req: sendRequest{Content: q.Content, Text: q.Content, TopicID: q.TopicID, Queued: &q, Steer: true}}
	save := context.WithoutCancel(ctx)
	if err := e.store.openSteer(save, userID, conv.ID, o); err != nil {
		return Message{}, nil, err
	}
	applied, err := e.steer(ctx, conv.PlatformSessionID, q.Content, ticket)
	switch {
	case err != nil:
		e.logger.Warn("chat: mid-turn delivery left unanswered; holding it", "user", userID, "err", err)
		if err := e.store.requeueSend(save, userID, conv.ID, q); err != nil {
			return Message{}, nil, err
		}
		q.State = QueuedUnconfirmed
		return Message{}, &q, nil
	case applied:
		// It belongs to the running turn now, so it reads as a message that
		// went out — not as one still waiting.
		msg, err := e.store.recordSteer(save, userID, conv.ID, o)
		return msg, nil, err
	}
	dropped, err := e.store.closeSteer(save, userID, conv.ID, o)
	if err == nil && !dropped {
		err = ErrNoQueuedMessage // canceled while it was offered
	}
	return Message{}, nil, err
}

// sendKey is what became of one send the app named, so that asking again with the
// same key finds it instead of sending twice.
type sendKey struct {
	key, digest, sendID string
	messageID           int64
	outcome             string
}

func (s *Store) sendKey(ctx context.Context, convID int64, key string) (sendKey, bool, error) {
	k := sendKey{key: key}
	err := s.db.QueryRowContext(ctx,
		`SELECT digest, send_id, message_id, outcome FROM chat_send_keys WHERE session_id = ? AND client_key = ?`, convID, key,
	).Scan(&k.digest, &k.sendID, &k.messageID, &k.outcome)
	if errors.Is(err, sql.ErrNoRows) {
		return k, false, nil
	}
	if err != nil {
		return k, false, fmt.Errorf("get chat send key: %w", err)
	}
	return k, true, nil
}

func (s *Store) saveSendKey(ctx context.Context, convID int64, k sendKey, now int64) error {
	if _, err := s.db.ExecContext(ctx,
		`INSERT INTO chat_send_keys (session_id, client_key, digest, send_id, created_at) VALUES (?, ?, ?, ?, ?)`,
		convID, k.key, k.digest, k.sendID, now); err != nil {
		return fmt.Errorf("save chat send key: %w", err)
	}
	return nil
}

// answerKey notes the message a send became, whatever was thought of it before.
func answerKey(ctx context.Context, tx *sql.Tx, turnKey string, messageID int64) error {
	if _, err := tx.ExecContext(ctx,
		`UPDATE chat_send_keys SET message_id = ? WHERE send_id = ?`, messageID, strings.TrimPrefix(turnKey, "chat-")); err != nil {
		return fmt.Errorf("answer chat send key: %w", err)
	}
	return nil
}

// sendMade reports whether the send was recorded, waits, or may have gone out.
func (s *Store) sendMade(ctx context.Context, userID int64, sendID string) (bool, error) {
	var made int
	err := s.db.QueryRowContext(ctx,
		`SELECT 1 FROM chat_send_keys WHERE send_id = ? AND (message_id <> 0 OR outcome <> '')
		 UNION ALL SELECT 1 FROM chat_sessions WHERE user_id = ? AND queued_id = ?
		 UNION ALL SELECT 1 FROM chat_sends WHERE turn_key = ? LIMIT 1`, sendID, userID, sendID, queuedKey(sendID)).Scan(&made)
	if errors.Is(err, sql.ErrNoRows) {
		return false, nil
	}
	if err != nil {
		return false, fmt.Errorf("look up chat send: %w", err)
	}
	return true, nil
}

// sendResult is what the send of k came to so far. An empty State is one that
// never went out. direct is an open write of its own turn, which asking the
// platform may settle.
func (s *Store) sendResult(ctx context.Context, userID, convID int64, k sendKey) (out SendResult, direct bool, err error) {
	if k, _, err = s.sendKey(ctx, convID, k.key); err != nil {
		return SendResult{}, false, err
	}
	if k.messageID != 0 {
		msg, err := s.Request(ctx, userID, convID, k.messageID)
		if err != nil {
			return SendResult{}, false, err
		}
		if err := loadMessageAttachments(ctx, s.db, &msg); err != nil {
			return SendResult{}, false, err
		}
		return SendResult{State: SendSent, Message: &msg}, false, nil
	}
	if k.outcome != "" {
		return SendResult{State: k.outcome}, false, nil
	}
	queued, err := s.GetQueued(ctx, userID, convID)
	if err != nil {
		return SendResult{}, false, err
	}
	if queued != nil && queued.ID == k.sendID {
		out := SendResult{State: SendQueued, Queued: queued}
		if queued.State != "" {
			out.State = queued.State
		}
		return out, false, nil
	}
	open, err := s.openSends(ctx, userID, convID)
	if err != nil {
		return SendResult{}, false, err
	}
	for _, o := range open {
		switch {
		case o.key != queuedKey(k.sendID):
		case o.req.Queued == nil:
			return SendResult{State: SendUnconfirmed}, true, nil
		case o.req.Steer:
			q := *o.req.Queued
			q.State = QueuedUnconfirmed
			return SendResult{State: SendUnconfirmed, Queued: &q}, false, nil
		default:
			return SendResult{State: SendQueued, Queued: o.req.Queued}, false, nil
		}
	}
	return SendResult{}, false, nil
}

// giveUpSend closes a send nothing more can be learned about.
func (s *Store) giveUpSend(ctx context.Context, turnKey string) error {
	return s.inTx(ctx, func(tx *sql.Tx) error {
		if _, err := tx.ExecContext(ctx,
			`UPDATE chat_send_keys SET outcome = 'unconfirmed' WHERE send_id = ? AND outcome = ''`, strings.TrimPrefix(turnKey, "chat-")); err != nil {
			return fmt.Errorf("give up chat send key: %w", err)
		}
		if _, err := tx.ExecContext(ctx, `DELETE FROM chat_sends WHERE turn_key = ?`, turnKey); err != nil {
			return fmt.Errorf("give up chat send: %w", err)
		}
		return nil
	})
}

// openSteer writes a mid-turn message down before it is offered. One whose fate
// is unknown comes first: nothing is put past it into the same turn.
func (s *Store) openSteer(ctx context.Context, userID, convID int64, o openSend) error {
	raw, err := json.Marshal(o.req)
	if err != nil {
		return fmt.Errorf("encode chat steer: %w", err)
	}
	res, err := s.db.ExecContext(ctx,
		`INSERT INTO chat_sends (turn_key, user_id, session_id, platform_session_id, request, created_at)
		 SELECT ?, ?, c.id, ?, ?, ? FROM chat_sessions c
		 WHERE c.id = ? AND NOT EXISTS (SELECT 1 FROM chat_sends w WHERE w.session_id = c.id AND json_extract(w.request, '$.steer'))`,
		o.key, userID, o.sessionID, string(raw), o.createdAt, convID)
	if err != nil {
		return fmt.Errorf("save chat steer: %w", err)
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return ErrQueueFull
	}
	return nil
}

// recordSteer stores a message the running turn took, even if it was canceled
// meanwhile.
func (s *Store) recordSteer(ctx context.Context, userID, convID int64, o openSend) (Message, error) {
	return s.appendMessageWith(ctx, userID, convID, RoleUser, o.req.Content, false, "", 0, nil, turnOrigin{topicID: o.req.TopicID},
		func(tx *sql.Tx, messageID int64) error {
			if err := answerKey(ctx, tx, o.key, messageID); err != nil {
				return err
			}
			if _, err := tx.ExecContext(ctx, `DELETE FROM chat_sends WHERE turn_key = ?`, o.key); err != nil {
				return fmt.Errorf("close chat steer: %w", err)
			}
			_, err := clearWaiting(ctx, tx, userID, convID, o.req.Queued.ID)
			return err
		})
}

// closeSteer forgets a mid-turn message the turn did not take. It reports false
// for one canceled meanwhile.
func (s *Store) closeSteer(ctx context.Context, userID, convID int64, o openSend) (dropped bool, err error) {
	err = s.inTx(ctx, func(tx *sql.Tx) error {
		res, err := tx.ExecContext(ctx, `DELETE FROM chat_sends WHERE turn_key = ?`, o.key)
		if err != nil {
			return fmt.Errorf("drop chat steer: %w", err)
		}
		n, _ := res.RowsAffected()
		dropped = n > 0
		_, err = clearWaiting(ctx, tx, userID, convID, o.req.Queued.ID)
		return err
	})
	return dropped, err
}
