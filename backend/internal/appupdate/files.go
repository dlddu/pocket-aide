package appupdate

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strconv"
)

// MaxAPKBytes bounds one published build.
const MaxAPKBytes = 200 << 20

var (
	ErrTooLarge = errors.New("apk is too large")
	ErrMismatch = errors.New("apk does not match its declared sha256")
)

// Files keeps the published APKs beside the database.
type Files struct{ dir string }

// NewFiles stores APKs in an app-releases directory next to databasePath.
func NewFiles(databasePath string) *Files {
	return &Files{dir: filepath.Join(filepath.Dir(databasePath), "app-releases")}
}

func (f *Files) path(version int64) string {
	return filepath.Join(f.dir, strconv.FormatInt(version, 10)+".apk")
}

// Stage writes an upload to a temporary file and returns it once its digest matches; the caller commits or discards it.
func (f *Files) Stage(body io.Reader, wantSHA256 string) (tmp string, size int64, err error) {
	if err := os.MkdirAll(f.dir, 0o750); err != nil {
		return "", 0, fmt.Errorf("release directory: %w", err)
	}
	out, err := os.CreateTemp(f.dir, "upload-*")
	if err != nil {
		return "", 0, fmt.Errorf("stage apk: %w", err)
	}
	defer func() {
		if closeErr := out.Close(); err == nil {
			err = closeErr
		}
		if err != nil {
			_ = os.Remove(out.Name())
		}
	}()
	sum := sha256.New()
	size, err = io.Copy(io.MultiWriter(out, sum), io.LimitReader(body, MaxAPKBytes+1))
	if err != nil {
		return "", 0, fmt.Errorf("receive apk: %w", err)
	}
	if size > MaxAPKBytes {
		return "", 0, ErrTooLarge
	}
	if hex.EncodeToString(sum.Sum(nil)) != wantSHA256 {
		return "", 0, ErrMismatch
	}
	return out.Name(), size, nil
}

// Commit makes a staged file the APK of version.
func (f *Files) Commit(tmp string, version int64) error { return os.Rename(tmp, f.path(version)) }

// Discard drops a staged file.
func (f *Files) Discard(tmp string) { _ = os.Remove(tmp) }

// Open reads the APK of version.
func (f *Files) Open(version int64) (*os.File, error) { return os.Open(f.path(version)) }

// Remove deletes the APK of version.
func (f *Files) Remove(version int64) error { return os.Remove(f.path(version)) }
