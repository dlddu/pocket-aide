// Package commitstatus keeps the commit statuses external callers ask to write, until the owner approves one and it is written to GitHub (PRD-12 AC18–AC21).
package commitstatus

import (
	"context"
	"crypto/rand"
	"database/sql"
	"encoding/hex"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/dlddu/pocket-aide/backend/internal/approvals"
)

type Status string

const (
	StatusPending  Status = "PENDING"
	StatusApproved Status = "APPROVED"
	StatusRejected Status = "REJECTED"
)

var (
	ErrNotFound   = errors.New("not found")
	ErrNotPending = errors.New("request is not pending")
)

// Request is one commit status an external caller asked to write, and the owner's decision on it.
type Request struct {
	ID             string `json:"id"`
	Status         Status `json:"status"`
	Owner          string `json:"owner"`
	Repo           string `json:"repo"`
	SHA            string `json:"sha"`
	State          string `json:"state"`
	Context        string `json:"context"`
	Description    string `json:"description"`
	TargetURL      string `json:"target_url"`
	Requester      string `json:"requester"`
	Reason         string `json:"reason"`
	SessionID      string `json:"session_id"`
	SessionName    string `json:"session_name"`
	KeyName        string `json:"key_name"`
	KeyRevoked     bool   `json:"key_revoked"`
	GitHubStatusID *int64 `json:"github_status_id"`
	LastError      string `json:"last_error"`
	CreatedAt      int64  `json:"created_at"`
	ProcessedAt    *int64 `json:"processed_at"`
}

// NewRequest is what a caller files; every field a status write needs is here.
type NewRequest struct {
	Owner       string
	Repo        string
	SHA         string
	State       string
	Context     string
	Description string
	TargetURL   string
	Requester   string
	Reason      string
	SessionID   string
	SessionName string
}

// Store persists commit status requests per user.
type Store struct {
	db  *sql.DB
	now func() time.Time
}

// New wires a Store onto an open *sql.DB.
func New(db *sql.DB) *Store { return &Store{db: db, now: time.Now} }

// NewWithClock is New with an injectable clock.
func NewWithClock(db *sql.DB, now func() time.Time) *Store { return &Store{db: db, now: now} }

func randomID() (string, error) {
	b := make([]byte, 16)
	if _, err := rand.Read(b); err != nil {
		return "", fmt.Errorf("read random: %w", err)
	}
	return hex.EncodeToString(b), nil
}

const requestColumns = `r.id, k.name, k.revoked_at, r.owner, r.repo, r.sha, r.state, r.context, r.description, r.target_url, r.requester, r.reason, r.session_id, r.session_name, r.status, r.github_status_id, r.last_error, r.created_at, r.processed_at`

func scanRequest(sc interface{ Scan(...any) error }) (Request, error) {
	var (
		r         Request
		revokedAt *int64
	)
	if err := sc.Scan(&r.ID, &r.KeyName, &revokedAt, &r.Owner, &r.Repo, &r.SHA, &r.State, &r.Context,
		&r.Description, &r.TargetURL, &r.Requester, &r.Reason, &r.SessionID, &r.SessionName, &r.Status, &r.GitHubStatusID,
		&r.LastError, &r.CreatedAt, &r.ProcessedAt); err != nil {
		return Request{}, err
	}
	r.KeyRevoked = revokedAt != nil
	return r, nil
}

// Create stores a pending request for the user who registered the caller.
func (s *Store) Create(ctx context.Context, caller approvals.Caller, in NewRequest) (Request, error) {
	id, err := randomID()
	if err != nil {
		return Request{}, err
	}
	if _, err := s.db.ExecContext(ctx,
		`INSERT INTO commit_status_requests (id, user_id, caller_key_id, owner, repo, sha, state, context, description, target_url, requester, reason, session_id, session_name, created_at) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		id, caller.UserID, caller.KeyID, in.Owner, in.Repo, strings.ToLower(in.SHA), in.State, in.Context, in.Description, in.TargetURL,
		in.Requester, in.Reason, in.SessionID, in.SessionName, s.now().Unix()); err != nil {
		return Request{}, fmt.Errorf("insert commit status request: %w", err)
	}
	return s.Get(ctx, caller.UserID, id)
}

// CreateForTarget stores a pending request unless the user already has one
// pending for the same commit and context, and says which of the two happened.
//
// The check and the insert are one statement on purpose. Two taps of the same
// button — or a tap and a retry of one whose answer never arrived — reach here
// concurrently, and a read followed by an insert would let both through and ask
// the owner to approve the same commit twice. SQLite serialises writers, so the
// `WHERE NOT EXISTS` is evaluated against the same state the insert lands on.
//
// The row it selects from is the caller's own key, which does two things with
// one read: it is a row the engine finds by primary key rather than a constant
// the planner has to scan, and a caller whose key is not this user's inserts
// nothing. The values are still the parameters — the key row is read for its
// existence, not for its columns.
//
// Pending is the only state that blocks: a request the owner rejected is a
// decision about that commit and not a reason to refuse asking again, and an
// approved one is reported by the commit's own status rather than by this row.
func (s *Store) CreateForTarget(ctx context.Context, caller approvals.Caller, in NewRequest) (Request, bool, error) {
	id, err := randomID()
	if err != nil {
		return Request{}, false, err
	}
	sha := strings.ToLower(in.SHA)
	res, err := s.db.ExecContext(ctx,
		`INSERT INTO commit_status_requests (id, user_id, caller_key_id, owner, repo, sha, state, context, description, target_url, requester, reason, session_id, session_name, created_at)
		 SELECT ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?
		 FROM approval_caller_keys k
		 WHERE k.id = ? AND k.user_id = ?
		   AND NOT EXISTS (SELECT 1 FROM commit_status_requests WHERE user_id = ? AND status = 'PENDING' AND owner = ? AND repo = ? AND sha = ? AND context = ?)`,
		id, caller.UserID, caller.KeyID, in.Owner, in.Repo, sha, in.State, in.Context, in.Description, in.TargetURL,
		in.Requester, in.Reason, in.SessionID, in.SessionName, s.now().Unix(),
		caller.KeyID, caller.UserID,
		caller.UserID, in.Owner, in.Repo, sha, in.Context)
	if err != nil {
		return Request{}, false, fmt.Errorf("insert commit status request for target: %w", err)
	}
	inserted, err := res.RowsAffected()
	if err != nil {
		return Request{}, false, fmt.Errorf("insert commit status request for target: %w", err)
	}
	if inserted > 0 {
		created, err := s.Get(ctx, caller.UserID, id)
		return created, false, err
	}
	held, err := s.PendingForTarget(ctx, caller.UserID, in.Owner, in.Repo, sha, in.Context)
	if err != nil {
		return Request{}, false, err
	}
	return held, true, nil
}

// PendingForTarget is the user's undecided request for one commit and context.
//
// It is keyed by the full sha because a request belongs to the commit it names:
// a push that moves the head leaves this one behind rather than carrying it
// forward, and the caller shows it as the earlier commit's rather than as this
// head's.
func (s *Store) PendingForTarget(ctx context.Context, userID int64, owner, repo, sha, context string) (Request, error) {
	r, err := scanRequest(s.db.QueryRowContext(ctx,
		`SELECT `+requestColumns+` FROM commit_status_requests r JOIN approval_caller_keys k ON k.id = r.caller_key_id
		 WHERE r.user_id = ? AND r.status = 'PENDING' AND r.owner = ? AND r.repo = ? AND r.sha = ? AND r.context = ?
		 ORDER BY r.created_at DESC, r.id DESC LIMIT 1`,
		userID, owner, repo, strings.ToLower(sha), context))
	if errors.Is(err, sql.ErrNoRows) {
		return Request{}, ErrNotFound
	}
	if err != nil {
		return Request{}, fmt.Errorf("select pending commit status request: %w", err)
	}
	return r, nil
}

// PendingForRepository is every undecided request the user has on one
// repository, newest first — whatever commit each names. The caller tells this
// head's apart from an earlier commit's by the sha on the row.
func (s *Store) PendingForRepository(ctx context.Context, userID int64, owner, repo string) ([]Request, error) {
	rows, err := s.db.QueryContext(ctx,
		`SELECT `+requestColumns+` FROM commit_status_requests r JOIN approval_caller_keys k ON k.id = r.caller_key_id
		 WHERE r.user_id = ? AND r.status = 'PENDING' AND r.owner = ? AND r.repo = ?
		 ORDER BY r.created_at DESC, r.id DESC`,
		userID, owner, repo)
	return collect(rows, err)
}

// ForTarget is every request the user has on one commit and context, decided ones included, newest first.
func (s *Store) ForTarget(ctx context.Context, userID int64, owner, repo, sha, context string) ([]Request, error) {
	rows, err := s.db.QueryContext(ctx,
		`SELECT `+requestColumns+` FROM commit_status_requests r JOIN approval_caller_keys k ON k.id = r.caller_key_id
		 WHERE r.user_id = ? AND r.status IN ('PENDING', 'APPROVED', 'REJECTED') AND r.owner = ? AND r.repo = ? AND r.sha = ? AND r.context = ?
		 ORDER BY r.created_at DESC, r.id DESC`,
		userID, owner, repo, strings.ToLower(sha), context)
	return collect(rows, err)
}

// Get returns one of the user's requests.
func (s *Store) Get(ctx context.Context, userID int64, id string) (Request, error) {
	r, err := scanRequest(s.db.QueryRowContext(ctx,
		`SELECT `+requestColumns+` FROM commit_status_requests r JOIN approval_caller_keys k ON k.id = r.caller_key_id WHERE r.id = ? AND r.user_id = ?`,
		id, userID))
	if errors.Is(err, sql.ErrNoRows) {
		return Request{}, ErrNotFound
	}
	if err != nil {
		return Request{}, fmt.Errorf("select commit status request: %w", err)
	}
	return r, nil
}

// ListPending returns the user's undecided requests, newest first.
func (s *Store) ListPending(ctx context.Context, userID int64) ([]Request, error) {
	rows, err := s.db.QueryContext(ctx,
		`SELECT `+requestColumns+` FROM commit_status_requests r JOIN approval_caller_keys k ON k.id = r.caller_key_id WHERE r.user_id = ? AND r.status = 'PENDING' ORDER BY r.created_at DESC, r.id DESC`,
		userID)
	return collect(rows, err)
}

// ListHistory returns the user's most recently decided requests, newest decision first.
func (s *Store) ListHistory(ctx context.Context, userID int64, limit int) ([]Request, error) {
	rows, err := s.db.QueryContext(ctx,
		`SELECT `+requestColumns+` FROM commit_status_requests r JOIN approval_caller_keys k ON k.id = r.caller_key_id WHERE r.user_id = ? AND r.status IN ('APPROVED', 'REJECTED') ORDER BY r.processed_at DESC, r.id DESC LIMIT ?`,
		userID, limit)
	return collect(rows, err)
}

func collect(rows *sql.Rows, err error) ([]Request, error) {
	if err != nil {
		return nil, fmt.Errorf("list commit status requests: %w", err)
	}
	defer func() { _ = rows.Close() }()
	out := []Request{}
	for rows.Next() {
		r, err := scanRequest(rows)
		if err != nil {
			return nil, fmt.Errorf("scan commit status request: %w", err)
		}
		out = append(out, r)
	}
	return out, rows.Err()
}

func (s *Store) markApproved(ctx context.Context, userID int64, id string, githubStatusID int64) error {
	res, err := s.db.ExecContext(ctx,
		`UPDATE commit_status_requests SET status = 'APPROVED', github_status_id = ?, last_error = '', processed_at = ? WHERE id = ? AND user_id = ? AND status = 'PENDING'`,
		githubStatusID, s.now().Unix(), id, userID)
	return expectOne(res, err, "approve commit status request")
}

func (s *Store) markRejected(ctx context.Context, userID int64, id string) error {
	res, err := s.db.ExecContext(ctx,
		`UPDATE commit_status_requests SET status = 'REJECTED', processed_at = ? WHERE id = ? AND user_id = ? AND status = 'PENDING'`,
		s.now().Unix(), id, userID)
	return expectOne(res, err, "reject commit status request")
}

func (s *Store) setLastError(ctx context.Context, userID int64, id, msg string) error {
	if _, err := s.db.ExecContext(ctx,
		`UPDATE commit_status_requests SET last_error = ? WHERE id = ? AND user_id = ? AND status = 'PENDING'`,
		msg, id, userID); err != nil {
		return fmt.Errorf("record commit status write error: %w", err)
	}
	return nil
}

func expectOne(res sql.Result, err error, what string) error {
	if err != nil {
		return fmt.Errorf("%s: %w", what, err)
	}
	n, err := res.RowsAffected()
	if err != nil {
		return fmt.Errorf("%s: %w", what, err)
	}
	if n == 0 {
		return ErrNotPending
	}
	return nil
}
