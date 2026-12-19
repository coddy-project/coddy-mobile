#!/bin/bash
# Use only on a dedicated test simulator.
set -euo pipefail
cd "$(dirname "$0")"
export DEVELOPER_DIR=${DEVELOPER_DIR:-/Applications/Xcode.app/Contents/Developer}
device=${1:?Pass the UUID of an empty booted simulator}
id=dev.coddy.mobile
app=build/iphonesimulator/Coddy.app
[[ -d "$app" ]] || { echo "Build the simulator app first" >&2; exit 1; }
sim() { xcrun simctl "$1" "$device" "${@:2}"; }
sim install "$app"
root=$(sim get_app_container "$id" data)
result="$root/Library/Application Support/Coddy-Smoke/ios-smoke-result"
rm -f "$result"
trap 'sim terminate "$id" >/dev/null 2>&1 || true' EXIT
sim launch "$id" --coddy-smoke-read
for n in {1..180}; do
    if [[ -f "$result" ]] && grep -qx 'ok' "$result"; then
        mkdir -p build/smoke
        sim io screenshot build/smoke/read.png
        echo "Smoke test passed"
        exit 0
    fi
    sleep 1
done
echo "Smoke test timed out: PWA did not show a successful README read and answer" >&2
exit 1
