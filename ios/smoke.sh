#!/bin/bash
# This uninstalls Coddy and erases its data. Use only a dedicated simulator.
set -euo pipefail
cd "$(dirname "$0")"
export DEVELOPER_DIR=${DEVELOPER_DIR:-/Applications/Xcode.app/Contents/Developer}
device=${1:?Pass the UUID of a dedicated booted simulator}
id=dev.coddy.mobile
app=build/iphonesimulator/Coddy.app
[[ -d "$app" ]] || { echo "Build the simulator app first" >&2; exit 1; }
sim() { xcrun simctl "$1" "$device" "${@:2}"; }
tmp=$(mktemp -d "${TMPDIR:-/tmp}/coddy-ios-smoke.XXXXXXXX")
trap 'sim terminate "$id" >/dev/null 2>&1 || true; rm -rf "$tmp"' EXIT
printf 'Coddy offline import smoke\n' > "$tmp/smoke.txt"
(cd "$tmp" && /usr/bin/zip -q fixture.zip smoke.txt)
sim uninstall "$id" >/dev/null 2>&1 || true
sim install "$app"
root=$(sim get_app_container "$id" data)
support="$root/Library/Application Support"
mkdir -p "$support"
cp "$tmp/fixture.zip" "$support/coddy-smoke-fixture.zip"
result="$support/Coddy-Smoke/ios-smoke-result"
sim launch "$id" --coddy-smoke
for n in {1..180}; do
    if [[ -f "$result" ]] && grep -qx 'ok' "$result"; then
        mkdir -p build/smoke
        sim io screenshot build/smoke/offline.png
        echo "Offline smoke passed: consent gate, provider picker and ZIP import"
        exit 0
    fi
    sleep 1
done
mkdir -p build/smoke
sim io screenshot build/smoke/offline-failed.png || true
echo "Offline smoke timed out: consent, provider picker or ZIP import did not complete" >&2
exit 1
