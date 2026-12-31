#!/bin/bash
set -euo pipefail
source_dir=$1
revision=$2
for path in credentials external/ui/src/ui/{onboarding,settings,extensions} external/httpserver/{codex_auth_http.go,neuraldeep_auth_http.go,onboarding_http.go} cmd/coddy/serve.go; do
    files=$(git -C "$CODDY_AGENT" ls-tree -r --name-only "$revision" -- "$path")
    [[ -n $files ]] || { echo "Missing stock source: $path" >&2; exit 1; }
    while IFS= read -r file; do
        git -C "$CODDY_AGENT" show "$revision:$file" | cmp - "$source_dir/$file" || { echo "Mobile build diverges from Coddy Agent: $file" >&2; exit 1; }
    done <<< "$files"
done
