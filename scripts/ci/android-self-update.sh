#!/usr/bin/env bash
# Replaces an installed debug build with a newer one through the app itself, once from the app and once from an external caller.
set -euo pipefail
dir=$1
package=com.dlddu.pocketaide.debug
runner=$package.test/androidx.test.runner.AndroidJUnitRunner
apk="$dir/2001.apk"

query() { sqlite3 -cmd '.timeout 5000' "$DATABASE_PATH" "$1"; }
installed() { adb shell dumpsys package "$package" | sed -nE 's/.*versionCode=([0-9]+).*/\1/p' | head -1; }
eventually() {
  for _ in $(seq 1 60); do
    if "$@"; then return 0; fi
    sleep 2
  done
  return 1
}
updated() { [ "$(installed)" = 2001 ]; }
reported() {
  [ "$(query "SELECT r.state || ' ' || i.version_code FROM app_update_requests r JOIN app_installations i ON i.id = r.installation_ref WHERE r.source = '$1' ORDER BY r.rowid DESC LIMIT 1")" = "INSTALLED 2001" ]
}
fail() { echo "self-update ($1): $2" >&2; query 'SELECT * FROM app_update_requests' >&2; exit 1; }

releases="$(dirname "$DATABASE_PATH")/app-releases"
mkdir -p "$releases"
cp "$apk" "$releases/2001.apk"
query "INSERT INTO app_releases (version_code, version_name, sha256, size, min_sdk, commit_sha, run_id, published_at)
  VALUES (2001, '1.0', '$(sha256sum "$apk" | cut -d' ' -f1)', $(stat -c %s "$apk"), 26, 'e2e', 'e2e', strftime('%s', 'now'))"

adb uninstall "$package" >/dev/null 2>&1 || true
for path in app agent; do
  adb install -r -d "$dir/2000.apk"
  adb install -r "$dir/test.apk"
  adb shell appops set "$package" REQUEST_INSTALL_PACKAGES allow
  [ "$(installed)" = 2000 ] || fail "$path" "the old build is not installed"
  # The system kills the instrumentation along with the app it replaces, so its exit says nothing.
  adb shell am instrument -w -e selfUpdate "$path" -e class com.dlddu.pocketaide.e2e.SelfUpdateTest "$runner" | tee "$dir/$path.log" || true
  eventually updated || fail "$path" "versionCode is still $(installed)"
  adb shell am start -W -n "$package/com.dlddu.pocketaide.MainActivity"
  eventually reported "$path" || fail "$path" "the new version did not report with the login kept from before"
  echo "self-update ($path): 2000 -> $(installed), reported by the replaced app"
done
[ "$(query 'SELECT count(*) FROM app_installations WHERE version_code = 2001')" = 1 ] || fail both "the installation id did not survive"
[ "$(query "SELECT count(*) FROM app_update_requests WHERE state = 'CANCELLED' AND reason = 'user_declined'")" = 1 ] || fail app "declining was not reported"
