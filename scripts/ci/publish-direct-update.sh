#!/usr/bin/env bash
# Hands the APK that Play signed for this build to the backend, so installed copies can take it without the store.
set -euo pipefail
: "${TOKEN:?}" "${VERSION:?}" "${PLAY_PACKAGE:?}" "${BACKEND_BASE_URL:?}" "${RUNNER_TEMP:?}"

api="https://androidpublisher.googleapis.com/androidpublisher/v3/applications/$PLAY_PACKAGE/generatedApks/$VERSION"
apk="$RUNNER_TEMP/direct-update.apk"
id=""
for _ in $(seq 1 20); do
  if listing=$(curl -fsS -H "Authorization: Bearer $TOKEN" "$api"); then
    [ "$(jq '[.generatedApks[]? | select(.generatedUniversalApk.downloadId)] | length' <<<"$listing")" -le 1 ] ||
      { echo "Play signs this version with more than one key; choose one before publishing" >&2; exit 1; }
    id=$(jq -r '[.generatedApks[]?.generatedUniversalApk.downloadId // empty][0] // empty' <<<"$listing")
    [ -z "$id" ] || break
  fi
  sleep 15
done
[ -n "$id" ] || { echo "Play has no universal APK for versionCode $VERSION" >&2; exit 1; }
curl -fsSL -o "$apk" -H "Authorization: Bearer $TOKEN" "$api/downloads/$id:download?alt=media"

tools=$(find "$ANDROID_HOME/build-tools" -mindepth 1 -maxdepth 1 | sort -V | tail -1)
"$tools/apksigner" verify --print-certs "$apk"
badging=$("$tools/aapt2" dump badging "$apk")
field() { sed -nE "s/^package:.* $1='([^']*)'.*/\1/p" <<<"$badging"; }
[ "$(sed -nE "s/^package: name='([^']*)'.*/\1/p" <<<"$badging")" = "$PLAY_PACKAGE" ] || { echo "unexpected package" >&2; exit 1; }
[ "$(field versionCode)" = "$VERSION" ] || { echo "unexpected versionCode" >&2; exit 1; }
min_sdk=$(sed -nE "s/^(minSdkVersion|sdkVersion):'([0-9]+)'.*/\2/p" <<<"$badging" | head -1)
sha256=$(sha256sum "$apk" | cut -d' ' -f1)

publisher=$(curl -fsS -H "Authorization: Bearer $ACTIONS_ID_TOKEN_REQUEST_TOKEN" \
  "$ACTIONS_ID_TOKEN_REQUEST_URL&audience=pocket-aide-app-release" | jq -r .value)
echo "::add-mask::$publisher"
query="sha256=$sha256&min_sdk=$min_sdk&version_name=$(jq -rn --arg v "$(field versionName)" '$v|@uri')"
curl -fsS --retry 5 --retry-delay 20 --retry-all-errors -X PUT \
  -H "Authorization: Bearer $publisher" -H 'Content-Type: application/octet-stream' \
  --upload-file "$apk" "$BACKEND_BASE_URL/api/app-releases/$VERSION?$query"
echo
echo "Published versionCode $VERSION ($sha256)"
