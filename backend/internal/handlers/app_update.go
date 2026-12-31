package handlers

import (
	"encoding/json"
	"errors"
	"log"
	"net/http"
	"os"
	"regexp"
	"strconv"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/go-chi/chi/v5"

	"github.com/dlddu/pocket-aide/backend/internal/appupdate"
	"github.com/dlddu/pocket-aide/backend/internal/auth"
)

const (
	maxAppUpdateBody           = 8 * 1024
	maxVersionNameRunes        = 40
	maxAppUpdateRequesterRunes = 200
	keptReleases               = 5
)

var (
	installationIDPattern = regexp.MustCompile(`^[0-9a-f]{32}$`)
	sha256Pattern         = regexp.MustCompile(`^[0-9a-f]{64}$`)
)

// ReleaseAuthenticator tells which build is publishing.
type ReleaseAuthenticator interface {
	Authenticate(r *http.Request) (auth.ReleaseBuild, error)
}

func decodeAppUpdate(w http.ResponseWriter, r *http.Request, out any) bool {
	dec := json.NewDecoder(http.MaxBytesReader(w, r.Body, maxAppUpdateBody))
	dec.DisallowUnknownFields()
	if err := dec.Decode(out); err != nil {
		writeError(w, http.StatusBadRequest, "invalid json body")
		return false
	}
	return true
}

func validLabel(s string, max int) bool {
	return utf8.RuneCountInString(s) <= max && strings.IndexFunc(s, unicode.IsControl) < 0
}

func writeAppUpdateError(w http.ResponseWriter, err error) {
	type refusal struct {
		status int
		code   string
	}
	for target, answer := range map[error]refusal{
		appupdate.ErrNotFound:      {http.StatusNotFound, "not_found"},
		appupdate.ErrUnsupported:   {http.StatusConflict, "unsupported_installation"},
		appupdate.ErrNotNewer:      {http.StatusConflict, "not_newer"},
		appupdate.ErrIncompatible:  {http.StatusConflict, "incompatible"},
		appupdate.ErrOtherUpdate:   {http.StatusConflict, "other_update_active"},
		appupdate.ErrNotActive:     {http.StatusConflict, "not_active"},
		appupdate.ErrInvalidState:  {http.StatusBadRequest, "invalid_state"},
		appupdate.ErrReleaseExists: {http.StatusConflict, "release_exists"},
	} {
		if errors.Is(err, target) {
			writeJSON(w, answer.status, map[string]string{"error": target.Error(), "code": answer.code})
			return
		}
	}
	log.Printf("app update: %v", err)
	writeError(w, http.StatusInternalServerError, "app update failed")
}

// PublishAppRelease handles PUT /api/app-releases/{version}: the distribution workflow uploads the APK Play signed.
func PublishAppRelease(store *appupdate.Store, files *appupdate.Files, publisher ReleaseAuthenticator) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		build, err := publisher.Authenticate(r)
		if err != nil {
			writeError(w, http.StatusUnauthorized, err.Error())
			return
		}
		version, err := strconv.ParseInt(chi.URLParam(r, "version"), 10, 64)
		q := r.URL.Query()
		minSDK, sdkErr := strconv.ParseInt(q.Get("min_sdk"), 10, 64)
		sum, name := q.Get("sha256"), q.Get("version_name")
		if err != nil || version <= 0 || sdkErr != nil || minSDK <= 0 || !sha256Pattern.MatchString(sum) || name == "" || !validLabel(name, maxVersionNameRunes) {
			writeError(w, http.StatusBadRequest, "version, version_name, min_sdk and sha256 are required")
			return
		}
		tmp, size, err := files.Stage(r.Body, sum)
		switch {
		case errors.Is(err, appupdate.ErrTooLarge):
			writeError(w, http.StatusRequestEntityTooLarge, err.Error())
			return
		case errors.Is(err, appupdate.ErrMismatch):
			writeError(w, http.StatusBadRequest, err.Error())
			return
		case err != nil:
			writeAppUpdateError(w, err)
			return
		}
		defer files.Discard(tmp)
		if current, err := store.Release(r.Context(), version); err == nil && current.SHA256 != sum {
			writeAppUpdateError(w, appupdate.ErrReleaseExists)
			return
		}
		if err := files.Commit(tmp, version); err != nil {
			writeAppUpdateError(w, err)
			return
		}
		release := appupdate.Release{VersionCode: version, VersionName: name, SHA256: sum, Size: size, MinSDK: minSDK, CommitSHA: build.CommitSHA, RunID: build.RunID}
		if err := store.AddRelease(r.Context(), release); err != nil {
			writeAppUpdateError(w, err)
			return
		}
		old, err := store.Retire(r.Context(), keptReleases)
		if err != nil {
			log.Printf("app update: retire old releases: %v", err)
		}
		for _, v := range old {
			if err := files.Remove(v); err != nil && !errors.Is(err, os.ErrNotExist) {
				log.Printf("app update: remove release %d: %v", v, err)
			}
		}
		writeJSON(w, http.StatusCreated, map[string]any{"version_code": version, "sha256": sum, "size": size})
	}
}

type installationReport struct {
	InstallationID string `json:"installation_id"`
	Name           string `json:"name"`
	VersionCode    int64  `json:"version_code"`
	VersionName    string `json:"version_name"`
	SDKInt         int64  `json:"sdk_int"`
	DirectUpdate   bool   `json:"direct_update"`
}

// ReportAppInstallation handles PUT /api/app-update/installation: the app says what it runs and learns what it may install.
func ReportAppInstallation(store *appupdate.Store) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		u, ok := auth.FromContext(r.Context())
		if !ok {
			writeError(w, http.StatusUnauthorized, "unauthenticated")
			return
		}
		var in installationReport
		if !decodeAppUpdate(w, r, &in) {
			return
		}
		if !installationIDPattern.MatchString(in.InstallationID) || in.VersionCode <= 0 || in.SDKInt <= 0 ||
			!validLabel(in.Name, maxDeviceNameRunes) || !validLabel(in.VersionName, maxVersionNameRunes) {
			writeError(w, http.StatusBadRequest, "invalid installation")
			return
		}
		if err := store.Report(r.Context(), u.ID, appupdate.Installation{
			InstallationID: in.InstallationID, Name: strings.TrimSpace(in.Name), VersionCode: in.VersionCode,
			VersionName: in.VersionName, SDKInt: in.SDKInt, DirectUpdate: in.DirectUpdate,
		}); err != nil {
			writeAppUpdateError(w, err)
			return
		}
		latest, err := store.Latest(r.Context())
		if err != nil {
			writeAppUpdateError(w, err)
			return
		}
		if latest != nil && (latest.VersionCode <= in.VersionCode || latest.MinSDK > in.SDKInt) {
			latest = nil
		}
		active, err := store.Active(r.Context(), u.ID, in.InstallationID)
		if err != nil {
			writeAppUpdateError(w, err)
			return
		}
		var target *appupdate.Release
		if active != nil {
			release, err := store.Release(r.Context(), active.TargetVersion)
			if err != nil && !errors.Is(err, appupdate.ErrNotFound) {
				writeAppUpdateError(w, err)
				return
			}
			if err == nil {
				target = &release
			}
		}
		writeJSON(w, http.StatusOK, map[string]any{"available": latest, "request": active, "target": target})
	}
}

type appUpdateStart struct {
	InstallationID string `json:"installation_id"`
	VersionCode    int64  `json:"version_code"`
	Requester      string `json:"requester"`
}

// StartAppUpdate handles POST /api/app-update/requests: the person starts the update inside the app.
func StartAppUpdate(store *appupdate.Store) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		u, ok := auth.FromContext(r.Context())
		if !ok {
			writeError(w, http.StatusUnauthorized, "unauthenticated")
			return
		}
		startAppUpdate(w, r, store, u.ID, appupdate.SourceApp)
	}
}

// StartExternalAppUpdate handles POST /api/external/app-updates: a registered caller starts the same update on one of its owner's devices.
func StartExternalAppUpdate(store *appupdate.Store) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		caller, ok := callerFromContext(r.Context())
		if !ok {
			writeError(w, http.StatusInternalServerError, "no caller in context")
			return
		}
		startAppUpdate(w, r, store, caller.UserID, appupdate.SourceAgent)
	}
}

func startAppUpdate(w http.ResponseWriter, r *http.Request, store *appupdate.Store, userID int64, source string) {
	var in appUpdateStart
	if !decodeAppUpdate(w, r, &in) {
		return
	}
	in.Requester = strings.TrimSpace(in.Requester)
	if !validLabel(in.Requester, maxAppUpdateRequesterRunes) || (source == appupdate.SourceAgent && in.Requester == "") {
		writeError(w, http.StatusBadRequest, "requester is required and must be at most 200 characters")
		return
	}
	req, created, err := store.Start(r.Context(), userID, in.InstallationID, in.VersionCode, source, in.Requester)
	if err != nil {
		writeAppUpdateError(w, err)
		return
	}
	status := http.StatusOK
	if created {
		status = http.StatusCreated
	}
	writeJSON(w, status, map[string]any{"created": created, "request": req})
}

type appUpdateProgress struct {
	InstallationID string          `json:"installation_id"`
	State          appupdate.State `json:"state"`
	Reason         string          `json:"reason"`
}

// AdvanceAppUpdate handles POST /api/app-update/requests/{id}/progress.
func AdvanceAppUpdate(store *appupdate.Store) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		u, ok := auth.FromContext(r.Context())
		if !ok {
			writeError(w, http.StatusUnauthorized, "unauthenticated")
			return
		}
		var in appUpdateProgress
		if !decodeAppUpdate(w, r, &in) {
			return
		}
		req, err := store.Advance(r.Context(), u.ID, in.InstallationID, chi.URLParam(r, "id"), in.State, in.Reason)
		if err != nil {
			writeAppUpdateError(w, err)
			return
		}
		writeJSON(w, http.StatusOK, req)
	}
}

// DownloadAppRelease handles GET /api/app-update/releases/{version}/apk.
func DownloadAppRelease(store *appupdate.Store, files *appupdate.Files) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		version, err := strconv.ParseInt(chi.URLParam(r, "version"), 10, 64)
		if err != nil {
			writeAppUpdateError(w, appupdate.ErrNotFound)
			return
		}
		release, err := store.Release(r.Context(), version)
		if err != nil {
			writeAppUpdateError(w, err)
			return
		}
		f, err := files.Open(version)
		if errors.Is(err, os.ErrNotExist) {
			writeAppUpdateError(w, appupdate.ErrNotFound)
			return
		}
		if err != nil {
			writeAppUpdateError(w, err)
			return
		}
		defer func() { _ = f.Close() }()
		w.Header().Set("Content-Type", "application/vnd.android.package-archive")
		w.Header().Set("Cache-Control", "private, no-store")
		w.Header().Set("ETag", `"`+release.SHA256+`"`)
		http.ServeContent(w, r, "", time.Time{}, f)
	}
}

// ListExternalAppUpdates handles GET /api/external/app-updates: the devices, the newest release and the recent updates of the caller's owner.
func ListExternalAppUpdates(store *appupdate.Store) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		caller, ok := callerFromContext(r.Context())
		if !ok {
			writeError(w, http.StatusInternalServerError, "no caller in context")
			return
		}
		installations, err := store.Installations(r.Context(), caller.UserID)
		if err != nil {
			writeAppUpdateError(w, err)
			return
		}
		latest, err := store.Latest(r.Context())
		if err != nil {
			writeAppUpdateError(w, err)
			return
		}
		requests, err := store.Recent(r.Context(), caller.UserID)
		if err != nil {
			writeAppUpdateError(w, err)
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{"installations": installations, "latest_release": latest, "requests": requests})
	}
}

// GetExternalAppUpdate handles GET /api/external/app-updates/{id}.
func GetExternalAppUpdate(store *appupdate.Store) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		caller, ok := callerFromContext(r.Context())
		if !ok {
			writeError(w, http.StatusInternalServerError, "no caller in context")
			return
		}
		req, err := store.Get(r.Context(), caller.UserID, chi.URLParam(r, "id"))
		if err != nil {
			writeAppUpdateError(w, err)
			return
		}
		writeJSON(w, http.StatusOK, req)
	}
}
