// Package chat is PRD-1 (AI 채팅 탭): each user's one conversation, its
// messages, and the codex session on session-platform that answers it.
package chat

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strings"
)

// Role is who wrote a message. The DB CHECK constraint mirrors these values.
type Role string

const (
	RoleUser      Role = "user"
	RoleAssistant Role = "assistant"
)

const titleRunes = 40

// ErrNotFound is returned when a session does not exist or is not owned by
// the caller.
var ErrNotFound = errors.New("chat session not found")

// Session is one row of chat_sessions.
//
// PlatformSessionID is the codex session answering this conversation, and the
// apps are told which one it is so an action on it can name the session it was
// shown. Empty until the first message opens one. The transcript offset stays
// unexported: it is this server's own cursor into the platform transcript and
// means nothing to a screen.
type Session struct {
	ID        int64  `json:"id"`
	Title     string `json:"title"`
	CreatedAt int64  `json:"created_at"`
	UpdatedAt int64  `json:"updated_at"`

	PlatformSessionID string `json:"session_id"`

	transcriptOffset int64
	// transcriptDelivered is non-zero only when transcriptOffset is the input
	// marker of a turn this server stopped following before it ended: it is
	// the transcript position up to which that turn's output was already
	// stored, as an interrupted answer. Picking the turn up again starts from
	// its marker — so it is recognised as the same turn — and stores only what
	// came after this point.
	transcriptDelivered int64
}

// Message is one row of chat_messages.
//
// Interrupted marks a reply the codex session did not finish — the platform
// ended its turn with a status other than ok, or this server lost the follow.
// Content is then the answer as far as it got, unrewritten, and the apps say
// it was interrupted instead of showing it as the session's answer. Rows from
// before the column default to false, which is what every reply the old code
// stored claimed to be.
type Message struct {
	ID          int64  `json:"id"`
	Role        Role   `json:"role"`
	Content     string `json:"content"`
	CreatedAt   int64  `json:"created_at"`
	Interrupted bool   `json:"interrupted"`

	// TopicID is the topic this message was sent in, settled at the send and
	// never moved. Zero is a general message.
	TopicID   int64  `json:"topic_id,omitempty"`
	TopicKind string `json:"topic_kind,omitempty"`

	// Attachments is what this message carried, named so the sender can tell
	// later what they sent. Omitted when empty, which keeps a text-only
	// message byte-identical to what an older app already knows how to read.
	Attachments []MessageAttachment `json:"attachments,omitempty"`

	// ticket is the platform receipt the write returned for the turn this
	// message became, and seq the turn number it was accepted as (AC-N11's
	// `<run>-<n>`). They are unexported because they are not the app's to
	// hold: a receipt names a run of a conversation inside the session's pod,
	// the app names a request by this row's own id, and this server is what
	// maps one to the other (stop.go).
	//
	// Empty on replies, on a message that joined a turn already running, and
	// on rows written before the column — all of which are requests this
	// server cannot name, which is a different answer from a receipt whose run
	// is gone.
	ticket string
	seq    int
}

// Receipt reports the platform receipt for this message's turn and whether
// there is one. It is a method rather than a field so the receipt stays out of
// the JSON the apps read.
func (m Message) Receipt() (ticket string, seq int, ok bool) {
	return m.ticket, m.seq, m.ticket != ""
}

// Store is the user-scoped facade.
type Store struct {
	db *sql.DB
}

// New wires a Store onto an open *sql.DB.
func New(db *sql.DB) *Store { return &Store{db: db} }

const sessionColumns = `id, title, created_at, updated_at, platform_session_id, transcript_offset, transcript_delivered`

func scanSession(row interface{ Scan(...any) error }) (Session, error) {
	var out Session
	err := row.Scan(&out.ID, &out.Title, &out.CreatedAt, &out.UpdatedAt, &out.PlatformSessionID, &out.transcriptOffset, &out.transcriptDelivered)
	return out, err
}

// Conversation returns the user's conversation — the most recently active
// one, from before the chat tab became a single conversation — creating it
// on first use.
func (s *Store) Conversation(ctx context.Context, userID int64) (Session, error) {
	read := func() (Session, error) {
		return scanSession(s.db.QueryRowContext(ctx,
			`SELECT `+sessionColumns+` FROM chat_sessions WHERE user_id = ? ORDER BY updated_at DESC, id DESC LIMIT 1`, userID))
	}
	out, err := read()
	if errors.Is(err, sql.ErrNoRows) {
		// Requests arriving together for a person's first conversation share
		// one: what each keeps apart by conversation would not meet otherwise.
		if _, err := s.db.ExecContext(ctx,
			`INSERT INTO chat_sessions (user_id) SELECT u.id FROM users u
			 WHERE u.id = ? AND NOT EXISTS (SELECT 1 FROM chat_sessions c WHERE c.user_id = u.id)`, userID); err != nil {
			return Session{}, fmt.Errorf("insert chat session: %w", err)
		}
		out, err = read()
	}
	if err != nil {
		return Session{}, fmt.Errorf("get chat conversation: %w", err)
	}
	return out, nil
}

// SetPlatform records the codex session answering a conversation and how far
// its transcript has been read. offset is a turn boundary, so nothing of the
// turn after it has been delivered yet.
func (s *Store) SetPlatform(ctx context.Context, userID, id int64, platformSessionID string, offset int64) error {
	return s.setPlatform(ctx, userID, id, platformSessionID, offset, 0)
}

// SetAbandoned records a turn this server stopped following while the
// platform may still be writing it: turnStart is its input marker and
// delivered how far its output was already stored (PRD-1 AC1, 2026-12-01).
func (s *Store) SetAbandoned(ctx context.Context, userID, id int64, platformSessionID string, turnStart, delivered int64) error {
	return s.setPlatform(ctx, userID, id, platformSessionID, turnStart, delivered)
}

func (s *Store) setPlatform(ctx context.Context, userID, id int64, platformSessionID string, offset, delivered int64) error {
	return s.inTx(ctx, func(tx *sql.Tx) error {
		// Another session knows nothing of the topic under way, so its next
		// message brings the summary along again.
		if _, err := tx.ExecContext(ctx,
			`UPDATE chat_topics SET needs_context = 1 WHERE session_id = ? AND user_id = ? AND state = 'active'
			   AND EXISTS (SELECT 1 FROM chat_sessions WHERE id = ? AND platform_session_id <> ?)`,
			id, userID, id, platformSessionID); err != nil {
			return fmt.Errorf("ask for chat topic context: %w", err)
		}
		res, err := tx.ExecContext(ctx,
			`UPDATE chat_sessions SET platform_session_id = ?, transcript_offset = ?, transcript_delivered = ? WHERE id = ? AND user_id = ?`,
			platformSessionID, offset, delivered, id, userID)
		if err != nil {
			return fmt.Errorf("update chat platform session: %w", err)
		}
		if n, _ := res.RowsAffected(); n == 0 {
			return ErrNotFound
		}
		return nil
	})
}

// namesTurns reports whether a general message has to name the turn it is for:
// the person has topics, and the platform gave this conversation receipts to
// name one by.
func (s *Store) namesTurns(ctx context.Context, userID, convID int64) (bool, error) {
	var names int
	err := s.db.QueryRowContext(ctx,
		`SELECT 1 FROM chat_topics t JOIN chat_messages m
		 WHERE t.user_id = ? AND m.session_id = ? AND m.role = 'user' AND m.platform_ticket <> '' LIMIT 1`,
		userID, convID).Scan(&names)
	if errors.Is(err, sql.ErrNoRows) {
		return false, nil
	}
	if err != nil {
		return false, fmt.Errorf("look up chat topics and receipts: %w", err)
	}
	return true, nil
}

// CreateSession starts an empty conversation.
func (s *Store) CreateSession(ctx context.Context, userID int64) (Session, error) {
	res, err := s.db.ExecContext(ctx, `INSERT INTO chat_sessions (user_id) VALUES (?)`, userID)
	if err != nil {
		return Session{}, fmt.Errorf("insert chat session: %w", err)
	}
	id, err := res.LastInsertId()
	if err != nil {
		return Session{}, fmt.Errorf("last insert id: %w", err)
	}
	return s.GetSession(ctx, userID, id)
}

// GetSession returns one session owned by userID.
func (s *Store) GetSession(ctx context.Context, userID, id int64) (Session, error) {
	out, err := scanSession(s.db.QueryRowContext(ctx,
		`SELECT `+sessionColumns+` FROM chat_sessions WHERE id = ? AND user_id = ?`, id, userID))
	if errors.Is(err, sql.ErrNoRows) {
		return Session{}, ErrNotFound
	}
	if err != nil {
		return Session{}, fmt.Errorf("get chat session: %w", err)
	}
	return out, nil
}

// MessagePage is one page of a conversation, oldest first — the shape every
// read of the messages answers in.
//
// HasMore is whether the conversation has messages before the page's first
// one, and PrevCursor is the id to ask for that page by. They are left out
// when there is nothing before the page, so a reader that has reached the
// start of the conversation is told so rather than offered another read.
type MessagePage struct {
	Messages   []Message `json:"messages"`
	HasMore    bool      `json:"has_more,omitempty"`
	PrevCursor int64     `json:"prev_cursor,omitempty"`
	// HasNewer is set by the reads that can end short of the newest message.
	HasNewer bool `json:"has_newer,omitempty"`
}

// MessagePageLimit is the page a read gets when it names no size, and
// MessagePageLimitMax is the largest it may name.
//
// The chat tab is one conversation that only grows (AC4), so there is no read
// of it that is not a page: a whole-conversation read cost more with every
// turn and was megabytes on a long one (PRD-AI채팅.AC1, 2026-11-28 개정).
const (
	MessagePageLimit    = 50
	MessagePageLimitMax = 200
)

// LatestMessages returns the newest page of a session's messages, oldest
// first — what a screen opening on the conversation shows.
func (s *Store) LatestMessages(ctx context.Context, userID, sessionID int64, limit int) (MessagePage, error) {
	if _, err := s.GetSession(ctx, userID, sessionID); err != nil {
		return MessagePage{}, err
	}
	limit = messagePageLimit(limit)
	rows, err := s.db.QueryContext(ctx,
		`SELECT `+messageColumns+` FROM chat_messages WHERE session_id = ? ORDER BY id DESC LIMIT ?`,
		sessionID, limit+1)
	newestFirst, err := scanMessages(rows, err)
	if err != nil {
		return MessagePage{}, err
	}
	page := pageOf(newestFirst, limit)
	if err := loadAttachments(ctx, s.db, sessionID, page.Messages); err != nil {
		return MessagePage{}, err
	}
	return page, nil
}

// MessagesBefore returns the page of a session's messages right before
// beforeID, oldest first — the page a reader scrolling back asks for next.
func (s *Store) MessagesBefore(ctx context.Context, userID, sessionID, beforeID int64, limit int) (MessagePage, error) {
	if _, err := s.GetSession(ctx, userID, sessionID); err != nil {
		return MessagePage{}, err
	}
	limit = messagePageLimit(limit)
	rows, err := s.db.QueryContext(ctx,
		`SELECT `+messageColumns+` FROM chat_messages WHERE session_id = ? AND id < ? ORDER BY id DESC LIMIT ?`,
		sessionID, beforeID, limit+1)
	newestFirst, err := scanMessages(rows, err)
	if err != nil {
		return MessagePage{}, err
	}
	page := pageOf(newestFirst, limit)
	if err := loadAttachments(ctx, s.db, sessionID, page.Messages); err != nil {
		return MessagePage{}, err
	}
	return page, nil
}

// MessagesAfter returns a session's messages whose id is greater than afterID,
// oldest first, at most one page of them.
//
// The page carries no HasMore: what is left over here is *newer* than the
// page, and the reader finds it by continuing from the page's last id on its
// next read — the same cursor it already keeps. Saying "there is more" in a
// field that means "more before this" would point the wrong way.
func (s *Store) MessagesAfter(ctx context.Context, userID, sessionID, afterID int64, limit int) ([]Message, error) {
	if _, err := s.GetSession(ctx, userID, sessionID); err != nil {
		return nil, err
	}
	rows, err := s.db.QueryContext(ctx,
		`SELECT `+messageColumns+` FROM chat_messages WHERE session_id = ? AND id > ? ORDER BY id LIMIT ?`,
		sessionID, afterID, messagePageLimit(limit))
	out, err := scanMessages(rows, err)
	if err != nil {
		return nil, err
	}
	// The incremental read carries them too: a message first seen here is a
	// message the screen will keep, and it has to arrive whole.
	if err := loadAttachments(ctx, s.db, sessionID, out); err != nil {
		return nil, err
	}
	return out, nil
}

// MessagesAround is the page a reader returning to messageID asks for: that
// message with what is on either side of it, however far back it is. topicID
// keeps it to one topic; 0 is the whole conversation. A message that is not
// there, or not in that topic, is ErrNotFound.
func (s *Store) MessagesAround(ctx context.Context, userID, sessionID, topicID, messageID int64, limit int) (MessagePage, error) {
	at, err := s.Request(ctx, userID, sessionID, messageID)
	if err != nil {
		return MessagePage{}, err
	}
	if topicID != 0 && at.TopicID != topicID {
		return MessagePage{}, ErrNotFound
	}
	middle := []Message{at}
	if err := loadAttachments(ctx, s.db, sessionID, middle); err != nil {
		return MessagePage{}, err
	}
	half := max(messagePageLimit(limit)/2, 1)
	var page MessagePage
	if topicID == 0 {
		page, err = s.MessagesBefore(ctx, userID, sessionID, messageID, half)
	} else {
		page, err = s.TopicMessages(ctx, userID, topicID, messageID, half)
	}
	if err != nil {
		return MessagePage{}, err
	}
	after, err := s.MessagesFollowing(ctx, userID, sessionID, topicID, messageID, half)
	if err != nil {
		return MessagePage{}, err
	}
	page.Messages = append(append(page.Messages, middle...), after.Messages...)
	page.HasNewer = after.HasNewer
	return page, nil
}

// MessagesFollowing is the page right after afterID, oldest first, saying
// whether there is more after it.
func (s *Store) MessagesFollowing(ctx context.Context, userID, sessionID, topicID, afterID int64, limit int) (MessagePage, error) {
	if _, err := s.GetSession(ctx, userID, sessionID); err != nil {
		return MessagePage{}, err
	}
	limit = messagePageLimit(limit)
	var rows *sql.Rows
	var err error
	if topicID == 0 {
		rows, err = s.db.QueryContext(ctx,
			`SELECT `+messageColumns+` FROM chat_messages WHERE session_id = ? AND id > ? ORDER BY id LIMIT ?`,
			sessionID, afterID, limit+1)
	} else {
		rows, err = s.db.QueryContext(ctx,
			`SELECT `+messageColumns+` FROM chat_messages WHERE topic_id = ? AND session_id = ? AND id > ? ORDER BY id LIMIT ?`,
			topicID, sessionID, afterID, limit+1)
	}
	out, err := scanMessages(rows, err)
	if err != nil {
		return MessagePage{}, err
	}
	page := MessagePage{Messages: out, HasNewer: len(out) > limit}
	if page.HasNewer {
		page.Messages = out[:limit]
	}
	return page, loadAttachments(ctx, s.db, sessionID, page.Messages)
}

// topicTalk is the last of what was said in a topic, newest first, without its
// investigations.
func (s *Store) topicTalk(ctx context.Context, sessionID, topicID int64, limit int) ([]Message, error) {
	rows, err := s.db.QueryContext(ctx,
		`SELECT `+messageColumns+` FROM chat_messages
		 WHERE topic_id = ? AND session_id = ? AND topic_kind <> 'investigation' ORDER BY id DESC LIMIT ?`,
		topicID, sessionID, limit)
	out, err := scanMessages(rows, err)
	if err != nil {
		return nil, err
	}
	return out, loadAttachments(ctx, s.db, sessionID, out)
}

func messagePageLimit(limit int) int {
	switch {
	case limit <= 0:
		return MessagePageLimit
	case limit > MessagePageLimitMax:
		return MessagePageLimitMax
	default:
		return limit
	}
}

// pageOf turns the rows of a page read — newest first, one more than the page
// holds — into the page itself. That one extra row is how the DB answers
// "is there more before this" in the same read, instead of a second count
// over a conversation that only grows.
func pageOf(newestFirst []Message, limit int) MessagePage {
	page := MessagePage{Messages: []Message{}, HasMore: len(newestFirst) > limit}
	if page.HasMore {
		newestFirst = newestFirst[:limit]
	}
	for i := len(newestFirst) - 1; i >= 0; i-- {
		page.Messages = append(page.Messages, newestFirst[i])
	}
	if page.HasMore {
		page.PrevCursor = page.Messages[0].ID
	}
	return page
}

// RequestsWithReceipt returns the session's most recent user messages that
// carry a platform receipt, newest first and at most limit of them.
//
// Newest first and bounded because this is the candidate set for "which of my
// requests is the session running" (stop.go): a receipt is only meaningful for
// the run that issued it, the run holds a bounded book of them, and a page
// that walked the whole conversation would ask the platform about turns that
// ended days ago. The bound is the caller's to state rather than to hide.
func (s *Store) RequestsWithReceipt(ctx context.Context, userID, sessionID int64, limit int) ([]Message, error) {
	if _, err := s.GetSession(ctx, userID, sessionID); err != nil {
		return nil, err
	}
	if limit <= 0 {
		return []Message{}, nil
	}
	rows, err := s.db.QueryContext(ctx,
		`SELECT `+messageColumns+` FROM chat_messages
		 WHERE session_id = ? AND role = 'user' AND platform_ticket <> ''
		 ORDER BY id DESC LIMIT ?`, sessionID, limit)
	return scanMessages(rows, err)
}

// Request returns one message of the session owned by userID. It is how an id
// the app names becomes a row: the lookup is scoped to that user's own
// conversation, so naming another user's message answers ErrNotFound rather
// than reaching it.
func (s *Store) Request(ctx context.Context, userID, sessionID, messageID int64) (Message, error) {
	if _, err := s.GetSession(ctx, userID, sessionID); err != nil {
		return Message{}, err
	}
	var m Message
	err := s.db.QueryRowContext(ctx,
		`SELECT `+messageColumns+` FROM chat_messages WHERE id = ? AND session_id = ?`, messageID, sessionID,
	).Scan(&m.ID, &m.Role, &m.Content, &m.CreatedAt, &m.Interrupted, &m.ticket, &m.seq, &m.TopicID, &m.TopicKind)
	if errors.Is(err, sql.ErrNoRows) {
		return Message{}, ErrNotFound
	}
	if err != nil {
		return Message{}, fmt.Errorf("get chat message: %w", err)
	}
	return m, nil
}

// MessageAttachment is one file a sent message carried, as the history
// remembers it: enough to say which file it was, and nothing more.
//
// Not the transfer copy's id, deliberately. That id names a row and a file
// that the twenty-four hour sweep deletes, so after the sweep it would name
// nothing — a handle that looks live and is not. What is left is what
// identifies the file to the person who sent it: its name, its format, its
// size, and the digest that tells two files of the same name apart.
type MessageAttachment struct {
	Filename string         `json:"filename"`
	Kind     AttachmentKind `json:"kind"`
	Bytes    int64          `json:"bytes"`
	SHA256   string         `json:"sha256"`
}

// loadAttachments fills in what each of these messages carried, in one query
// rather than one per message: a page is up to MessagePageLimitMax messages,
// and a query per bubble would be that many round trips.
//
// The session and the page's id range are named rather than the messages, so
// the SQL is one fixed statement instead of an `IN (?,?,…)` built per call — a
// shape a reader can see whole, and the one the data-model check reads. The
// range is what keeps it to the page: the conversation only grows (AC4), and
// a page must not pay for the files of the messages it does not show.
func loadAttachments(ctx context.Context, q queryer, sessionID int64, msgs []Message) error {
	at := make(map[int64]int, len(msgs))
	var first, last int64
	for i, m := range msgs {
		// Only a user's own message can carry anything, so a page of replies
		// asks nothing at all.
		if m.Role != RoleUser {
			continue
		}
		if len(at) == 0 {
			first, last = m.ID, m.ID
		}
		first, last = min(first, m.ID), max(last, m.ID)
		at[m.ID] = i
	}
	if len(at) == 0 {
		return nil
	}
	rows, err := q.QueryContext(ctx,
		`SELECT message_id, filename, kind, bytes, sha256 FROM chat_message_attachments
		 WHERE message_id IN (SELECT id FROM chat_messages WHERE session_id = ? AND id >= ? AND id <= ?)
		 ORDER BY message_id, position`, sessionID, first, last)
	if err != nil {
		return fmt.Errorf("list chat message attachments: %w", err)
	}
	defer func() { _ = rows.Close() }()
	for rows.Next() {
		var id int64
		var a MessageAttachment
		if err := rows.Scan(&id, &a.Filename, &a.Kind, &a.Bytes, &a.SHA256); err != nil {
			return fmt.Errorf("scan chat message attachment: %w", err)
		}
		if i, ok := at[id]; ok {
			msgs[i].Attachments = append(msgs[i].Attachments, a)
		}
	}
	return rows.Err()
}

// loadMessageAttachments is the same load for one message, which is what an
// append's own read-back needs: the row is not committed yet, so the session
// query above cannot see it from outside the transaction.
func loadMessageAttachments(ctx context.Context, q queryer, m *Message) error {
	rows, err := q.QueryContext(ctx,
		`SELECT filename, kind, bytes, sha256 FROM chat_message_attachments
		 WHERE message_id = ? ORDER BY position`, m.ID)
	if err != nil {
		return fmt.Errorf("list chat message attachments: %w", err)
	}
	defer func() { _ = rows.Close() }()
	for rows.Next() {
		var a MessageAttachment
		if err := rows.Scan(&a.Filename, &a.Kind, &a.Bytes, &a.SHA256); err != nil {
			return fmt.Errorf("scan chat message attachment: %w", err)
		}
		m.Attachments = append(m.Attachments, a)
	}
	return rows.Err()
}

// queryer is the part of *sql.DB and *sql.Tx that these loads need, so the
// same code serves a read and the read-back inside an append's transaction.
type queryer interface {
	QueryContext(ctx context.Context, query string, args ...any) (*sql.Rows, error)
	QueryRowContext(ctx context.Context, query string, args ...any) *sql.Row
}

func scanMessages(rows *sql.Rows, err error) ([]Message, error) {
	if err != nil {
		return nil, fmt.Errorf("list chat messages: %w", err)
	}
	defer func() { _ = rows.Close() }()
	out := []Message{}
	for rows.Next() {
		var m Message
		if err := rows.Scan(&m.ID, &m.Role, &m.Content, &m.CreatedAt, &m.Interrupted, &m.ticket, &m.seq, &m.TopicID, &m.TopicKind); err != nil {
			return nil, fmt.Errorf("scan chat message: %w", err)
		}
		out = append(out, m)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	return out, nil
}

const messageColumns = `id, role, content, created_at, interrupted, platform_ticket, platform_seq, COALESCE(topic_id, 0), topic_kind`

// AppendMessage stores a message in a session owned by userID and bumps the
// session's activity time. The first user message also becomes the title.
//
// It records no receipt, which is right for the two callers that have none: a
// reply, and a message that joined a turn already running (that turn's receipt
// belongs to the request that started it, not to this one).
func (s *Store) AppendMessage(ctx context.Context, userID, sessionID int64, role Role, content string) (Message, error) {
	return s.appendMessage(ctx, userID, sessionID, role, content, false, "", 0, nil, turnOrigin{})
}

// AppendRequest stores a user message together with the receipt the platform
// returned for the turn it became, so a later intent can name this request
// (stop.go). A write the platform took without answering a receipt stores an
// empty one rather than a guess.
//
// attachments is what the message carried, recorded in the same transaction as
// the message: a bubble that says it has a photo and a record that says it
// does not would be worse than neither, and the two can only disagree if they
// are written apart.
func (s *Store) AppendRequest(
	ctx context.Context, userID, sessionID int64, content, ticket string, seq int,
	attachments ...Attachment,
) (Message, error) {
	return s.appendMessage(ctx, userID, sessionID, RoleUser, content, false, ticket, seq, attachments, turnOrigin{})
}

// AppendReply stores a codex reply, saying whether the turn behind it was
// interrupted. Separate from AppendMessage so a caller that has no turn — a
// user's own message — cannot accidentally claim one way or the other.
func (s *Store) AppendReply(ctx context.Context, userID, sessionID int64, content string, interrupted bool) (Message, error) {
	return s.appendMessage(ctx, userID, sessionID, RoleAssistant, content, interrupted, "", 0, nil, turnOrigin{})
}

func (s *Store) appendMessage(
	ctx context.Context, userID, sessionID int64, role Role, content string, interrupted bool,
	ticket string, seq int, attachments []Attachment, origin turnOrigin,
) (Message, error) {
	return s.appendMessageWith(ctx, userID, sessionID, role, content, interrupted, ticket, seq, attachments, origin, nil)
}

// appendMessageWith also runs also, when set, in the message's transaction.
func (s *Store) appendMessageWith(
	ctx context.Context, userID, sessionID int64, role Role, content string, interrupted bool,
	ticket string, seq int, attachments []Attachment, origin turnOrigin, also func(tx *sql.Tx, messageID int64) error,
) (Message, error) {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return Message{}, fmt.Errorf("begin: %w", err)
	}
	defer func() { _ = tx.Rollback() }()

	var title string
	err = tx.QueryRowContext(ctx,
		`SELECT title FROM chat_sessions WHERE id = ? AND user_id = ?`, sessionID, userID).Scan(&title)
	if errors.Is(err, sql.ErrNoRows) {
		return Message{}, ErrNotFound
	}
	if err != nil {
		return Message{}, fmt.Errorf("lookup chat session: %w", err)
	}
	res, err := tx.ExecContext(ctx,
		`INSERT INTO chat_messages (session_id, role, content, interrupted, platform_ticket, platform_seq, topic_id, topic_kind, topic_run, topic_held)
		 VALUES (?, ?, ?, ?, ?, ?, NULLIF(?, 0), ?, ?, ?)`,
		sessionID, string(role), content, interrupted, ticket, seq, origin.topicID, origin.kind, origin.run, origin.held)
	if err != nil {
		return Message{}, fmt.Errorf("insert chat message: %w", err)
	}
	id, err := res.LastInsertId()
	if err != nil {
		return Message{}, fmt.Errorf("last insert id: %w", err)
	}
	if also != nil {
		if err := also(tx, id); err != nil {
			return Message{}, err
		}
	}
	for i, att := range attachments {
		if _, err := tx.ExecContext(ctx,
			`INSERT INTO chat_message_attachments (message_id, position, filename, kind, bytes, sha256)
			 VALUES (?, ?, ?, ?, ?, ?)`,
			id, i, att.Filename, string(att.Kind), att.Bytes, att.SHA256); err != nil {
			return Message{}, fmt.Errorf("insert chat message attachment: %w", err)
		}
	}
	if title == "" && role == RoleUser {
		title = deriveTitle(content)
		// A conversation that opens with a photo and no words has no words to
		// take a title from, and an untitled row in the list is one the sender
		// cannot pick out. The first file's name is what they chose it by.
		if title == "" && len(attachments) > 0 {
			title = deriveTitle(attachments[0].Filename)
		}
	}
	if _, err := tx.ExecContext(ctx,
		`UPDATE chat_sessions SET title = ?, updated_at = unixepoch() WHERE id = ?`, title, sessionID); err != nil {
		return Message{}, fmt.Errorf("touch chat session: %w", err)
	}
	var m Message
	if err := tx.QueryRowContext(ctx,
		`SELECT `+messageColumns+` FROM chat_messages WHERE id = ?`, id,
	).Scan(&m.ID, &m.Role, &m.Content, &m.CreatedAt, &m.Interrupted, &m.ticket, &m.seq, &m.TopicID, &m.TopicKind); err != nil {
		return Message{}, fmt.Errorf("reload chat message: %w", err)
	}
	// Read back rather than built from the argument, so what the send's own
	// response shows is what a later re-open will show — one source, not two.
	if err := loadMessageAttachments(ctx, tx, &m); err != nil {
		return Message{}, err
	}
	if err := tx.Commit(); err != nil {
		return Message{}, fmt.Errorf("commit: %w", err)
	}
	return m, nil
}

// QueuedMessage is a message held for after the turn in progress — the
// store-backed twin of Engine's in-memory Pending, durable so a restart
// between the busy check and the write does not lose it.
type QueuedMessage struct {
	// ID names this queued message for its whole life, so a cancel can say
	// which message it means: by the time the tap arrives the one the screen
	// showed may already have gone out and a newer one taken its place.
	ID       string `json:"id"`
	Content  string `json:"content"`
	QueuedAt int64  `json:"queued_at"`
	// AttachmentIDs are the photos held with this message (attachments.go).
	// Ids rather than platform digests: the upload is part of the dispatch that
	// failed, so the retry does it again — and a digest kept here would name a
	// file in a pod this conversation may no longer be talking to.
	AttachmentIDs []string `json:"attachment_ids,omitempty"`
	// TopicID is the topic it was sent in; zero is a general message.
	TopicID int64 `json:"topic_id,omitempty"`
	// State is empty while it has not gone out. QueuedUnconfirmed went out
	// without an answer and may be running; QueuedRefused was turned down too
	// often to be tried again. Both can be canceled.
	State string `json:"state,omitempty"`
}

// GetQueued returns the message queued behind the session's turn in
// progress, if any.
func (s *Store) GetQueued(ctx context.Context, userID, sessionID int64) (*QueuedMessage, error) {
	var id, content, attachments sql.NullString
	var queuedAt sql.NullInt64
	var topicID int64
	var state string
	err := s.db.QueryRowContext(ctx,
		`SELECT c.queued_id, c.queued_content, c.queued_at, c.queued_attachments, COALESCE(c.queued_topic_id, 0),
		        CASE WHEN o.state = 'sent' THEN 'unconfirmed' WHEN o.attempts >= ? THEN 'refused' ELSE '' END
		 FROM chat_sessions c LEFT JOIN chat_sends o ON o.turn_key = 'chat-' || c.queued_id AND o.session_id = c.id
		 WHERE c.id = ? AND c.user_id = ?`, maxSendAttempts, sessionID, userID,
	).Scan(&id, &content, &queuedAt, &attachments, &topicID, &state)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, fmt.Errorf("get queued message: %w", err)
	}
	if !queuedWaiting(content, attachments) {
		return nil, nil
	}
	return &QueuedMessage{ID: id.String, Content: content.String, QueuedAt: queuedAt.Int64,
		AttachmentIDs: decodeAttachmentIDs(attachments), TopicID: topicID, State: state}, nil
}

// queuedWaiting reports whether a session row holds a waiting message. Files
// with no words are one: reading empty content alone as "nothing waiting"
// dropped a photo-only message sent during a reply — never delivered, and
// absent from the history.
func queuedWaiting(content, attachments sql.NullString) bool {
	return content.Valid && (content.String != "" || len(decodeAttachmentIDs(attachments)) > 0)
}

// SetQueued holds content for after the session's turn in progress ends,
// whatever waited before.
func (s *Store) SetQueued(ctx context.Context, userID, sessionID int64, id, content string, queuedAt int64, attachmentIDs ...string) (QueuedMessage, error) {
	return s.setQueued(ctx, userID, sessionID, QueuedMessage{ID: id, Content: content, QueuedAt: queuedAt, AttachmentIDs: attachmentIDs})
}

func (s *Store) setQueued(ctx context.Context, userID, sessionID int64, q QueuedMessage) (QueuedMessage, error) {
	res, err := s.db.ExecContext(ctx,
		`UPDATE chat_sessions SET queued_id = ?, queued_content = ?, queued_at = ?, queued_attachments = ?, queued_topic_id = NULLIF(?, 0) WHERE id = ? AND user_id = ?`,
		q.ID, q.Content, q.QueuedAt, encodeAttachmentIDs(q.AttachmentIDs), q.TopicID, sessionID, userID)
	if err != nil {
		return QueuedMessage{}, fmt.Errorf("set queued message: %w", err)
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return QueuedMessage{}, ErrNotFound
	}
	return q, nil
}

// ClearQueued cancels the queued message with id, reporting whether that
// message was the one still waiting. A different id (or none) leaves the
// row alone, so a cancel never drops a message the user has not seen. A send of
// it that got no answer is then never written again; if the platform took that
// one, it still shows. A mid-turn delivery without an answer cannot be asked
// about, so nothing of it is kept.
func (s *Store) ClearQueued(ctx context.Context, userID, sessionID int64, id string) (bool, error) {
	var cleared bool
	err := s.inTx(ctx, func(tx *sql.Tx) (err error) {
		if cleared, err = clearWaiting(ctx, tx, userID, sessionID, id); err != nil {
			return err
		}
		res, err := tx.ExecContext(ctx,
			`DELETE FROM chat_sends WHERE turn_key = ? AND user_id = ? AND (state = 'refused' AND ? OR json_extract(request, '$.steer'))`,
			queuedKey(id), userID, cleared)
		if err != nil {
			return fmt.Errorf("drop chat send: %w", err)
		}
		if n, _ := res.RowsAffected(); n > 0 {
			cleared = true
		}
		if !cleared {
			return nil
		}
		if _, err := tx.ExecContext(ctx, `UPDATE chat_send_keys SET outcome = 'canceled' WHERE send_id = ?`, id); err != nil {
			return fmt.Errorf("cancel chat send key: %w", err)
		}
		if _, err := tx.ExecContext(ctx,
			`UPDATE chat_sends SET request = json_remove(request, '$.queued') WHERE turn_key = ? AND user_id = ?`, queuedKey(id), userID); err != nil {
			return fmt.Errorf("cancel chat send: %w", err)
		}
		return nil
	})
	return cleared, err
}

func clearWaiting(ctx context.Context, tx *sql.Tx, userID, sessionID int64, id string) (bool, error) {
	res, err := tx.ExecContext(ctx,
		`UPDATE chat_sessions SET queued_id = NULL, queued_content = NULL, queued_at = NULL, queued_attachments = NULL, queued_topic_id = NULL
		 WHERE id = ? AND user_id = ? AND queued_content IS NOT NULL AND queued_id = ?`, sessionID, userID, id)
	if err != nil {
		return false, fmt.Errorf("clear queued message: %w", err)
	}
	n, err := res.RowsAffected()
	return n > 0, err
}

// queueMessage makes q the waiting message, and reports whether it could: one
// message waits at a time, and one that went out without an answer still holds
// the place it may have to come back to.
func (s *Store) queueMessage(ctx context.Context, userID, sessionID int64, q QueuedMessage) (bool, error) {
	res, err := s.db.ExecContext(ctx,
		`UPDATE chat_sessions SET queued_id = ?, queued_content = ?, queued_at = ?, queued_attachments = ?, queued_topic_id = NULLIF(?, 0)
		 WHERE id = ? AND user_id = ? AND queued_content IS NULL
		   AND NOT EXISTS (SELECT 1 FROM chat_sends o WHERE o.session_id = chat_sessions.id AND json_extract(o.request, '$.queued.id') IS NOT NULL)`,
		q.ID, q.Content, q.QueuedAt, encodeAttachmentIDs(q.AttachmentIDs), q.TopicID, sessionID, userID)
	if err != nil {
		return false, fmt.Errorf("queue message: %w", err)
	}
	n, err := res.RowsAffected()
	return n > 0, err
}

func deriveTitle(content string) string {
	t := strings.Join(strings.Fields(content), " ")
	r := []rune(t)
	if len(r) > titleRunes {
		return string(r[:titleRunes]) + "…"
	}
	return t
}
