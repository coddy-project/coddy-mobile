#!/bin/bash
set -euo pipefail
cd "$(dirname "$0")"
base=$PWD/build
version_ldflag=
if [[ -n ${VERSION_NAME:-} ]]; then
  [[ $VERSION_NAME =~ ^(0|[1-9][0-9]*)\.(0|[1-9][0-9]*)\.(0|[1-9][0-9]*)$ ]] || { echo 'VERSION_NAME must be X.Y.Z' >&2; exit 2; }
  version_ldflag="-X github.com/EvilFreelancer/coddy-agent/internal/version.Version=$VERSION_NAME"
fi
src=${SOURCE:-$(./stage.sh)}
cd "$src"
export CGO_ENABLED=1
case ${1:-test} in
  test) go test -tags=http,ui,browser -race ./mobileprobe ;;
  android)
    ndk=${ANDROID_NDK_HOME:-${ANDROID_HOME:-$HOME/Android/Sdk}/ndk/27.3.13750724}
    export GOOS=android
    for abi in arm64-v8a x86_64; do
      case $abi in
        arm64-v8a) export GOARCH=arm64; target=aarch64 ;;
        x86_64) export GOARCH=amd64; target=x86_64 ;;
      esac
      export CC="$ndk/toolchains/llvm/prebuilt/linux-x86_64/bin/${target}-linux-android26-clang"
      go build -tags=http,ui,browser -trimpath -ldflags="-extldflags=-Wl,--build-id=sha1,-z,max-page-size=16384 $version_ldflag" -buildmode=c-shared -o "$base/android/$abi/libcoddy.so" ./mobileprobe
    done ;;
  iphoneos|iphonesimulator)
    export GOOS=ios GOARCH=arm64 DEVELOPER_DIR=${DEVELOPER_DIR:-/Applications/Xcode.app/Contents/Developer}
    export CC="$(xcrun --sdk "$1" -f clang)"
    target=arm64-apple-ios17.0
    if [[ $1 == iphonesimulator ]]; then target+=-simulator; fi
    export CGO_CFLAGS="-isysroot $(xcrun --sdk "$1" --show-sdk-path) -target $target" CGO_LDFLAGS_ALLOW='-target|arm64-apple-ios.*'
    export CGO_LDFLAGS="$CGO_CFLAGS"
    go build -tags=http,ui,browser -trimpath -ldflags="$version_ldflag" -buildmode=c-archive -o "$base/ios/$1/libcoddy.a" ./mobileprobe ;;
  *) echo 'Expected test, android, iphoneos or iphonesimulator' >&2; exit 2 ;;
esac
