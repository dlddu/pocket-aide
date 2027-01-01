package chat

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strings"
)

// Topic states. At most one topic per user is active; a held topic is never
// picked as the next one until the person resumes it themselves.
const (
	TopicWaiting = "waiting"
	TopicActive  = "active"
	TopicHeld    = "held"
	TopicDone    = "done"
)

const (
	InvestigationQueued  = "queued"
	InvestigationRunning = "running"
	InvestigationDone    = "done"
	InvestigationFailed  = "failed"

	// topicKindInvestigation marks the request, and the reply to it, that a
	// person asked for ahead of starting a topic.
	topicKindInvestigation = "investigation"

	// investigationStale is when a run that never reported may be asked for
	// again. Before it a second request would only run the same work twice.
	investigationStale = 30 * 60

	MaxTopicTitleRunes = 120
)

var (
	ErrTopicNotFound       = errors.New("topic not found")
	ErrTopicNotActive      = errors.New("topic is not the active one")
	ErrTopicActiveChanged  = errors.New("the active topic changed")
	ErrTopicResolution     = errors.New("say what becomes of the active topic")
	ErrTopicOrderChanged   = errors.New("the waiting topics changed")
	ErrTopicState          = errors.New("the topic cannot move to that state")
	ErrTopicTaskMoved      = errors.New("the task is no longer linked to that topic")
	ErrTopicEmpty          = errors.New("a topic needs a title, a note or a file")
	ErrInvestigationActive = errors.New("an investigation is already under way")
)

type TopicSummary struct {
	Agreed string `json:"agreed"`
	Result string `json:"result"`
	Open   string `json:"open"`
	Next   string `json:"next"`
	// Stale says the topic has replies newer than this summary.
	Stale bool `json:"stale"`
}

type TopicInvestigation struct {
	State    string `json:"state"`
	Question string `json:"question"`
	Result   string `json:"result"`
	At       int64  `json:"at"`
}

// TopicTask is a task linked to a topic. The link is all that is kept here: the
// task itself stays with the session platform.
type TopicTask struct {
	TaskID string `json:"task_id"`
	Title  string `json:"title"`
	Source string `json:"source"`
}

// TopicNote is something added to a topic before the session was told of it.
type TopicNote struct {
	ID          int64               `json:"id"`
	Content     string              `json:"content"`
	Delivered   bool                `json:"delivered"`
	CreatedAt   int64               `json:"created_at"`
	Attachments []MessageAttachment `json:"attachments"`
}

// Topic is one subject of a person's conversation, waiting its turn, talked
// about now, held or done.
type Topic struct {
	ID            int64               `json:"id"`
	Title         string              `json:"title"`
	TitleSource   string              `json:"title_source"`
	State         string              `json:"state"`
	Position      int64               `json:"position"`
	Summary       *TopicSummary       `json:"summary,omitempty"`
	Proposal      string              `json:"proposal,omitempty"`
	Investigation *TopicInvestigation `json:"investigation,omitempty"`
	Tasks         []TopicTask         `json:"tasks"`
	NoteCount     int                 `json:"note_count"`
	PendingNotes  int                 `json:"pending_notes"`
	LastMessageID int64               `json:"last_message_id"`
	CreatedAt     int64               `json:"created_at"`
	UpdatedAt     int64               `json:"updated_at"`
	// Notes are read with one topic and left out of the list.
	Notes []TopicNote `json:"notes,omitempty"`

	needsContext     bool
	toldSession      string
	sessionID        int64
	summaryMessageID int64
}

// TopicStatus is what the chat poll carries: enough to draw the topic bar, and
// a revision that tells the app when its list is out of date.
type TopicStatus struct {
	ActiveID    int64  `json:"active_id"`
	ActiveTitle string `json:"active_title"`
	Waiting     int    `json:"waiting"`
	Held        int    `json:"held"`
	Rev         int64  `json:"rev"`
}

type NewTopic struct {
	Title       string
	Note        string
	Attachments []Attachment
	Front       bool
	Investigate bool
	// ClientKey names the request, so a repeat of it answers the topic the
	// first one made. ClientDigest is the KeyDigest of what was asked.
	ClientKey, ClientDigest string
}

type NewNote struct {
	Content                 string
	Attachments             []Attachment
	ClientKey, ClientDigest string
}

const topicSelect = `SELECT t.id, t.title, t.title_source, t.state, t.position, t.needs_context, t.told_session, t.session_id,
	t.summary_agreed, t.summary_result, t.summary_open, t.summary_next, t.summary_message_id, t.proposal,
	t.investigation_state, t.investigation_question, t.investigation_result, t.investigation_at,
	t.created_at, t.updated_at,
	(SELECT COUNT(*) FROM chat_topic_notes n WHERE n.topic_id = t.id),
	(SELECT COUNT(*) FROM chat_topic_notes n WHERE n.topic_id = t.id AND n.delivered = 0),
	COALESCE((SELECT MAX(m.id) FROM chat_messages m WHERE m.topic_id = t.id), 0)
	FROM chat_topics t`

func scanTopic(row interface{ Scan(...any) error }) (Topic, error) {
	t := Topic{Tasks: []TopicTask{}}
	var s TopicSummary
	var inv TopicInvestigation
	err := row.Scan(&t.ID, &t.Title, &t.TitleSource, &t.State, &t.Position, &t.needsContext, &t.toldSession, &t.sessionID,
		&s.Agreed, &s.Result, &s.Open, &s.Next, &t.summaryMessageID, &t.Proposal,
		&inv.State, &inv.Question, &inv.Result, &inv.At,
		&t.CreatedAt, &t.UpdatedAt, &t.NoteCount, &t.PendingNotes, &t.LastMessageID)
	if t.summaryMessageID > 0 {
		s.Stale = t.LastMessageID > t.summaryMessageID
		t.Summary = &s
	}
	if inv.State != "" {
		t.Investigation = &inv
	}
	return t, err
}

// Topics lists the user's topics: the active one, the waiting ones in order,
// the held ones, then the archive newest first. query narrows by title, note
// or summary, which is how the archive is searched.
func (s *Store) Topics(ctx context.Context, userID int64, query string) ([]Topic, error) {
	like := "%" + strings.NewReplacer(`\`, `\\`, `%`, `\%`, `_`, `\_`).Replace(strings.TrimSpace(query)) + "%"
	rows, err := s.db.QueryContext(ctx, topicSelect+`
		WHERE t.user_id = ? AND (? = '%%'
			OR t.title LIKE ? ESCAPE '\'
			OR t.summary_agreed || ' ' || t.summary_result || ' ' || t.summary_open || ' ' || t.summary_next LIKE ? ESCAPE '\'
			OR EXISTS (SELECT 1 FROM chat_topic_notes n WHERE n.topic_id = t.id AND n.content LIKE ? ESCAPE '\'))
		ORDER BY CASE t.state WHEN 'active' THEN 0 WHEN 'waiting' THEN 1 WHEN 'held' THEN 2 ELSE 3 END,
			CASE WHEN t.state = 'waiting' THEN t.position ELSE -t.updated_at END, t.id`,
		userID, like, like, like, like)
	if err != nil {
		return nil, fmt.Errorf("list chat topics: %w", err)
	}
	defer func() { _ = rows.Close() }()
	out := []Topic{}
	at := map[int64]int{}
	for rows.Next() {
		t, err := scanTopic(rows)
		if err != nil {
			return nil, fmt.Errorf("scan chat topic: %w", err)
		}
		at[t.ID] = len(out)
		out = append(out, t)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	links, err := s.db.QueryContext(ctx,
		`SELECT l.topic_id, l.task_id, l.title, l.source FROM chat_topic_tasks l
		 JOIN chat_topics t ON t.id = l.topic_id WHERE t.user_id = ? ORDER BY l.created_at, l.task_id`, userID)
	if err != nil {
		return nil, fmt.Errorf("list chat topic tasks: %w", err)
	}
	defer func() { _ = links.Close() }()
	for links.Next() {
		var id int64
		var link TopicTask
		if err := links.Scan(&id, &link.TaskID, &link.Title, &link.Source); err != nil {
			return nil, fmt.Errorf("scan chat topic task: %w", err)
		}
		if i, ok := at[id]; ok {
			out[i].Tasks = append(out[i].Tasks, link)
		}
	}
	return out, links.Err()
}

func (s *Store) TopicStatus(ctx context.Context, userID int64) (TopicStatus, error) {
	var out TopicStatus
	err := s.db.QueryRowContext(ctx,
		`SELECT COALESCE(SUM(state = 'waiting'), 0), COALESCE(SUM(state = 'held'), 0), COALESCE(SUM(rev), 0),
		        COALESCE(MAX(CASE WHEN state = 'active' THEN id END), 0),
		        COALESCE(MAX(CASE WHEN state = 'active' THEN title END), '')
		 FROM chat_topics WHERE user_id = ?`, userID,
	).Scan(&out.Waiting, &out.Held, &out.Rev, &out.ActiveID, &out.ActiveTitle)
	if err != nil {
		return TopicStatus{}, fmt.Errorf("get chat topic status: %w", err)
	}
	return out, nil
}

// Topic reads one topic with its notes. Another user's topic is not found.
func (s *Store) Topic(ctx context.Context, userID, topicID int64) (Topic, error) {
	t, err := scanTopic(s.db.QueryRowContext(ctx, topicSelect+` WHERE t.id = ? AND t.user_id = ?`, topicID, userID))
	if errors.Is(err, sql.ErrNoRows) {
		return Topic{}, ErrTopicNotFound
	}
	if err != nil {
		return Topic{}, fmt.Errorf("get chat topic: %w", err)
	}
	links, err := s.db.QueryContext(ctx,
		`SELECT task_id, title, source FROM chat_topic_tasks WHERE topic_id = ? ORDER BY created_at, task_id`, topicID)
	if err != nil {
		return Topic{}, fmt.Errorf("list chat topic tasks: %w", err)
	}
	defer func() { _ = links.Close() }()
	for links.Next() {
		var link TopicTask
		if err := links.Scan(&link.TaskID, &link.Title, &link.Source); err != nil {
			return Topic{}, fmt.Errorf("scan chat topic task: %w", err)
		}
		t.Tasks = append(t.Tasks, link)
	}
	if err := links.Err(); err != nil {
		return Topic{}, err
	}
	_ = links.Close()
	notes, _, err := s.topicNotes(ctx, topicID, false)
	t.Notes = notes
	return t, err
}

// topicNotes returns a topic's notes and, in step with them, the transfer
// copies each one holds.
func (s *Store) topicNotes(ctx context.Context, topicID int64, undelivered bool) ([]TopicNote, [][]Attachment, error) {
	rows, err := s.db.QueryContext(ctx,
		`SELECT id, content, delivered, created_at FROM chat_topic_notes
		 WHERE topic_id = ? AND (? = 0 OR delivered = 0) ORDER BY id`, topicID, undelivered)
	if err != nil {
		return nil, nil, fmt.Errorf("list chat topic notes: %w", err)
	}
	defer func() { _ = rows.Close() }()
	notes := []TopicNote{}
	at := map[int64]int{}
	for rows.Next() {
		n := TopicNote{Attachments: []MessageAttachment{}}
		if err := rows.Scan(&n.ID, &n.Content, &n.Delivered, &n.CreatedAt); err != nil {
			return nil, nil, fmt.Errorf("scan chat topic note: %w", err)
		}
		at[n.ID] = len(notes)
		notes = append(notes, n)
	}
	if err := rows.Err(); err != nil {
		return nil, nil, err
	}
	_ = rows.Close()
	files := make([][]Attachment, len(notes))
	held, err := s.db.QueryContext(ctx,
		`SELECT a.note_id, a.attachment_id, a.filename, a.kind, a.bytes, a.sha256
		 FROM chat_topic_note_attachments a JOIN chat_topic_notes n ON n.id = a.note_id
		 WHERE n.topic_id = ? ORDER BY a.note_id, a.position`, topicID)
	if err != nil {
		return nil, nil, fmt.Errorf("list chat topic note attachments: %w", err)
	}
	defer func() { _ = held.Close() }()
	for held.Next() {
		var noteID int64
		var a Attachment
		if err := held.Scan(&noteID, &a.ID, &a.Filename, &a.Kind, &a.Bytes, &a.SHA256); err != nil {
			return nil, nil, fmt.Errorf("scan chat topic note attachment: %w", err)
		}
		if i, ok := at[noteID]; ok {
			files[i] = append(files[i], a)
			notes[i].Attachments = append(notes[i].Attachments,
				MessageAttachment{Filename: a.Filename, Kind: a.Kind, Bytes: a.Bytes, SHA256: a.SHA256})
		}
	}
	return notes, files, held.Err()
}

func topicTitle(raw string) string {
	t := strings.Join(strings.Fields(raw), " ")
	if r := []rune(t); len(r) > MaxTopicTitleRunes {
		t = string(r[:MaxTopicTitleRunes])
	}
	return t
}

// CreateTopic registers a topic. Nothing of it goes to the codex session. A
// repeat of the same client key answers the topic the first one made.
func (s *Store) CreateTopic(ctx context.Context, userID, sessionID int64, in NewTopic) (Topic, error) {
	title, source := topicTitle(in.Title), "user"
	note := strings.TrimSpace(in.Note)
	if title == "" {
		title, source = deriveTitle(note), "auto"
		if title == "" && len(in.Attachments) > 0 {
			title = deriveTitle(in.Attachments[0].Filename)
		}
	}
	if title == "" {
		return Topic{}, ErrTopicEmpty
	}
	investigation := ""
	if in.Investigate {
		investigation = InvestigationQueued
	}
	var id int64
	err := s.inTx(ctx, func(tx *sql.Tx) error {
		var err error
		if id, err = topicOfKey(ctx, tx, userID, in.ClientKey, in.ClientDigest); err != nil || id != 0 {
			return err
		}
		position, err := waitingPosition(ctx, tx, userID, in.Front)
		if err != nil {
			return err
		}
		res, err := tx.ExecContext(ctx,
			`INSERT INTO chat_topics (user_id, session_id, title, title_source, position, investigation_state, investigation_run, client_key, client_digest)
			 VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?)`,
			userID, sessionID, title, source, position, investigation, in.Investigate, in.ClientKey, in.ClientDigest)
		if err != nil {
			return fmt.Errorf("insert chat topic: %w", err)
		}
		if id, err = res.LastInsertId(); err != nil {
			return err
		}
		if note == "" && len(in.Attachments) == 0 {
			return nil
		}
		return insertTopicNote(ctx, tx, id, NewNote{Content: note, Attachments: in.Attachments})
	})
	if err != nil {
		return Topic{}, err
	}
	return s.Topic(ctx, userID, id)
}

// keyed finds what an earlier request with key made; 0 is nothing. The same key
// with another digest is ErrSendKeyReused: answering it with the first one's
// result would lose what this one says.
func keyed(ctx context.Context, q queryer, key, digest, query string, args ...any) (int64, error) {
	if key == "" {
		return 0, nil
	}
	var id int64
	var was string
	err := q.QueryRowContext(ctx, query, append(args, key)...).Scan(&id, &was)
	if errors.Is(err, sql.ErrNoRows) {
		return 0, nil
	}
	if err != nil {
		return 0, fmt.Errorf("look up client key: %w", err)
	}
	if was != digest {
		return 0, ErrSendKeyReused
	}
	return id, nil
}

func topicOfKey(ctx context.Context, q queryer, userID int64, key, digest string) (int64, error) {
	return keyed(ctx, q, key, digest, `SELECT id, client_digest FROM chat_topics WHERE user_id = ? AND client_key = ?`, userID)
}

func noteOfKey(ctx context.Context, q queryer, topicID int64, key, digest string) (int64, error) {
	return keyed(ctx, q, key, digest, `SELECT id, client_digest FROM chat_topic_notes WHERE topic_id = ? AND client_key = ?`, topicID)
}

// RepeatedTopic is the topic an earlier request with key made, if any.
func (s *Store) RepeatedTopic(ctx context.Context, userID int64, key, digest string) (Topic, bool, error) {
	id, err := topicOfKey(ctx, s.db, userID, key, digest)
	if err != nil || id == 0 {
		return Topic{}, false, err
	}
	t, err := s.Topic(ctx, userID, id)
	return t, true, err
}

// RepeatedNote is topicID if an earlier request with key added its note.
func (s *Store) RepeatedNote(ctx context.Context, userID, topicID int64, key, digest string) (Topic, bool, error) {
	t, err := s.Topic(ctx, userID, topicID)
	if err != nil {
		return Topic{}, false, err
	}
	id, err := noteOfKey(ctx, s.db, topicID, key, digest)
	return t, id != 0, err
}

func (s *Store) inTx(ctx context.Context, fn func(*sql.Tx) error) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("begin: %w", err)
	}
	defer func() { _ = tx.Rollback() }()
	if err := fn(tx); err != nil {
		return err
	}
	if err := tx.Commit(); err != nil {
		return fmt.Errorf("commit: %w", err)
	}
	return nil
}

func waitingPosition(ctx context.Context, tx *sql.Tx, userID int64, front bool) (int64, error) {
	var first, last int64
	if err := tx.QueryRowContext(ctx,
		`SELECT COALESCE(MIN(position), 1), COALESCE(MAX(position), 0) FROM chat_topics
		 WHERE user_id = ? AND state = 'waiting'`, userID).Scan(&first, &last); err != nil {
		return 0, fmt.Errorf("get chat topic position: %w", err)
	}
	if front {
		return first - 1, nil
	}
	return last + 1, nil
}

func insertTopicNote(ctx context.Context, tx *sql.Tx, topicID int64, in NewNote) error {
	res, err := tx.ExecContext(ctx,
		`INSERT INTO chat_topic_notes (topic_id, content, client_key, client_digest) VALUES (?, ?, ?, ?)`,
		topicID, in.Content, in.ClientKey, in.ClientDigest)
	if err != nil {
		return fmt.Errorf("insert chat topic note: %w", err)
	}
	noteID, err := res.LastInsertId()
	if err != nil {
		return err
	}
	for i, a := range in.Attachments {
		if _, err := tx.ExecContext(ctx,
			`INSERT INTO chat_topic_note_attachments (note_id, position, attachment_id, filename, kind, bytes, sha256)
			 VALUES (?, ?, ?, ?, ?, ?, ?)`, noteID, i, a.ID, a.Filename, string(a.Kind), a.Bytes, a.SHA256); err != nil {
			return fmt.Errorf("insert chat topic note attachment: %w", err)
		}
	}
	return nil
}

// AddTopicNote adds a note to a topic that is not finished. It reaches the
// session with the topic's next message, never on its own.
func (s *Store) AddTopicNote(ctx context.Context, userID, topicID int64, in NewNote) (Topic, error) {
	in.Content = strings.TrimSpace(in.Content)
	if in.Content == "" && len(in.Attachments) == 0 {
		return Topic{}, ErrTopicEmpty
	}
	err := s.inTx(ctx, func(tx *sql.Tx) error {
		state, err := topicState(ctx, tx, userID, topicID)
		if err != nil {
			return err
		}
		if id, err := noteOfKey(ctx, tx, topicID, in.ClientKey, in.ClientDigest); err != nil || id != 0 {
			return err
		}
		if state == TopicDone {
			return ErrTopicState
		}
		if err := insertTopicNote(ctx, tx, topicID, in); err != nil {
			return err
		}
		return touchTopic(ctx, tx, topicID)
	})
	if err != nil {
		return Topic{}, err
	}
	return s.Topic(ctx, userID, topicID)
}

func topicState(ctx context.Context, tx *sql.Tx, userID, topicID int64) (string, error) {
	var state string
	err := tx.QueryRowContext(ctx,
		`SELECT state FROM chat_topics WHERE id = ? AND user_id = ?`, topicID, userID).Scan(&state)
	if errors.Is(err, sql.ErrNoRows) {
		return "", ErrTopicNotFound
	}
	if err != nil {
		return "", fmt.Errorf("get chat topic state: %w", err)
	}
	return state, nil
}

func touchTopic(ctx context.Context, tx *sql.Tx, topicID int64) error {
	if _, err := tx.ExecContext(ctx,
		`UPDATE chat_topics SET rev = rev + 1, updated_at = unixepoch() WHERE id = ?`, topicID); err != nil {
		return fmt.Errorf("touch chat topic: %w", err)
	}
	return nil
}

func (s *Store) RenameTopic(ctx context.Context, userID, topicID int64, title string) (Topic, error) {
	title = topicTitle(title)
	if title == "" {
		return Topic{}, ErrTopicEmpty
	}
	res, err := s.db.ExecContext(ctx,
		`UPDATE chat_topics SET title = ?, title_source = 'user', rev = rev + 1, updated_at = unixepoch()
		 WHERE id = ? AND user_id = ?`, title, topicID, userID)
	if err != nil {
		return Topic{}, fmt.Errorf("rename chat topic: %w", err)
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return Topic{}, ErrTopicNotFound
	}
	return s.Topic(ctx, userID, topicID)
}

// ActivateTopic makes topicID the active one. expected is the active topic the
// person was looking at when they decided (0 for none) and resolution what
// becomes of it; if either no longer fits, nothing changes.
func (s *Store) ActivateTopic(ctx context.Context, userID, topicID, expected int64, resolution string) (Topic, error) {
	err := s.inTx(ctx, func(tx *sql.Tx) error {
		if _, err := topicState(ctx, tx, userID, topicID); err != nil {
			return err
		}
		var current int64
		err := tx.QueryRowContext(ctx,
			`SELECT id FROM chat_topics WHERE user_id = ? AND state = 'active'`, userID).Scan(&current)
		if err != nil && !errors.Is(err, sql.ErrNoRows) {
			return fmt.Errorf("get active chat topic: %w", err)
		}
		if current == topicID {
			return nil
		}
		if current != expected {
			return ErrTopicActiveChanged
		}
		if current != 0 {
			if resolution != TopicDone && resolution != TopicHeld && resolution != TopicWaiting {
				return ErrTopicResolution
			}
			if err := moveTopic(ctx, tx, userID, current, resolution); err != nil {
				return err
			}
		}
		return moveTopic(ctx, tx, userID, topicID, TopicActive)
	})
	if err != nil {
		return Topic{}, err
	}
	return s.Topic(ctx, userID, topicID)
}

func moveTopic(ctx context.Context, tx *sql.Tx, userID, topicID int64, state string) error {
	var position int64
	if state == TopicWaiting {
		var err error
		if position, err = waitingPosition(ctx, tx, userID, false); err != nil {
			return err
		}
	}
	// Starting or resuming puts the topic's summary and notes in front of the
	// session again with its next message. Finishing it drops an investigation
	// that has not gone out; one that has may still deliver its result.
	if _, err := tx.ExecContext(ctx,
		`UPDATE chat_topics SET state = ?, position = ?, proposal = '',
		        needs_context = CASE WHEN ? = 'active' THEN 1 ELSE needs_context END,
		        investigation_state = CASE WHEN ? = 'done' AND investigation_state = 'queued' THEN '' ELSE investigation_state END,
		        rev = rev + 1, updated_at = unixepoch()
		 WHERE id = ? AND user_id = ?`, state, position, state, state, topicID, userID); err != nil {
		return fmt.Errorf("move chat topic: %w", err)
	}
	return nil
}

// SetTopicState moves a topic to waiting, held or done. Becoming active is
// ActivateTopic's, because that one has to settle the topic it replaces.
func (s *Store) SetTopicState(ctx context.Context, userID, topicID int64, state string) (Topic, error) {
	if state != TopicWaiting && state != TopicHeld && state != TopicDone {
		return Topic{}, ErrTopicState
	}
	err := s.inTx(ctx, func(tx *sql.Tx) error {
		current, err := topicState(ctx, tx, userID, topicID)
		if err != nil || current == state {
			return err
		}
		return moveTopic(ctx, tx, userID, topicID, state)
	})
	if err != nil {
		return Topic{}, err
	}
	return s.Topic(ctx, userID, topicID)
}

// DismissTopicProposal drops the session's suggestion to wrap the topic up.
func (s *Store) DismissTopicProposal(ctx context.Context, userID, topicID int64) (Topic, error) {
	if _, err := s.db.ExecContext(ctx,
		`UPDATE chat_topics SET proposal = '', rev = rev + 1 WHERE id = ? AND user_id = ? AND proposal <> ''`,
		topicID, userID); err != nil {
		return Topic{}, fmt.Errorf("dismiss chat topic proposal: %w", err)
	}
	return s.Topic(ctx, userID, topicID)
}

// ReorderTopics puts the waiting topics in the order given. The ids have to be
// exactly the waiting ones: an order made on an older list is refused rather
// than half applied.
func (s *Store) ReorderTopics(ctx context.Context, userID int64, ids []int64) error {
	return s.inTx(ctx, func(tx *sql.Tx) error {
		rows, err := tx.QueryContext(ctx,
			`SELECT id FROM chat_topics WHERE user_id = ? AND state = 'waiting'`, userID)
		if err != nil {
			return fmt.Errorf("list waiting chat topics: %w", err)
		}
		defer func() { _ = rows.Close() }()
		waiting := map[int64]bool{}
		for rows.Next() {
			var id int64
			if err := rows.Scan(&id); err != nil {
				return fmt.Errorf("scan waiting chat topic: %w", err)
			}
			waiting[id] = true
		}
		if err := rows.Err(); err != nil {
			return err
		}
		_ = rows.Close()
		if len(ids) != len(waiting) {
			return ErrTopicOrderChanged
		}
		for i, id := range ids {
			if !waiting[id] {
				return ErrTopicOrderChanged
			}
			delete(waiting, id)
			if _, err := tx.ExecContext(ctx,
				`UPDATE chat_topics SET position = ?, rev = rev + 1 WHERE id = ?`, i+1, id); err != nil {
				return fmt.Errorf("reorder chat topic: %w", err)
			}
		}
		return nil
	})
}

// LinkTopicTask links a task to a topic. Neither changes the other's state.
func (s *Store) LinkTopicTask(ctx context.Context, userID, topicID int64, taskID, title, source string) error {
	return s.linkTopicTask(ctx, userID, topicID, taskID, title, source, 0)
}

// linkTopicTask also records the investigation run that handed the task over.
// A task an investigation shares with another use of it is marked as such, so
// its events are not taken for that run's alone.
func (s *Store) linkTopicTask(ctx context.Context, userID, topicID int64, taskID, title, source string, run int64) error {
	return s.inTx(ctx, func(tx *sql.Tx) error {
		if _, err := topicState(ctx, tx, userID, topicID); err != nil {
			return err
		}
		res, err := tx.ExecContext(ctx,
			`INSERT INTO chat_topic_tasks (topic_id, task_id, title, source, run) VALUES (?, ?, ?, ?, ?)
			 ON CONFLICT (topic_id, task_id) DO UPDATE SET run = -1
			 WHERE excluded.run <> 0 AND run <> excluded.run AND run <> -1`, topicID, taskID, title, source, run)
		if err != nil {
			return fmt.Errorf("link chat topic task: %w", err)
		}
		if n, _ := res.RowsAffected(); n == 0 {
			return nil
		}
		return touchTopic(ctx, tx, topicID)
	})
}

// MoveTopicTask takes a linked task from one topic to another in one step, so a
// failure leaves the link where it was. The task's other links stay. Asked
// again after it was done, it changes nothing.
func (s *Store) MoveTopicTask(ctx context.Context, userID, fromID, toID int64, taskID string) error {
	return s.inTx(ctx, func(tx *sql.Tx) error {
		for _, id := range []int64{fromID, toID} {
			if _, err := topicState(ctx, tx, userID, id); err != nil {
				return err
			}
		}
		if fromID == toID {
			return ErrTopicTaskMoved
		}
		// A run is counted within its own topic, so it does not go along.
		var title string
		err := tx.QueryRowContext(ctx,
			`SELECT title FROM chat_topic_tasks WHERE topic_id = ? AND task_id = ?`, fromID, taskID).Scan(&title)
		if errors.Is(err, sql.ErrNoRows) {
			var linked bool
			if err := tx.QueryRowContext(ctx,
				`SELECT COUNT(*) FROM chat_topic_tasks WHERE topic_id = ? AND task_id = ?`, toID, taskID).Scan(&linked); err != nil {
				return fmt.Errorf("check moved chat topic task: %w", err)
			}
			if !linked {
				return ErrTopicTaskMoved
			}
			return nil
		}
		if err != nil {
			return fmt.Errorf("read chat topic task to move: %w", err)
		}
		if _, err := tx.ExecContext(ctx,
			`INSERT INTO chat_topic_tasks (topic_id, task_id, title, source) VALUES (?, ?, ?, 'user')
			 ON CONFLICT (topic_id, task_id) DO NOTHING`, toID, taskID, title); err != nil {
			return fmt.Errorf("move chat topic task: %w", err)
		}
		if _, err := tx.ExecContext(ctx, `DELETE FROM chat_topic_tasks WHERE topic_id = ? AND task_id = ?`, fromID, taskID); err != nil {
			return fmt.Errorf("unlink moved chat topic task: %w", err)
		}
		if err := touchTopic(ctx, tx, fromID); err != nil {
			return err
		}
		return touchTopic(ctx, tx, toID)
	})
}

func (s *Store) UnlinkTopicTask(ctx context.Context, userID, topicID int64, taskID string) error {
	return s.inTx(ctx, func(tx *sql.Tx) error {
		if _, err := topicState(ctx, tx, userID, topicID); err != nil {
			return err
		}
		res, err := tx.ExecContext(ctx,
			`DELETE FROM chat_topic_tasks WHERE topic_id = ? AND task_id = ?`, topicID, taskID)
		if err != nil {
			return fmt.Errorf("unlink chat topic task: %w", err)
		}
		if n, _ := res.RowsAffected(); n == 0 {
			return nil
		}
		return touchTopic(ctx, tx, topicID)
	})
}

// TopicConversation is the conversation topicID of userID belongs to.
func (s *Store) TopicConversation(ctx context.Context, userID, topicID int64) (sessionID int64, err error) {
	err = s.db.QueryRowContext(ctx,
		`SELECT session_id FROM chat_topics WHERE id = ? AND user_id = ?`, topicID, userID).Scan(&sessionID)
	if errors.Is(err, sql.ErrNoRows) {
		return 0, ErrTopicNotFound
	}
	if err != nil {
		return 0, fmt.Errorf("get chat topic: %w", err)
	}
	return sessionID, nil
}

// TopicMessages is the page of one topic's messages before beforeID (0 for the
// newest), oldest first.
func (s *Store) TopicMessages(ctx context.Context, userID, topicID, beforeID int64, limit int) (MessagePage, error) {
	sessionID, err := s.TopicConversation(ctx, userID, topicID)
	if err != nil {
		return MessagePage{}, err
	}
	limit = messagePageLimit(limit)
	rows, err := s.db.QueryContext(ctx,
		`SELECT `+messageColumns+` FROM chat_messages
		 WHERE topic_id = ? AND (? = 0 OR id < ?) ORDER BY id DESC LIMIT ?`, topicID, beforeID, beforeID, limit+1)
	newestFirst, err := scanMessages(rows, err)
	if err != nil {
		return MessagePage{}, err
	}
	page := pageOf(newestFirst, limit)
	return page, loadAttachments(ctx, s.db, sessionID, page.Messages)
}

// QueueInvestigation asks for a topic to be looked into before it starts.
func (s *Store) QueueInvestigation(ctx context.Context, userID, topicID int64, question string, now int64) (Topic, error) {
	res, err := s.db.ExecContext(ctx,
		`UPDATE chat_topics SET investigation_state = 'queued', investigation_run = investigation_run + 1, investigation_question = ?, investigation_result = '',
		        investigation_at = ?, rev = rev + 1, updated_at = unixepoch()
		 WHERE id = ? AND user_id = ? AND state <> 'done'
		   AND (investigation_state IN ('', 'done', 'failed')
		        OR (investigation_state = 'running' AND investigation_at < ?))`,
		strings.TrimSpace(question), now, topicID, userID, now-investigationStale)
	if err != nil {
		return Topic{}, fmt.Errorf("queue chat topic investigation: %w", err)
	}
	t, tErr := s.Topic(ctx, userID, topicID)
	if tErr != nil {
		return Topic{}, tErr
	}
	if n, _ := res.RowsAffected(); n == 0 {
		if t.State == TopicDone {
			return Topic{}, ErrTopicState
		}
		return Topic{}, ErrInvestigationActive
	}
	return t, nil
}

// takeInvestigation claims the oldest queued investigation and the run it is,
// or returns zeros.
func (s *Store) takeInvestigation(ctx context.Context, userID, now int64) (topicID, run int64, err error) {
	err = s.db.QueryRowContext(ctx,
		`UPDATE chat_topics SET investigation_state = 'running', investigation_at = ?, rev = rev + 1
		 WHERE id = (SELECT id FROM chat_topics WHERE user_id = ? AND investigation_state = 'queued' ORDER BY investigation_at, id LIMIT 1)
		   AND investigation_state = 'queued'
		 RETURNING id, investigation_run`, now, userID).Scan(&topicID, &run)
	if errors.Is(err, sql.ErrNoRows) {
		return 0, 0, nil
	}
	if err != nil {
		return 0, 0, fmt.Errorf("take chat topic investigation: %w", err)
	}
	return topicID, run, nil
}

func (s *Store) investigationQueued(ctx context.Context, userID int64) (bool, error) {
	var n int
	if err := s.db.QueryRowContext(ctx,
		`SELECT COUNT(*) FROM chat_topics WHERE user_id = ? AND investigation_state = 'queued'`, userID).Scan(&n); err != nil {
		return false, fmt.Errorf("count queued chat topic investigations: %w", err)
	}
	return n > 0, nil
}

// settleInvestigation records what run came to and reports whether it counted.
// Only the run asked for last counts, and only until it is done: an older run's
// result and a repeated one change nothing. A failure is not final, because it
// may only mean this server lost sight of the run: the same run may still
// report that it is working or finished.
func (s *Store) settleInvestigation(ctx context.Context, userID, topicID, run int64, state, result string, now int64) (bool, error) {
	res, err := s.db.ExecContext(ctx,
		`UPDATE chat_topics SET investigation_state = ?, investigation_result = ?, investigation_at = ?,
		        rev = rev + 1, updated_at = unixepoch()
		 WHERE id = ? AND user_id = ? AND investigation_run = ?
		   AND (investigation_state = 'running' OR (investigation_state = 'failed' AND ? <> 'failed'))`,
		state, result, now, topicID, userID, run, state)
	if err != nil {
		return false, fmt.Errorf("settle chat topic investigation: %w", err)
	}
	n, err := res.RowsAffected()
	return n > 0, err
}

// expireInvestigations fails the user's runs that have said nothing for
// investigationStale, so none shows as running for good.
func (s *Store) expireInvestigations(ctx context.Context, userID, now int64, result string) error {
	if _, err := s.db.ExecContext(ctx,
		`UPDATE chat_topics SET investigation_state = 'failed', investigation_result = ?, investigation_at = ?,
		        rev = rev + 1, updated_at = unixepoch()
		 WHERE user_id = ? AND investigation_state = 'running' AND investigation_at < ?`,
		result, now, userID, now-investigationStale); err != nil {
		return fmt.Errorf("expire chat topic investigations: %w", err)
	}
	return nil
}

func (s *Store) markTopicDelivered(ctx context.Context, topicID int64, notes []int64, sessionID string) error {
	return s.inTx(ctx, func(tx *sql.Tx) error {
		for _, id := range notes {
			if _, err := tx.ExecContext(ctx,
				`UPDATE chat_topic_notes SET delivered = 1 WHERE id = ? AND topic_id = ?`, id, topicID); err != nil {
				return fmt.Errorf("mark chat topic note delivered: %w", err)
			}
		}
		// Only what the session in use was told: a message settled late may have
		// gone to the one before it.
		if _, err := tx.ExecContext(ctx,
			`UPDATE chat_topics SET needs_context = 0, told_session = ? WHERE id = ?
			   AND EXISTS (SELECT 1 FROM chat_sessions c WHERE c.id = chat_topics.session_id AND c.platform_session_id = ?)`,
			sessionID, topicID, sessionID); err != nil {
			return fmt.Errorf("mark chat topic context delivered: %w", err)
		}
		return touchTopic(ctx, tx, topicID)
	})
}

// applyTopicReport stores what the session said about a topic beside its
// reply. It can suggest wrapping up; it cannot move the topic.
func (s *Store) applyTopicReport(ctx context.Context, userID, topicID, messageID int64, r topicReport) error {
	return s.inTx(ctx, func(tx *sql.Tx) error {
		if _, err := topicState(ctx, tx, userID, topicID); err != nil {
			return err
		}
		if r.Summary != nil {
			if _, err := tx.ExecContext(ctx,
				`UPDATE chat_topics SET summary_agreed = ?, summary_result = ?, summary_open = ?, summary_next = ?,
				        summary_message_id = ? WHERE id = ? AND summary_message_id <= ?`,
				clip(r.Summary.Agreed), clip(r.Summary.Result), clip(r.Summary.Open), clip(r.Summary.Next),
				messageID, topicID, messageID); err != nil {
				return fmt.Errorf("save chat topic summary: %w", err)
			}
		}
		if title := topicTitle(r.Title); title != "" {
			if _, err := tx.ExecContext(ctx,
				`UPDATE chat_topics SET title = ?, title_source = 'ai' WHERE id = ? AND title_source = 'auto'`,
				title, topicID); err != nil {
				return fmt.Errorf("save chat topic title: %w", err)
			}
		}
		proposal := ""
		if r.WrapUp {
			proposal = "wrap_up"
		}
		if _, err := tx.ExecContext(ctx,
			`UPDATE chat_topics SET proposal = ? WHERE id = ? AND state = 'active'`, proposal, topicID); err != nil {
			return fmt.Errorf("save chat topic proposal: %w", err)
		}
		return touchTopic(ctx, tx, topicID)
	})
}

const maxSummaryRunes = 2000

func clip(s string) string {
	s = strings.TrimSpace(s)
	if r := []rune(s); len(r) > maxSummaryRunes {
		return string(r[:maxSummaryRunes]) + "…"
	}
	return s
}

// turnOrigin is which topic a turn belongs to, settled when its message was
// sent. ok is false for a turn no message of this server started.
type turnOrigin struct {
	topicID int64
	kind    string
	// run is which investigation of the topic it is, for that kind only.
	run int64
	// ticket is the receipt of the turn, when the platform gave one.
	ticket string
	ok     bool
	// undecided is a turn that may answer a send whose receipt is not known.
	// held is what its reply said, kept until it is.
	undecided bool
	held      string
}

type taskLink struct{ topicID, run int64 }

// topicOfTask is the one topic of the user's that taskID is linked to. A task
// linked to none, or to several, answers no topic.
func (s *Store) topicOfTask(ctx context.Context, userID int64, taskID string) (taskLink, error) {
	var out taskLink
	var n int
	if err := s.db.QueryRowContext(ctx,
		`SELECT COUNT(*), COALESCE(MAX(k.topic_id), 0), COALESCE(MAX(k.run), 0)
		 FROM chat_topic_tasks k JOIN chat_topics t ON t.id = k.topic_id
		 WHERE t.user_id = ? AND k.task_id = ?`, userID, taskID).Scan(&n, &out.topicID, &out.run); err != nil {
		return taskLink{}, fmt.Errorf("find chat topic of task: %w", err)
	}
	if n != 1 {
		return taskLink{}, nil
	}
	return out, nil
}

// interruptedOrigin is where the stored first part of the turn numbered seq
// went, for a turn that is being picked up again.
func (s *Store) interruptedOrigin(ctx context.Context, sessionID int64, seq string) (turnOrigin, error) {
	var out turnOrigin
	err := s.db.QueryRowContext(ctx,
		`SELECT COALESCE(topic_id, 0), topic_kind, topic_run FROM chat_messages
		 WHERE id = (SELECT MAX(id) FROM chat_messages WHERE session_id = ? AND role = 'assistant')
		   AND interrupted = 1 AND CAST(platform_seq AS TEXT) = ? AND topic_id IS NOT NULL`,
		sessionID, seq).Scan(&out.topicID, &out.kind, &out.run)
	if errors.Is(err, sql.ErrNoRows) {
		return turnOrigin{}, nil
	}
	if err != nil {
		return turnOrigin{}, fmt.Errorf("get chat resumed turn origin: %w", err)
	}
	out.ok = true
	return out, nil
}

// turnOriginBySeq finds the message that became the turn numbered seq: the
// newest one whose receipt carries that number and whose turn has no reply yet,
// save the part of one being picked up again. A pod restart starts the numbers
// over, so a number already answered does not count, nor does one that a later
// message's receipt, from another run, went back behind.
func (s *Store) turnOriginBySeq(ctx context.Context, sessionID int64, seq int) (turnOrigin, error) {
	var out turnOrigin
	var topic sql.NullInt64
	err := s.db.QueryRowContext(ctx,
		`SELECT m.topic_id, m.topic_kind, m.topic_run, m.platform_ticket FROM chat_messages m
		 WHERE m.id = (SELECT MAX(id) FROM chat_messages
		               WHERE session_id = ? AND role = 'user' AND platform_ticket <> '' AND platform_seq = ?)
		   AND NOT EXISTS (SELECT 1 FROM chat_messages l WHERE l.session_id = m.session_id AND l.id > m.id
		                   AND l.role = 'user' AND l.platform_ticket <> '' AND l.platform_seq <= m.platform_seq
		                   AND rtrim(l.platform_ticket, '0123456789') <> rtrim(m.platform_ticket, '0123456789'))
		   AND NOT EXISTS (SELECT 1 FROM chat_messages r JOIN chat_sessions c ON c.id = r.session_id
		                   WHERE r.session_id = m.session_id AND r.id > m.id
		                   AND r.role = 'assistant' AND r.platform_seq = m.platform_seq
		                   AND (r.interrupted = 0 OR c.transcript_delivered = 0))`,
		sessionID, seq).Scan(&topic, &out.kind, &out.run, &out.ticket)
	if errors.Is(err, sql.ErrNoRows) {
		return turnOrigin{}, nil
	}
	if err != nil {
		return turnOrigin{}, fmt.Errorf("get chat turn origin: %w", err)
	}
	out.topicID, out.ok = topic.Int64, true
	return out, nil
}
