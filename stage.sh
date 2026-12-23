#!/bin/bash
set -euo pipefail
cd "$(dirname "$0")"
revision=${CODDY_AGENT_SHA:-8f7f09c4746d8e47af8e3720df80d5cd59b1a877}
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
mkdir -p build
stage=$(mktemp -d build/source.XXXXXXXX)
git -C "$agent" archive "$revision" go.mod go.sum internal external sdk docs | tar -xf - -C "$stage" --exclude='docs/assets/*'
git -C "$agent" archive "$revision" docs/assets/{coddy-logo-mark-flat.svg,coddy-logo-mark-flat-alert.svg,favicon-32.png,favicon.ico,apple-touch-icon.png} | tar -xf - -C "$stage"
(cd "$stage" && patch -p1 -F0 -f >&2) < mobile.patch
cp tests/mobilePicker.test.tsx "$stage/external/ui/src/ui/onboarding/"
cp webview-css.mjs tests/webview-css.test.mjs "$stage/external/ui/"
(
    cd "$stage/external/ui"
    npm ci --no-fund --no-audit
    npm test -- src/ui/onboarding/mobilePicker.test.tsx
    npm run build:go
    node webview-css.mjs
    node webview-css.test.mjs styles.css
    rm -rf node_modules dist
) >&2
cp -R engine "$stage/mobileprobe"
printf '%s\n' "$stage"
