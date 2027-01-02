package chat

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"os"
	"time"
)

// OriginalState is whether a sent file can still be read back.
type OriginalState string

const (
	// OriginalAvailable is a file whose transfer copy is still inside
	// AttachmentRetention.
	OriginalAvailable OriginalState = "available"
	// OriginalExpired is a file sent longer ago than AttachmentRetention.
	OriginalExpired OriginalState = "expired"
	// OriginalGone is a file with no copy although the message is younger than
	// AttachmentRetention: removed early, or uploaded long before it was sent.
	OriginalGone OriginalState = "gone"
)

var (
	// ErrOriginalExpired is a sent file past AttachmentRetention.
	ErrOriginalExpired = errors.New("the attachment's original has expired")
	// ErrOriginalGone is a sent file whose copy is missing before its time.
	ErrOriginalGone = errors.New("the attachment's original is no longer stored")
)

// MarkOriginals fills in, on every attachment of msgs, whether its original can
// be read back right now.
//
// A sent file is tied to its copy by digest inside one user's one conversation
// rather than by the copy's id: equal digests are equal bytes, so the match
// cannot hand back a different file, and messages recorded before this existed
// are covered without a backfill.
func (a *Attachments) MarkOriginals(ctx context.Context, userID, sessionID int64, msgs []Message) error {
	carries := false
	for _, m := range msgs {
		carries = carries || len(m.Attachments) > 0
	}
	if a == nil || !carries {
		return nil
	}
	rows, err := a.db.QueryContext(ctx,
		`SELECT sha256, created_at FROM chat_attachments
		 WHERE user_id = ? AND session_id = ? AND created_at >= ? ORDER BY created_at`,
		userID, sessionID, a.oldestKept())
	if err != nil {
		return fmt.Errorf("list chat attachment originals: %w", err)
	}
	defer func() { _ = rows.Close() }()
	uploaded := map[string]int64{}
	for rows.Next() {
		var digest string
		var at int64
		if err := rows.Scan(&digest, &at); err != nil {
			return fmt.Errorf("scan chat attachment original: %w", err)
		}
		uploaded[digest] = at
	}
	if err := rows.Err(); err != nil {
		return fmt.Errorf("list chat attachment originals: %w", err)
	}
	for i := range msgs {
		for j := range msgs[i].Attachments {
			att := &msgs[i].Attachments[j]
			if at, ok := uploaded[att.SHA256]; ok {
				att.Original = OriginalAvailable
				att.OriginalUntil = at + int64(AttachmentRetention/time.Second)
				continue
			}
			att.Original, att.OriginalUntil = a.missingState(msgs[i].CreatedAt), 0
		}
	}
	return nil
}

// OpenOriginal opens the stored copy of a file that was sent at sentAt. The
// caller has already established that the message is this user's (SentAttachment
// on Store); the copy is looked up under the same user and conversation again,
// so a digest alone never reaches somebody else's file.
func (a *Attachments) OpenOriginal(ctx context.Context, userID, sessionID int64, att MessageAttachment, sentAt int64) (*os.File, error) {
	var id, kind string
	err := a.db.QueryRowContext(ctx,
		`SELECT id, kind FROM chat_attachments
		 WHERE user_id = ? AND session_id = ? AND sha256 = ? AND created_at >= ?
		 ORDER BY created_at DESC LIMIT 1`,
		userID, sessionID, att.SHA256, a.oldestKept()).Scan(&id, &kind)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, a.missingError(sentAt)
	}
	if err != nil {
		return nil, fmt.Errorf("get chat attachment original: %w", err)
	}
	f, err := os.Open(a.pathFor(id, AttachmentKind(kind)))
	if errors.Is(err, os.ErrNotExist) {
		return nil, a.missingError(sentAt)
	}
	if err != nil {
		return nil, fmt.Errorf("open chat attachment original: %w", err)
	}
	info, err := f.Stat()
	if err != nil {
		_ = f.Close()
		return nil, fmt.Errorf("stat chat attachment original: %w", err)
	}
	if info.Size() != att.Bytes {
		_ = f.Close()
		return nil, fmt.Errorf("chat attachment original is %d bytes, recorded as %d", info.Size(), att.Bytes)
	}
	return f, nil
}

// oldestKept is the same boundary Prune deletes below, so a copy the sweep has
// not reached yet is already refused.
func (a *Attachments) oldestKept() int64 { return a.now().Add(-AttachmentRetention).Unix() }

func (a *Attachments) missingState(sentAt int64) OriginalState {
	if sentAt < a.oldestKept() {
		return OriginalExpired
	}
	return OriginalGone
}

func (a *Attachments) missingError(sentAt int64) error {
	if a.missingState(sentAt) == OriginalExpired {
		return ErrOriginalExpired
	}
	return ErrOriginalGone
}
