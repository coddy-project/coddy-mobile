#!/bin/bash
set -euo pipefail
cd "$(dirname "$0")"
revision=${CODDY_AGENT_SHA:-8467bda729768808c86a48d92428cde4cce03833}
if [[ ! $revision =~ ^[0123456789abcdef]{40}$ ]]; then
    echo 'CODDY_AGENT_SHA must be a full lowercase 40-hex commit SHA' >&2
    exit 2
fi
if [[ $# == 1 && $1 == --print-revision ]]; then
    printf '%s\n' "$revision"
    exit 0
fi
if (( $# != 0 )); then
    echo 'Usage: stage.sh [--print-revision]' >&2
    exit 2
fi
agent=${CODDY_AGENT:?Set CODDY_AGENT to the coddy-agent checkout}
if [[ $(git -C "$agent" cat-file -t "$revision") != commit ]]; then
    echo 'Selected agent revision must exist as a commit in CODDY_AGENT' >&2
    exit 1
fi
profile=${CODDY_MOBILE_TARGET:-}
if [[ -z $profile ]]; then
    if [[ $(uname -s) == Darwin || ${SMOKE:-0} == 1 ]]; then profile=prototype; else profile=android; fi
fi
case $profile in android|prototype) ;; *) echo 'Unknown mobile profile' >&2; exit 2 ;; esac
mkdir -p build
stage=$(mktemp -d build/source.XXXXXXXX)
git -C "$agent" archive "$revision" go.mod go.sum internal external sdk docs | tar -xf - -C "$stage" --exclude='docs/assets/*'
git -C "$agent" archive "$revision" docs/assets/{coddy-logo-mark-flat.svg,coddy-logo-mark-flat-alert.svg,favicon-32.png,favicon.ico,apple-touch-icon.png} | tar -xf - -C "$stage"
if [[ $profile == android ]]; then
    git -C "$agent" archive "$revision" cmd/coddy | tar -xf - -C "$stage"
    (cd "$stage" && patch -p1 -F0 -f >&2) < android-core/host.patch
    cp android-core/http.go "$stage/external/httpserver/android_host.go"
    cp engine/{import,consent,consent_test}.go "$stage/cmd/coddy/"
    cp android-core/{stock,stock_test,migration,migration_test}.go "$stage/cmd/coddy/"
    bash tests/android-stock.sh "$stage" "$revision" >&2
else
    (cd "$stage" && patch -p1 -F0 -f >&2) < mobile.patch
fi
# Do not ship a core that can send provider requests but lacks the report or revocation controls.
for feature in messages/ResponseReport settings/PrivacyPolicyLink; do
    test -f "$stage/external/ui/src/ui/$feature.tsx" || { echo "Missing $feature in agent revision $revision" >&2; exit 1; }
done
grep -Fq '/coddy/mobile/open-report' "$stage/external/ui/src/ui/messages/ResponseReport.tsx" || {
    echo "Missing native GitHub report link in agent revision $revision" >&2; exit 1;
}
cp mobile-llm/consent.go "$stage/internal/llm/mobile_consent.go"
cp mobile-ui/* "$stage/external/ui/src/"
if [[ $profile == prototype ]]; then
    cp tests/mobilePicker.test.tsx "$stage/external/ui/src/ui/onboarding/"
fi
cp webview-css.mjs tests/webview-css.test.mjs "$stage/external/ui/"
(
    cd "$stage/external/ui"
    npm ci --no-fund --no-audit
    if [[ $profile == android ]]; then
        npm test -- src/ui/onboarding src/MobilePrivacy.test.tsx
    else
        npm test -- src/ui/onboarding/mobilePicker.test.tsx src/MobilePrivacy.test.tsx
    fi
    npm run build:go
    node webview-css.mjs
    node webview-css.test.mjs styles.css
    rm -rf node_modules dist
) >&2
if [[ $profile == prototype ]]; then cp -R engine "$stage/mobileprobe"; fi
printf '%s\n' "$stage"
