#!/bin/bash
set -euo pipefail
cd "$(dirname "$0")"
root=$PWD
base=$root/build
version_ldflag=
if [[ -n ${VERSION_NAME:-} ]]; then
  [[ $VERSION_NAME =~ ^(0|[1-9][0-9]*)\.(0|[1-9][0-9]*)\.(0|[1-9][0-9]*)$ ]] || { echo 'VERSION_NAME must be X.Y.Z' >&2; exit 2; }
  version_ldflag="-X github.com/EvilFreelancer/coddy-agent/internal/version.Version=$VERSION_NAME"
fi
src=${SOURCE:-$(./stage.sh)}
cd "$src"
export CGO_ENABLED=1
tags=http,ui,browser
pkg=./mobileprobe
if [[ -f cmd/coddy/stock.go ]]; then
    [[ ${SMOKE:-0} != 1 ]] || { echo "Smoke builds require a prototype stage" >&2; exit 1; }
    tags=http,ui,scheduler,memory,gateway,swarm,metrics,browser,desktop,computeruse
    pkg=./cmd/coddy
elif [[ ${1:-test} != test && !( ${1:-test} == android && ${SMOKE:-0} == 1 ) ]]; then
    echo 'Device builds require a stock stage. Run stage.sh again.' >&2
    exit 1
fi
if [[ $pkg == ./cmd/coddy && ( ${1:-test} == android || ${1:-test} == test ) ]]; then
    if [[ ! -f cmd/coddy/provider_transport_strict.go || ! -d sdk/providertransport || ( ${1:-test} == test && ! -f cmd/coddy/provider_transport_test.go ) ]]; then
        echo 'Stock Android builds and tests require the provider transport policy. Recreate SOURCE with stage.sh.' >&2
        exit 1
    fi
fi
case ${1:-test} in
  test)
    if [[ $pkg == ./cmd/coddy ]]; then
      go test -tags="$tags,mobilevaulttest,mobileandroidpolicytest" -race ./cmd/coddy ./internal/mobilevault ./internal/llm ./external/httpserver \
        -run 'TestMobile|TestProviderConsent|TestManagedRemoteForward'
    else
      go test -tags="$tags" -race "$pkg"
    fi ;;
  android)
    ndk=${ANDROID_NDK_HOME:-${ANDROID_HOME:-$HOME/Android/Sdk}/ndk/27.3.13750724}
    export GOOS=android
    for abi in arm64-v8a x86_64; do
      case $abi in
        arm64-v8a) export GOARCH=arm64; target=aarch64 ;;
        x86_64) export GOARCH=amd64; target=x86_64 ;;
      esac
      export CC="$ndk/toolchains/llvm/prebuilt/linux-x86_64/bin/${target}-linux-android26-clang"
      go build -tags="$tags" -trimpath -ldflags="-extldflags=-Wl,--build-id=sha1,-z,max-page-size=16384 $version_ldflag" -buildmode=c-shared -o "$base/android/$abi/libcoddy.so" "$pkg"
    done ;;
  iphoneos|iphonesimulator)
    export GOOS=ios GOARCH=arm64 DEVELOPER_DIR=${DEVELOPER_DIR:-/Applications/Xcode.app/Contents/Developer}
    export CC="$(xcrun --sdk "$1" -f clang)"
    target=arm64-apple-ios17.0
    if [[ $1 == iphonesimulator ]]; then target+=-simulator; fi
    export CGO_CFLAGS="-isysroot $(xcrun --sdk "$1" --show-sdk-path) -target $target" CGO_LDFLAGS_ALLOW='-target|arm64-apple-ios.*'
    export CGO_LDFLAGS="$CGO_CFLAGS"
    bash "$root/ios/metrics.sh"
    modfile=go.mod
    if [[ -f ios.mod ]]; then modfile=ios.mod; fi
    go build -modfile="$modfile" -tags="$tags" -trimpath -ldflags="$version_ldflag" -buildmode=c-archive -o "$base/ios/$1/libcoddy.a" "$pkg" ;;
  *) echo 'Expected test, android, iphoneos or iphonesimulator' >&2; exit 2 ;;
esac
