#!/bin/bash
# VictoriaMetrics v1.45.0 excludes iOS from both Darwin and the generic
# process counters. Use its generic implementation in an isolated module.
set -euo pipefail
module=github.com/VictoriaMetrics/metrics
version=$(go list -m -f '{{.Version}}' "$module")
if [[ $version != v1.45.0 ]]; then exit 0; fi
go mod download "$module"
src=$(go list -m -f '{{.Dir}}' "$module")
test -f "$src/process_metrics_other.go"
mkdir -p ios-metrics
cp -f "$src"/{go.mod,LICENSE,*.go} ios-metrics/
chmod u+w ios-metrics/process_metrics_other.go
sed '1s/^\/\/go:build .*/\/\/go:build ios/' "$src/process_metrics_other.go" > ios-metrics/process_metrics_other.go
cp go.mod ios.mod
cp go.sum ios.sum
go mod edit -modfile=ios.mod -replace="$module=./ios-metrics"
