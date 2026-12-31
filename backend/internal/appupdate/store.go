// Package appupdate keeps the Android releases the app may install without the Play Store, the installations that report in, and the updates requested for them.
package appupdate

import (
	"context"
	"crypto/rand"
	"database/sql"
	"encoding/hex"
	"errors"
	"fmt"
	"strings"
	"time"
)

type State string

const (
	StateRequested    State = "REQUESTED"
	StateDownloading  State = "DOWNLOADING"
	StateAwaitingUser State = "AWAITING_USER"
	StateInstalled    State = "INSTALLED"
	StateFailed       State = "FAILED"
	StateCancelled    State = "CANCELLED"
	StateExpired      State = "EXPIRED"
)

const (
	SourceApp   = "app"
	SourceAgent = "agent"
)

// RequestTTL is how long a request may go without progress before it expires.
const RequestTTL = time.Hour

const recentRequests = 10

var (
	ErrNotFound      = errors.New("not found")
	ErrUnsupported   = errors.New("this installation cannot update itself")
	ErrNotNewer      = errors.New("the release is not newer than the installed version")
	ErrIncompatible  = errors.New("the release needs a newer Android version")
	ErrNotActive     = errors.New("the update request has already ended")
	ErrOtherUpdate   = errors.New("another version is already being installed on this device")
	ErrInvalidState  = errors.New("invalid state or reason")
	ErrReleaseExists = errors.New("this version is already published with different contents")
)

// Release is one published Android build.
type Release struct {
	VersionCode int64  `json:"version_code"`
	VersionName string `json:"version_name"`
	SHA256      string `json:"sha256"`
	Size        int64  `json:"size"`
	MinSDK      int64  `json:"min_sdk"`
	CommitSHA   string `json:"commit_sha"`
	RunID       string `json:"run_id"`
	PublishedAt int64  `json:"published_at"`
}

// Installation is one installed copy of the app, as that copy last described itself.
type Installation struct {
	ref            int64
	InstallationID string `json:"installation_id"`
	Name           string `json:"name"`
	VersionCode    int64  `json:"version_code"`
	VersionName    string `json:"version_name"`
	SDKInt         int64  `json:"sdk_int"`
	DirectUpdate   bool   `json:"direct_update"`
	ReportedAt     int64  `json:"reported_at"`
}

// Request is one update of one installation to one release.
type Request struct {
	ID             string `json:"id"`
	InstallationID string `json:"installation_id"`
	DeviceName     string `json:"device_name"`
	FromVersion    int64  `json:"from_version"`
	TargetVersion  int64  `json:"target_version"`
	CurrentVersion int64  `json:"current_version"`
	Source         string `json:"source"`
	Requester      string `json:"requester"`
	State          State  `json:"state"`
	Reason         string `json:"reason"`
	CreatedAt      int64  `json:"created_at"`
	UpdatedAt      int64  `json:"updated_at"`
}

var failureReasons = map[State]map[string]bool{
	StateDownloading:  {"": true},
	StateAwaitingUser: {"": true, "install_permission": true},
	StateCancelled:    {"user_declined": true},
	StateFailed: {
		"offline": true, "download_failed": true, "integrity_mismatch": true, "signature_mismatch": true,
		"wrong_package": true, "not_newer": true, "incompatible": true, "storage": true,
		"blocked": true, "conflict": true, "install_failed": true,
	},
}

// Store persists releases, installations and update requests.
type Store struct {
	db  *sql.DB
	now func() time.Time
}

// New wires a Store onto an open *sql.DB.
func New(db *sql.DB) *Store { return &Store{db: db, now: time.Now} }

// NewWithClock is New with an injectable clock.
func NewWithClock(db *sql.DB, now func() time.Time) *Store { return &Store{db: db, now: now} }

const releaseColumns = `version_code, version_name, sha256, size, min_sdk, commit_sha, run_id, published_at`

type scanner interface{ Scan(...any) error }

func scanRelease(sc scanner) (Release, error) {
	var r Release
	err := sc.Scan(&r.VersionCode, &r.VersionName, &r.SHA256, &r.Size, &r.MinSDK, &r.CommitSHA, &r.RunID, &r.PublishedAt)
	if errors.Is(err, sql.ErrNoRows) {
		return Release{}, ErrNotFound
	}
	return r, err
}

// AddRelease records a published build; publishing the same bytes again is a no-op.
func (s *Store) AddRelease(ctx context.Context, r Release) error {
	if _, err := s.db.ExecContext(ctx,
		`INSERT INTO app_releases (version_code, version_name, sha256, size, min_sdk, commit_sha, run_id, published_at) VALUES (?, ?, ?, ?, ?, ?, ?, ?) ON CONFLICT(version_code) DO NOTHING`,
		r.VersionCode, r.VersionName, r.SHA256, r.Size, r.MinSDK, r.CommitSHA, r.RunID, s.now().Unix()); err != nil {
		return fmt.Errorf("insert app release: %w", err)
	}
	stored, err := scanRelease(s.db.QueryRowContext(ctx,
		`SELECT `+releaseColumns+` FROM app_releases WHERE version_code = ?`, r.VersionCode))
	if err != nil {
		return fmt.Errorf("read app release: %w", err)
	}
	if stored.SHA256 != r.SHA256 {
		return ErrReleaseExists
	}
	return nil
}

// Release returns one installable release.
func (s *Store) Release(ctx context.Context, versionCode int64) (Release, error) {
	return scanRelease(s.db.QueryRowContext(ctx,
		`SELECT `+releaseColumns+` FROM app_releases WHERE version_code = ? AND available = 1`, versionCode))
}

// Latest returns the newest installable release, or nil when nothing is published.
func (s *Store) Latest(ctx context.Context) (*Release, error) {
	r, err := scanRelease(s.db.QueryRowContext(ctx,
		`SELECT `+releaseColumns+` FROM app_releases WHERE available = 1 ORDER BY version_code DESC LIMIT 1`))
	if errors.Is(err, ErrNotFound) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("latest app release: %w", err)
	}
	return &r, nil
}

// Retire takes every release but the newest keep out of circulation and returns their version codes.
func (s *Store) Retire(ctx context.Context, keep int) ([]int64, error) {
	rows, err := s.db.QueryContext(ctx,
		`SELECT version_code FROM app_releases WHERE available = 1 ORDER BY version_code DESC`)
	if err != nil {
		return nil, fmt.Errorf("list old app releases: %w", err)
	}
	defer func() { _ = rows.Close() }()
	var old []int64
	for rows.Next() {
		var v int64
		if err := rows.Scan(&v); err != nil {
			return nil, err
		}
		if keep > 0 {
			keep--
			continue
		}
		old = append(old, v)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	_ = rows.Close()
	for _, v := range old {
		if _, err := s.db.ExecContext(ctx, `UPDATE app_releases SET available = 0 WHERE version_code = ?`, v); err != nil {
			return nil, fmt.Errorf("retire app release: %w", err)
		}
	}
	return old, nil
}

const installationColumns = `id, installation_id, name, version_code, version_name, sdk_int, direct_update, reported_at`

func scanInstallation(sc scanner) (Installation, error) {
	var i Installation
	err := sc.Scan(&i.ref, &i.InstallationID, &i.Name, &i.VersionCode, &i.VersionName, &i.SDKInt, &i.DirectUpdate, &i.ReportedAt)
	if errors.Is(err, sql.ErrNoRows) {
		return Installation{}, ErrNotFound
	}
	return i, err
}

func (s *Store) installation(ctx context.Context, userID int64, id string) (Installation, error) {
	return scanInstallation(s.db.QueryRowContext(ctx,
		`SELECT `+installationColumns+` FROM app_installations WHERE user_id = ? AND installation_id = ?`, userID, id))
}

// Report stores what an installation says it is running and completes its update when that version has been reached.
func (s *Store) Report(ctx context.Context, userID int64, in Installation) error {
	now := s.now().Unix()
	if _, err := s.db.ExecContext(ctx,
		`INSERT INTO app_installations (user_id, installation_id, name, version_code, version_name, sdk_int, direct_update, reported_at) VALUES (?, ?, ?, ?, ?, ?, ?, ?)
		 ON CONFLICT(user_id, installation_id) DO UPDATE SET name = excluded.name, version_code = excluded.version_code, version_name = excluded.version_name,
		 sdk_int = excluded.sdk_int, direct_update = excluded.direct_update, reported_at = excluded.reported_at`,
		userID, in.InstallationID, in.Name, in.VersionCode, in.VersionName, in.SDKInt, in.DirectUpdate, now); err != nil {
		return fmt.Errorf("upsert app installation: %w", err)
	}
	stored, err := s.installation(ctx, userID, in.InstallationID)
	if err != nil {
		return err
	}
	if _, err := s.db.ExecContext(ctx,
		`UPDATE app_update_requests SET state = 'INSTALLED', reason = '', updated_at = ? WHERE installation_ref = ? AND target_version <= ? AND state IN ('REQUESTED', 'DOWNLOADING', 'AWAITING_USER')`,
		now, stored.ref, stored.VersionCode); err != nil {
		return fmt.Errorf("complete app update: %w", err)
	}
	return nil
}

// Installations lists the user's installations, most recently seen first.
func (s *Store) Installations(ctx context.Context, userID int64) ([]Installation, error) {
	rows, err := s.db.QueryContext(ctx,
		`SELECT `+installationColumns+` FROM app_installations WHERE user_id = ? ORDER BY reported_at DESC`, userID)
	if err != nil {
		return nil, fmt.Errorf("list app installations: %w", err)
	}
	defer func() { _ = rows.Close() }()
	out := make([]Installation, 0)
	for rows.Next() {
		i, err := scanInstallation(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, i)
	}
	return out, rows.Err()
}

const requestSelect = `SELECT r.id, i.installation_id, i.name, r.from_version, r.target_version, i.version_code, r.source, r.requester, r.state, r.reason, r.created_at, r.updated_at FROM app_update_requests r JOIN app_installations i ON i.id = r.installation_ref`

func scanRequest(sc scanner) (Request, error) {
	var r Request
	err := sc.Scan(&r.ID, &r.InstallationID, &r.DeviceName, &r.FromVersion, &r.TargetVersion, &r.CurrentVersion,
		&r.Source, &r.Requester, &r.State, &r.Reason, &r.CreatedAt, &r.UpdatedAt)
	if errors.Is(err, sql.ErrNoRows) {
		return Request{}, ErrNotFound
	}
	return r, err
}

func (s *Store) expire(ctx context.Context, userID int64) error {
	now := s.now()
	if _, err := s.db.ExecContext(ctx,
		`UPDATE app_update_requests SET state = 'EXPIRED', updated_at = ? WHERE user_id = ? AND state IN ('REQUESTED', 'DOWNLOADING', 'AWAITING_USER') AND updated_at < ?`,
		now.Unix(), userID, now.Add(-RequestTTL).Unix()); err != nil {
		return fmt.Errorf("expire app updates: %w", err)
	}
	return nil
}

// Get returns one of the user's requests.
func (s *Store) Get(ctx context.Context, userID int64, id string) (Request, error) {
	if err := s.expire(ctx, userID); err != nil {
		return Request{}, err
	}
	return scanRequest(s.db.QueryRowContext(ctx, requestSelect+` WHERE r.id = ? AND r.user_id = ?`, id, userID))
}

// Active returns the update under way on one installation, or nil.
func (s *Store) Active(ctx context.Context, userID int64, installationID string) (*Request, error) {
	if err := s.expire(ctx, userID); err != nil {
		return nil, err
	}
	inst, err := s.installation(ctx, userID, installationID)
	if err != nil {
		return nil, err
	}
	r, err := scanRequest(s.db.QueryRowContext(ctx,
		requestSelect+` WHERE r.installation_ref = ? AND r.state IN ('REQUESTED', 'DOWNLOADING', 'AWAITING_USER')`, inst.ref))
	if errors.Is(err, ErrNotFound) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("active app update: %w", err)
	}
	return &r, nil
}

// Recent lists the user's latest requests.
func (s *Store) Recent(ctx context.Context, userID int64) ([]Request, error) {
	if err := s.expire(ctx, userID); err != nil {
		return nil, err
	}
	rows, err := s.db.QueryContext(ctx, requestSelect+` WHERE r.user_id = ? ORDER BY r.created_at DESC LIMIT ?`, userID, recentRequests)
	if err != nil {
		return nil, fmt.Errorf("list app updates: %w", err)
	}
	defer func() { _ = rows.Close() }()
	out := make([]Request, 0)
	for rows.Next() {
		r, err := scanRequest(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, r)
	}
	return out, rows.Err()
}

// Start begins an update, or returns the one already under way for the same version with created=false.
func (s *Store) Start(ctx context.Context, userID int64, installationID string, version int64, source, requester string) (req Request, created bool, err error) {
	inst, err := s.installation(ctx, userID, installationID)
	if err != nil {
		return Request{}, false, err
	}
	release, err := s.Release(ctx, version)
	if err != nil {
		return Request{}, false, err
	}
	switch {
	case !inst.DirectUpdate:
		return Request{}, false, ErrUnsupported
	case release.VersionCode <= inst.VersionCode:
		return Request{}, false, ErrNotNewer
	case release.MinSDK > inst.SDKInt:
		return Request{}, false, ErrIncompatible
	}
	if err := s.expire(ctx, userID); err != nil {
		return Request{}, false, err
	}
	raw := make([]byte, 16)
	if _, err := rand.Read(raw); err != nil {
		return Request{}, false, err
	}
	id, now := hex.EncodeToString(raw), s.now().Unix()
	res, err := s.db.ExecContext(ctx,
		`INSERT OR IGNORE INTO app_update_requests (id, user_id, installation_ref, from_version, target_version, source, requester, created_at, updated_at) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		id, userID, inst.ref, inst.VersionCode, version, source, strings.TrimSpace(requester), now, now)
	if err != nil {
		return Request{}, false, fmt.Errorf("insert app update: %w", err)
	}
	if n, err := res.RowsAffected(); err != nil {
		return Request{}, false, err
	} else if n == 1 {
		req, err = s.Get(ctx, userID, id)
		return req, true, err
	}
	active, err := s.Active(ctx, userID, installationID)
	if err != nil {
		return Request{}, false, err
	}
	if active == nil {
		return Request{}, false, ErrNotActive
	}
	if active.TargetVersion != version {
		return *active, false, ErrOtherUpdate
	}
	return *active, false, nil
}

// Advance records progress the installation itself reports; INSTALLED is never accepted here because only Report, with the running version, proves it.
func (s *Store) Advance(ctx context.Context, userID int64, installationID, id string, state State, reason string) (Request, error) {
	if !failureReasons[state][reason] {
		return Request{}, ErrInvalidState
	}
	current, err := s.Get(ctx, userID, id)
	if err != nil {
		return Request{}, err
	}
	if current.InstallationID != installationID {
		return Request{}, ErrNotFound
	}
	res, err := s.db.ExecContext(ctx,
		`UPDATE app_update_requests SET state = ?, reason = ?, updated_at = ? WHERE id = ? AND user_id = ? AND state IN ('REQUESTED', 'DOWNLOADING', 'AWAITING_USER')`,
		state, reason, s.now().Unix(), id, userID)
	if err != nil {
		return Request{}, fmt.Errorf("advance app update: %w", err)
	}
	if n, err := res.RowsAffected(); err != nil {
		return Request{}, err
	} else if n == 0 {
		return current, ErrNotActive
	}
	return s.Get(ctx, userID, id)
}
