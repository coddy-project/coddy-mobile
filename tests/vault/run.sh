#!/usr/bin/env bash
set -euo pipefail

fail() { printf 'Vault test: %s\n' "$*" >&2; exit 1; }
usage() { fail 'usage: ANDROID_HOME=/path/to/sdk tests/vault/run.sh [--build-only|emulator-PORT] [build/device]'; }
(( $# >= 1 && $# <= 2 )) || usage
serial=$1
[[ $serial == --build-only || $serial =~ ^emulator-[0-9]+$ ]] || usage
here=$(cd -- "$(dirname -- "${BASH_SOURCE[0]}")" && pwd)
root=$(cd -- "$here/../.." && pwd)
sdk=${ANDROID_HOME:-${ANDROID_SDK_ROOT:-$HOME/Android/Sdk}}
bin=$sdk/build-tools/36.0.0
jar=$sdk/platforms/android-36/android.jar
stock=${2:-$root/build/device}
key=$stock/debug.keystore
apk=$stock/coddy-debug.apk
[[ -r $jar && -r $apk && -r $key ]] || fail 'SDK 36, stock debug APK, and matching debug.keystore are required'
mkdir -p "$root/build/vault-test"
work=$(mktemp -d "$root/build/vault-test/apk.XXXXXXXX")
mkdir "$work/classes" "$work/dex"
java_bin=${JAVA_HOME:+$JAVA_HOME/bin/}java
"$java_bin" -m jdk.compiler/com.sun.tools.javac.Main -source 8 -target 8 -Xlint:-options \
    -classpath "$jar" -d "$work/classes" "$here/VaultInstrumentation.java"
"$bin/d8" --min-api 26 --lib "$jar" --output "$work/dex" \
    "$work/classes/dev/coddy/mobile/vaulttest/VaultInstrumentation.class"
"$bin/aapt2" link -I "$jar" --manifest "$here/AndroidManifest.xml" -o "$work/unsigned.apk"
(cd "$work/dex" && zip -q -0 ../unsigned.apk classes.dex)
"$bin/zipalign" -f 4 "$work/unsigned.apk" "$work/aligned.apk"
"$bin/apksigner" sign --ks "$key" --ks-key-alias androiddebugkey --ks-pass pass:android \
    --key-pass pass:android --out "$work/vault-test.apk" "$work/aligned.apk"
cert() {
    "$bin/apksigner" verify --print-certs "$1" | sed -n 's/^Signer #[0-9]* certificate SHA-256 digest: //p'
}
stock_cert=$(cert "$apk")
test_cert=$(cert "$work/vault-test.apk")
[[ -n $stock_cert && $stock_cert == "$test_cert" ]] || fail 'stock APK signer does not match test debug key'
printf 'Built %s\n' "$work/vault-test.apk"
[[ $serial != --build-only ]] || exit 0

adb=("$sdk/platform-tools/adb" -s "$serial")
prop() { "${adb[@]}" shell getprop "$1" | tr -d '\r'; }
[[ $("${adb[@]}" get-state) == device ]] || fail 'emulator unavailable'
[[ $(prop ro.kernel.qemu) == 1 || $(prop ro.boot.qemu) == 1 ]] || fail 'emulator property missing'
[[ $(prop ro.hardware) =~ ^(goldfish|ranchu)$ ]] || fail 'unexpected emulator hardware'
"${adb[@]}" install --no-incremental -r "$apk" >/dev/null || fail 'stock APK install failed (no uninstall attempted)'
"${adb[@]}" install --no-incremental -r -t "$work/vault-test.apk" >/dev/null || fail 'test APK install failed'
id=$(od -An -tx1 -N16 /dev/urandom | tr -d ' \n')
for phase in device-write device-read session-write session-read; do
    # Use a new target process; the embedded core otherwise returns its existing runtime.
    "${adb[@]}" shell am force-stop dev.coddy.mobile
    if ! result=$(timeout 120 "${adb[@]}" shell am instrument -w -e id "$id" -e phase "$phase" \
            dev.coddy.mobile.vaulttest/.VaultInstrumentation); then
        fail "$phase did not complete"
    fi
    result=${result//$'\r'/}
    if ! grep -Fxq 'INSTRUMENTATION_RESULT: vault_result=PASS' <<< "$result" ||
            ! grep -Fxq 'INSTRUMENTATION_CODE: -1' <<< "$result"; then
        # Never replay instrumentation stdout or exceptions.
        checkpoint=$(sed -n 's/^INSTRUMENTATION_RESULT: vault_result=FAIL \([a-zA-Z ]\{1,60\}\)$/\1/p' <<< "$result")
        fail "$phase failed${checkpoint:+ ($checkpoint)}"
    fi
    printf 'PASS %s\n' "$phase"
done
printf 'PASS Android vault instrumentation (test root ID %s)\n' "$id"
