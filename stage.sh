#!/bin/bash
set -euo pipefail
cd "$(dirname "$0")"
profile=${CODDY_MOBILE_TARGET:-stock}
if [[ ${SMOKE:-0} == 1 ]]; then profile=prototype; fi
case $profile in
    stock) pin=c6b248e5e4553a894a48f429472b210080895fef ;;
    # The emulator profile still applies mobile.patch to the older onboarding UI.
    prototype) pin=586762712c49423bdee76cfcd1edfdd2679ceaff ;;
    *) echo 'Unknown mobile profile' >&2; exit 2 ;;
esac
revision=${CODDY_AGENT_SHA:-$pin}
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
if [[ $profile == stock ]]; then
    missing=()
    git -C "$agent" grep -Eq "addEventListener\([\"']coddy:import-zip[\"']" "$revision" -- external/ui/src || missing+=(coddy:import-zip-listener)
    for dialog in ProjectArchiveDialog SessionArchiveDialog; do
        file="external/ui/src/ui/sessions/$dialog.tsx"
        if ! git -C "$agent" grep -Fq ').coddyArchiveSave' "$revision" -- "$file" ||
           ! git -C "$agent" grep -Eq 'nativeSave\(' "$revision" -- "$file"; then
            missing+=("$dialog-save-hook")
        fi
    done
    if (( ${#missing[@]} )); then
        if [[ $revision == "$pin" ]]; then
            echo "WARNING: stock agent revision $revision lacks portable ZIP integration (${missing[*]}). Compatibility build only: native ZIP import and save are unavailable; update to a merged compatible agent revision." >&2
        else
            echo "Agent revision $revision lacks portable ZIP integration (${missing[*]}); choose a compatible merged revision for CODDY_AGENT_SHA." >&2
            exit 1
        fi
    fi
fi
mkdir -p build
stage=$(mktemp -d build/source.XXXXXXXX)
git -C "$agent" archive "$revision" go.mod go.sum internal external sdk docs | tar -xf - -C "$stage" --exclude='docs/assets/*'
git -C "$agent" archive "$revision" docs/assets/{coddy-logo-mark-flat.svg,coddy-logo-mark-flat-alert.svg,favicon-32.png,favicon.ico,apple-touch-icon.png} | tar -xf - -C "$stage"
if [[ $profile == stock ]]; then
    # A stock build must not fall back to an agent without host enforcement.
    for sdk in providerconsent providertransport; do
        if [[ ! -d $stage/sdk/$sdk ]]; then
            echo "Agent revision $revision lacks sdk/$sdk required by the stock mobile host" >&2
            exit 1
        fi
    done
    git -C "$agent" archive "$revision" cmd/coddy credentials | tar -xf - -C "$stage"
    (cd "$stage" && patch -p1 -F0 -f >&2) < mobile-core/host.patch
    for overlay in mobile-core/auth/auth.patch mobile-core/remote/remote.patch mobile-core/remote-ui.patch; do
        (cd "$stage" && patch -p1 -F0 -f >&2) < "$overlay"
    done
    cp mobile-core/auth/*.go "$stage/internal/llm/"
    cp mobile-core/remote/*.go "$stage/external/httpserver/"
    cp mobile-core/http.go "$stage/external/httpserver/mobile_host.go"
    cp mobile-core/attention.go "$stage/external/httpserver/mobile_attention.go"
    cp mobile-core/attention_test.go "$stage/cmd/coddy/mobile_attention_test.go"
    cp engine/{import,consent,consent_test}.go "$stage/cmd/coddy/"
    cp -R mobile-core/mobilevault "$stage/internal/"
    cp mobile-core/{stock,stock_test,vault,vault_test,archive_stage,archive_stage_test}.go "$stage/cmd/coddy/"
    cp mobile-core/{provider_policy,provider_policy_test,provider_transport_*}.go "$stage/cmd/coddy/"
    bash tests/mobile-stock.sh "$stage" "$revision" >&2
    # Keep upstream provider/setup behavior, adding only mobile policy copy.
    (cd "$stage" && patch -p1 -F0 -f >&2) < mobile-core/provider-transport-ui.patch
else
    (cd "$stage" && patch -p1 -F0 -f >&2) < mobile.patch
fi
# Do not ship a core that can send provider requests but lacks the report or revocation controls.
report=settings/BugReport
for feature in "$report" settings/PrivacyPolicyLink; do
    test -f "$stage/external/ui/src/ui/$feature.tsx" || { echo "Missing $feature in agent revision $revision" >&2; exit 1; }
done
grep -Fq '/coddy/mobile/open-report' "$stage/external/ui/src/ui/$report.tsx" || {
    echo "Missing native GitHub report link in agent revision $revision" >&2; exit 1;
}
cp mobile-llm/consent.go "$stage/internal/llm/mobile_consent.go"
cp mobile-ui/* "$stage/external/ui/src/"
# Older pins have no node context. Do not fetch a second, potentially stale snapshot.
if [[ ! -f $stage/external/ui/src/ui/capabilities.ts ]]; then
    printf '%s\n' 'export function useCapabilities(): { status: string; acp?: string } { return { status: "legacy" }; }' > "$stage/external/ui/src/ui/capabilities.ts"
fi
if [[ $profile == stock ]]; then
    node --test tests/mobile-archive-hook.test.mjs >&2
    printf '\nimport "./mobileArchive.js";\n' >> "$stage/external/ui/src/main.tsx"
fi
if [[ $profile == prototype ]]; then
    cp tests/mobilePicker.test.tsx "$stage/external/ui/src/ui/onboarding/"
fi
cp webview-css.mjs tests/webview-css.test.mjs "$stage/external/ui/"
(
    cd "$stage/external/ui"
    npm ci --no-fund --no-audit
    if [[ $profile == stock ]]; then
        npm test -- src/ui/onboarding src/ui/settings/BugReport.test.tsx src/ui/settings/SettingsSection.providers.test.tsx src/MobilePrivacy.test.tsx src/MobileRemote.test.tsx src/MobileProviderTransportNotice.test.tsx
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
