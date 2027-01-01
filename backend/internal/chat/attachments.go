// Photos a chat message carries (PRD-AI채팅 AC1), on their way to the session
// that answers it.
//
// The platform's half of this is session-platform AC-J5: a photo is uploaded to
// the session's own pod, which answers with the SHA-256 of what it stored, and
// a later write names that digest to show the model the photo as a `localImage`
// input item. This file is the half before that — taking the bytes from the
// app, checking them, and holding them until the write goes out.
//
// Why the backend checks as well as the platform: the platform refuses a
// message whose photos it cannot show, but it answers to one chat *tenant* for
// every user (`pocket-aide-chat` service account, codex.go), so it cannot tell
// one person's photo from another's. The pairing of user, conversation and
// receiving session is this package's to enforce, and `Resolve` is where that
// happens — every lookup is scoped by user_id and session_id, so an id from
// somebody else's conversation simply does not exist.
//
// The copy here is a transfer copy, not a library: `AttachmentRetention` bounds
// how long it may stay, and `Prune` is what enforces it.
package chat

import (
	"bytes"
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"time"
	"unicode/utf8"
)

const (
	// MaxAttachmentBytes is one photo's ceiling, matching the platform's
	// per-file limit (session-platform AC-J5). Exactly this many bytes is
	// accepted; one more is refused.
	MaxAttachmentBytes = 10 * 1024 * 1024 // 10,485,760
	// MaxMessageAttachmentBytes is the ceiling on one message's photos
	// together, matching the platform's per-message limit.
	MaxMessageAttachmentBytes = 20 * 1024 * 1024 // 20,971,520
	// MaxAttachmentsPerMessage matches the platform's cap on how many one
	// message may name.
	MaxAttachmentsPerMessage = 20
	// AttachmentRetention is how long a transfer copy may stay here. The
	// confirmed design puts the ceiling at 24 hours; a copy is deleted at the
	// first sweep after that, and the sweep runs on every upload and on the
	// chat poll, so nothing waits for a scheduler that may not be running.
	AttachmentRetention = 24 * time.Hour
	// attachmentsDirName sits beside the database on the data volume. The
	// container's root filesystem is read-only, so this is the only place the
	// process may write (k8s/deployment.yaml).
	attachmentsDirName = "chat-attachments"
)

var (
	// ErrAttachmentUnsupported is a file whose bytes are neither a supported
	// photo nor a readable document. It is refused here rather than uploaded and
	// then refused by the platform — and the platform refuses the same things,
	// so the two cannot drift into accepting different files.
	ErrAttachmentUnsupported = errors.New("attachment is not a supported photo (JPEG, PNG) or document (PDF, UTF-8 text)")
	// ErrAttachmentTooLarge is one file over MaxAttachmentBytes.
	ErrAttachmentTooLarge = errors.New("attachment is too large")
	// ErrAttachmentEmpty is a request with no bytes.
	ErrAttachmentEmpty = errors.New("attachment is empty")
	// ErrAttachmentNotFound is an id this user does not have in this
	// conversation — including one that belongs to another user or another
	// conversation, which is the same answer on purpose: the caller learns
	// nothing about what exists elsewhere.
	ErrAttachmentNotFound = errors.New("attachment not found in this conversation")
	// ErrAttachmentsTooMany is a message naming more photos than one may carry.
	ErrAttachmentsTooMany = errors.New("message carries too many attachments")
	// ErrAttachmentsTooLarge is a message whose photos exceed the per-message
	// total.
	ErrAttachmentsTooLarge = errors.New("message attachments are too large together")
)

// AttachmentKind is a supported attachment format, read out of the bytes rather
// than a declared type or a file name — the app may be wrong about both, and a
// renamed HEIC is the common case.
//
// A photo and a document both reach the session, but differently: the platform
// shows the model a photo as an image and a document as the text it extracted
// from it (session-platform AC-J5). This side does not care which — it checks,
// stores and uploads either — but the kind is what the composer shows and what
// the per-format rules below key on.
type AttachmentKind string

const (
	AttachmentJPEG AttachmentKind = "jpeg"
	AttachmentPNG  AttachmentKind = "png"
	// AttachmentPDF and AttachmentText are the document kinds. `text` is any
	// file whose bytes already are its content — .txt, .md, .csv, .json, a log,
	// source — because for those there is nothing to extract.
	AttachmentPDF  AttachmentKind = "pdf"
	AttachmentText AttachmentKind = "text"
)

// IsPhoto reports whether this kind reaches the model as an image.
func (k AttachmentKind) IsPhoto() bool { return k == AttachmentJPEG || k == AttachmentPNG }

var (
	jpegMagic = []byte{0xFF, 0xD8, 0xFF}
	pngMagic  = []byte{0x89, 'P', 'N', 'G', 0x0D, 0x0A, 0x1A, 0x0A}
	pdfMagic  = []byte("%PDF-")
)

// SniffAttachmentKind reads the format from the bytes. HEIC, HEIF, GIF, WebP,
// zip and every other binary answer the same way — unsupported — because this
// build converts nothing: a silent transcode would change the bytes the session
// receives, and the whole point is that it receives the file.
//
// `full` is the whole file, needed because two of the four kinds cannot be told
// from a signature: text has none, and deciding it means checking that all of
// the bytes are text. A caller that only has the head passes it for both; the
// photo and PDF cases are decided from the head alone either way.
func SniffAttachmentKind(head []byte, full []byte) (AttachmentKind, bool) {
	switch {
	case bytes.HasPrefix(head, jpegMagic):
		return AttachmentJPEG, true
	case bytes.HasPrefix(head, pngMagic):
		return AttachmentPNG, true
	case bytes.HasPrefix(head, pdfMagic):
		return AttachmentPDF, true
	case looksLikeText(full):
		return AttachmentText, true
	default:
		return "", false
	}
}

// looksLikeText reports whether these bytes are text somebody wrote. A NUL is
// the giveaway for a binary — no text format carries one and every common
// binary does — and a run of other control characters is the second.
//
// The platform makes the same judgement on its own copy (AC-J5); this one is
// here so a file that could never become turn input is refused before it is
// uploaded rather than after.
func looksLikeText(b []byte) bool {
	if len(b) == 0 || bytes.IndexByte(b, 0) >= 0 || !utf8.Valid(b) {
		return false
	}
	for _, r := range string(b) {
		if r < 0x20 && r != '\t' && r != '\n' && r != '\r' {
			return false
		}
	}
	return true
}

// Attachment is one stored photo as the app sees it: enough to show a chip with
// a name and a size, and nothing of the content.
type Attachment struct {
	ID        string         `json:"id"`
	Filename  string         `json:"filename"`
	Kind      AttachmentKind `json:"kind"`
	Bytes     int64          `json:"bytes"`
	SHA256    string         `json:"sha256"`
	CreatedAt int64          `json:"created_at"`
}

// Attachments stores a conversation's photos on the data volume and keeps their
// rows in the database.
type Attachments struct {
	db  *sql.DB
	dir string
	now func() time.Time
}

// NewAttachments puts the files beside databasePath, which is on the one
// writable volume the deployment mounts.
func NewAttachments(db *sql.DB, databasePath string) *Attachments {
	return &Attachments{db: db, dir: filepath.Join(filepath.Dir(databasePath), attachmentsDirName), now: time.Now}
}

// WithClock is for tests that need to age a copy past the retention window.
func (a *Attachments) WithClock(now func() time.Time) *Attachments {
	a.now = now
	return a
}

// Dir is where the transfer copies live, for tests and for the sweep.
func (a *Attachments) Dir() string { return a.dir }

// Put validates one photo and stores it for sessionID's next message.
//
// The bytes are streamed to disk: holding twenty 10 MiB photos in memory to
// check them would be the same mistake as reading them through a BLOB column.
// The file is written under a temporary name and renamed once it is complete
// and within the ceiling, so a half-written or oversized upload never leaves a
// file a send could pick up.
func (a *Attachments) Put(ctx context.Context, userID, sessionID int64, filename string, r io.Reader) (Attachment, error) {
	if err := os.MkdirAll(a.dir, 0o700); err != nil {
		return Attachment{}, fmt.Errorf("prepare the attachment directory: %w", err)
	}
	// Every upload is a chance to drop what has aged out, so the ceiling holds
	// without depending on a separate scheduler (AttachmentRetention).
	_ = a.Prune(ctx)

	// One byte past the ceiling tells "exactly at the limit" from "over it".
	limited := io.LimitReader(r, MaxAttachmentBytes+1)
	head := make([]byte, len(pngMagic))
	read, err := io.ReadFull(limited, head)
	head = head[:read]
	switch {
	case read == 0:
		return Attachment{}, ErrAttachmentEmpty
	case err != nil && !errors.Is(err, io.ErrUnexpectedEOF) && !errors.Is(err, io.EOF):
		return Attachment{}, fmt.Errorf("read the attachment: %w", err)
	}
	// A photo and a PDF are decided by their signature; text is only decidable
	// from all of its bytes. So the classification that needs the whole file
	// happens after the copy below, and only the clearly-unsupported case is
	// caught here — a file that is none of the four and does not even start
	// like one still gets refused before anything is written.
	headKind, headKnown := SniffAttachmentKind(head, head)

	id, err := randomID()
	if err != nil {
		return Attachment{}, err
	}
	tmp, err := os.CreateTemp(a.dir, ".incoming-*")
	if err != nil {
		return Attachment{}, fmt.Errorf("create the attachment file: %w", err)
	}
	tmpName := tmp.Name()
	committed := false
	defer func() {
		if committed {
			return
		}
		_ = tmp.Close()
		_ = os.Remove(tmpName)
	}()
	if err := tmp.Chmod(0o600); err != nil {
		return Attachment{}, fmt.Errorf("set the attachment mode: %w", err)
	}
	digest := sha256.New()
	size, err := io.Copy(io.MultiWriter(tmp, digest), io.MultiReader(bytes.NewReader(head), limited))
	if err != nil {
		return Attachment{}, fmt.Errorf("write the attachment: %w", err)
	}
	if size > MaxAttachmentBytes {
		return Attachment{}, ErrAttachmentTooLarge
	}
	if err := tmp.Close(); err != nil {
		return Attachment{}, fmt.Errorf("write the attachment: %w", err)
	}

	kind := headKind
	if !headKnown || kind == AttachmentText {
		// Not settled by the signature: read the finished file back and decide
		// from all of it. Reading one completed file is bounded by the per-file
		// ceiling, where buffering every upload would have been twenty times
		// that.
		body, readErr := os.ReadFile(tmpName)
		if readErr != nil {
			return Attachment{}, fmt.Errorf("read the attachment: %w", readErr)
		}
		settled, ok := SniffAttachmentKind(body, body)
		if !ok {
			return Attachment{}, ErrAttachmentUnsupported
		}
		kind = settled
	}

	record := Attachment{
		ID:       id,
		Filename: safeFilename(filename, kind),
		Kind:     kind,
		Bytes:    size,
		SHA256:   hex.EncodeToString(digest.Sum(nil)),
	}
	// The conversation has to be this user's before anything is attached to it.
	// Checked here rather than folded into the insert so the refusal is its own
	// statement and reads as the ownership check it is.
	if _, err := a.ownedSession(ctx, userID, sessionID); err != nil {
		return Attachment{}, err
	}
	// The row goes in before the file is named, so a row never points at a file
	// that is not there; a file with no row is unreachable and the sweep drops it.
	if _, err := a.db.ExecContext(ctx,
		`INSERT INTO chat_attachments (id, user_id, session_id, filename, kind, bytes, sha256)
		 VALUES (?, ?, ?, ?, ?, ?, ?)`,
		record.ID, userID, sessionID, record.Filename, string(record.Kind), record.Bytes, record.SHA256); err != nil {
		return Attachment{}, fmt.Errorf("insert chat attachment: %w", err)
	}
	if err := os.Rename(tmpName, a.pathFor(record.ID, kind)); err != nil {
		_, _ = a.db.ExecContext(ctx, `DELETE FROM chat_attachments WHERE id = ?`, record.ID)
		return Attachment{}, fmt.Errorf("store the attachment: %w", err)
	}
	committed = true
	if err := a.db.QueryRowContext(ctx,
		`SELECT created_at FROM chat_attachments WHERE id = ?`, record.ID).Scan(&record.CreatedAt); err != nil {
		return Attachment{}, fmt.Errorf("reload chat attachment: %w", err)
	}
	return record, nil
}

// ownedSession reports that sessionID is userID's conversation, which is the
// precondition for attaching anything to it.
func (a *Attachments) ownedSession(ctx context.Context, userID, sessionID int64) (int64, error) {
	var id int64
	err := a.db.QueryRowContext(ctx,
		`SELECT id FROM chat_sessions WHERE id = ? AND user_id = ?`, sessionID, userID).Scan(&id)
	if errors.Is(err, sql.ErrNoRows) {
		return 0, ErrNotFound
	}
	if err != nil {
		return 0, fmt.Errorf("lookup chat session: %w", err)
	}
	return id, nil
}

// pathFor is the only place an id becomes a path. The id is hex this process
// minted, so nothing a caller sent reaches a path segment.
func (a *Attachments) pathFor(id string, kind AttachmentKind) string {
	return filepath.Join(a.dir, id+attachmentExt(kind))
}

// attachmentExt is the one place a kind becomes a file extension, so the stored
// name, the shown name and the sweep cannot disagree about it.
func attachmentExt(kind AttachmentKind) string {
	switch kind {
	case AttachmentJPEG:
		return ".jpg"
	case AttachmentPNG:
		return ".png"
	case AttachmentPDF:
		return ".pdf"
	default:
		return ".txt"
	}
}

// safeFilename keeps a name worth showing in the composer and nothing more: no
// separators, no control characters, bounded length, and an extension that
// matches what the bytes actually are rather than what the app claimed.
func safeFilename(name string, kind AttachmentKind) string {
	name = filepath.Base(strings.TrimSpace(name))
	cleaned := strings.Map(func(r rune) rune {
		if r < 0x20 || r == 0x7f || r == '/' || r == '\\' {
			return -1
		}
		return r
	}, name)
	cleaned = strings.TrimLeft(cleaned, ".")
	if r := []rune(cleaned); len(r) > 80 {
		cleaned = string(r[:80])
	}
	if cleaned == "" {
		cleaned = "photo"
	}
	// The extension is made to match what the bytes actually are, so a HEIC
	// renamed .jpg does not keep a name that lies about it. A text document
	// keeps whatever extension it came with — .md, .csv and .json are all text
	// and all worth showing as themselves.
	if kind == AttachmentText {
		if filepath.Ext(cleaned) == "" {
			cleaned += ".txt"
		}
		return cleaned
	}
	want := attachmentExt(kind)
	ext := strings.ToLower(filepath.Ext(cleaned))
	// `.jpeg` is the one spelling that is already right for its bytes, so it is
	// left alone rather than rewritten to `.jpg`.
	alreadyRight := ext == want || (kind == AttachmentJPEG && ext == ".jpeg")
	if !alreadyRight {
		cleaned = strings.TrimSuffix(cleaned, filepath.Ext(cleaned)) + want
	}
	return cleaned
}

// MissingAttachments is the ids of a message that are not to be found, which a
// draft kept past AttachmentRetention names. Nothing of it was sent.
type MissingAttachments []string

func (m MissingAttachments) Error() string {
	return ErrAttachmentNotFound.Error() + ": " + strings.Join(m, ", ")
}

func (m MissingAttachments) Unwrap() error { return ErrAttachmentNotFound }

// Resolve turns the ids a message names into the attachments to send, scoped to
// one user's one conversation and bounded by the per-message rules.
//
// Ids from another user or another conversation are not found, duplicates
// inside one message collapse to one photo, and the order the message named
// them in is kept so the session sees them in the order the person attached
// them.
func (a *Attachments) Resolve(ctx context.Context, userID, sessionID int64, ids []string) ([]Attachment, error) {
	if len(ids) == 0 {
		return nil, nil
	}
	if len(ids) > MaxAttachmentsPerMessage {
		return nil, ErrAttachmentsTooMany
	}
	out := make([]Attachment, 0, len(ids))
	var gone MissingAttachments
	seen := make(map[string]struct{}, len(ids))
	var total int64
	for _, id := range ids {
		id = strings.TrimSpace(id)
		if _, dup := seen[id]; dup {
			continue
		}
		seen[id] = struct{}{}
		var got Attachment
		var kind string
		err := a.db.QueryRowContext(ctx,
			`SELECT id, filename, kind, bytes, sha256, created_at FROM chat_attachments
			 WHERE id = ? AND user_id = ? AND session_id = ?`, id, userID, sessionID,
		).Scan(&got.ID, &got.Filename, &kind, &got.Bytes, &got.SHA256, &got.CreatedAt)
		if errors.Is(err, sql.ErrNoRows) {
			gone = append(gone, id)
			continue
		}
		if err != nil {
			return nil, fmt.Errorf("get chat attachment: %w", err)
		}
		got.Kind = AttachmentKind(kind)
		total += got.Bytes
		if total > MaxMessageAttachmentBytes {
			return nil, ErrAttachmentsTooLarge
		}
		out = append(out, got)
	}
	if len(gone) > 0 {
		return nil, gone
	}
	return out, nil
}

// Open streams one stored photo. The caller hands it to the platform without
// the bytes passing through a log or a response body here.
func (a *Attachments) Open(att Attachment) (*os.File, error) {
	f, err := os.Open(a.pathFor(att.ID, att.Kind))
	if err != nil {
		return nil, fmt.Errorf("%w: %s", ErrAttachmentNotFound, att.ID)
	}
	return f, nil
}

// Delete drops one attachment the person removed before sending. It is scoped
// the same way Resolve is, so one user cannot delete another's.
func (a *Attachments) Delete(ctx context.Context, userID, sessionID int64, id string) error {
	var kind string
	err := a.db.QueryRowContext(ctx,
		`SELECT kind FROM chat_attachments WHERE id = ? AND user_id = ? AND session_id = ?`,
		id, userID, sessionID).Scan(&kind)
	if errors.Is(err, sql.ErrNoRows) {
		return ErrAttachmentNotFound
	}
	if err != nil {
		return fmt.Errorf("get chat attachment: %w", err)
	}
	if _, err := a.db.ExecContext(ctx, `DELETE FROM chat_attachments WHERE id = ?`, id); err != nil {
		return fmt.Errorf("delete chat attachment: %w", err)
	}
	_ = os.Remove(a.pathFor(id, AttachmentKind(kind)))
	return nil
}

// Prune deletes every transfer copy past AttachmentRetention, row and file
// together, and any file with no row behind it.
//
// It runs on every upload and on the chat poll rather than on a timer: the
// deployment has no scheduler of its own, and a ceiling that depends on one
// would quietly stop holding if that scheduler died.
func (a *Attachments) Prune(ctx context.Context) error {
	cutoff := a.now().Add(-AttachmentRetention).Unix()
	// A file on a topic's note waits with the note: the ceiling starts to
	// count once the note has gone to the session.
	rows, err := a.db.QueryContext(ctx,
		`SELECT id, kind FROM chat_attachments WHERE created_at < ?
		   AND NOT EXISTS (SELECT 1 FROM chat_topic_note_attachments na
		                   JOIN chat_topic_notes n ON n.id = na.note_id
		                   WHERE na.attachment_id = chat_attachments.id AND n.delivered = 0)`, cutoff)
	if err != nil {
		return fmt.Errorf("list expired chat attachments: %w", err)
	}
	type doomed struct{ id, kind string }
	var expired []doomed
	for rows.Next() {
		var d doomed
		if err := rows.Scan(&d.id, &d.kind); err != nil {
			_ = rows.Close()
			return fmt.Errorf("scan expired chat attachment: %w", err)
		}
		expired = append(expired, d)
	}
	_ = rows.Close()
	if err := rows.Err(); err != nil {
		return err
	}
	for _, d := range expired {
		if _, err := a.db.ExecContext(ctx, `DELETE FROM chat_attachments WHERE id = ?`, d.id); err != nil {
			return fmt.Errorf("delete expired chat attachment: %w", err)
		}
		_ = os.Remove(a.pathFor(d.id, AttachmentKind(d.kind)))
	}
	return a.sweepOrphans(ctx)
}

// sweepOrphans removes files with no row: what a crash between the rename and
// a failed insert, or a row deleted by a cascade, can leave behind. Without it
// the 24-hour ceiling would hold for rows but not for bytes.
func (a *Attachments) sweepOrphans(ctx context.Context) error {
	entries, err := os.ReadDir(a.dir)
	if errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	if err != nil {
		return fmt.Errorf("read the attachment directory: %w", err)
	}
	for _, entry := range entries {
		if entry.IsDir() {
			continue
		}
		name := entry.Name()
		path := filepath.Join(a.dir, name)
		if strings.HasPrefix(name, ".incoming-") {
			// A temporary file older than the window is a crashed upload.
			if info, err := entry.Info(); err == nil && info.ModTime().Before(a.now().Add(-AttachmentRetention)) {
				_ = os.Remove(path)
			}
			continue
		}
		id := strings.TrimSuffix(name, filepath.Ext(name))
		var exists int
		err := a.db.QueryRowContext(ctx, `SELECT 1 FROM chat_attachments WHERE id = ?`, id).Scan(&exists)
		if errors.Is(err, sql.ErrNoRows) {
			_ = os.Remove(path)
		}
	}
	return nil
}

// attachmentIDs is how a queued message remembers its photos: the ids, as a
// JSON array, in the column beside the queued text. Ids rather than digests,
// because the upload to the platform is part of the dispatch that failed and
// has to happen again on the retry.
func attachmentIDs(list []Attachment) []string {
	if len(list) == 0 {
		return nil
	}
	out := make([]string, 0, len(list))
	for _, a := range list {
		out = append(out, a.ID)
	}
	return out
}

func encodeAttachmentIDs(ids []string) sql.NullString {
	if len(ids) == 0 {
		return sql.NullString{}
	}
	encoded, err := json.Marshal(ids)
	if err != nil {
		return sql.NullString{}
	}
	return sql.NullString{String: string(encoded), Valid: true}
}

func decodeAttachmentIDs(raw sql.NullString) []string {
	if !raw.Valid || raw.String == "" {
		return nil
	}
	var ids []string
	if json.Unmarshal([]byte(raw.String), &ids) != nil {
		return nil
	}
	return ids
}
