#!/usr/bin/env bash
set -euo pipefail

fail() {
    printf 'error: %s\n' "$*" >&2
    exit 1
}

latest_child() {
    find "$1" -mindepth 1 -maxdepth 1 -type d -printf '%f\n' 2>/dev/null | sort -V | tail -n 1
}

SCRIPT_DIR=$(cd -- "$(dirname -- "${BASH_SOURCE[0]}")" && pwd)
PROJECT_ROOT=$(cd -- "$SCRIPT_DIR/.." && pwd)

SDK_ROOT=${ANDROID_HOME:-${ANDROID_SDK_ROOT:-$HOME/Android/Sdk}}
CODDY_CORE_DIR=${CODDY_CORE_DIR:-$PROJECT_ROOT/build/android}
MIN_API=${MIN_API:-26}
TARGET_API=${TARGET_API:-36}
REQUIRE_16K=${REQUIRE_16K:-1}
SMOKE=${SMOKE:-0}
BUILD_FORMAT=${BUILD_FORMAT:-apk}
[[ $BUILD_FORMAT == apk || $BUILD_FORMAT == aab ]] || fail "BUILD_FORMAT must be apk or aab"
if [[ -n ${VERSION_NAME:-} || -n ${VERSION_CODE:-} || $BUILD_FORMAT == aab ]]; then
    [[ ${VERSION_NAME:-} =~ ^(0|[1-9][0-9]*)\.(0|[1-9][0-9]*)\.(0|[1-9][0-9]*)$ ]] || fail "VERSION_NAME must be X.Y.Z"
    [[ ${VERSION_CODE:-} =~ ^[1-9][0-9]*$ ]] || fail "VERSION_CODE must be a positive integer"
    (( ${#VERSION_CODE} <= 10 )) || fail "VERSION_CODE exceeds Play limit"
    (( VERSION_CODE <= 2100000000 )) || fail "VERSION_CODE exceeds Play limit"
fi
if [[ $BUILD_FORMAT == aab ]]; then
    [[ $SMOKE == 0 ]] || fail "SMOKE is forbidden for AAB"
    [[ $REQUIRE_16K == 1 ]] || fail "AAB requires 16 KiB-compatible libraries"
    [[ ${SIGNING:-} == unsigned || ${SIGNING:-} == upload ]] || fail "AAB requires explicit SIGNING=unsigned or SIGNING=upload"
    [[ -f ${BUNDLETOOL_JAR:-} ]] || fail "BUNDLETOOL_JAR must point to bundletool jar"
fi
[[ $SMOKE == 0 || $SMOKE == 1 ]] || fail "SMOKE must be 0 or 1"

read -r -a ABI_LIST <<< "${ABIS:-arm64-v8a x86_64}"

[[ -d $SDK_ROOT ]] || fail "Android SDK not found: $SDK_ROOT"
[[ -d $CODDY_CORE_DIR ]] || fail "libcoddy directory not found: $CODDY_CORE_DIR"
command -v python3 >/dev/null 2>&1 || fail "python3 is required"
SIGNING=${SIGNING:-debug}
[[ $SIGNING == debug || $SIGNING == unsigned || ( $BUILD_FORMAT == aab && $SIGNING == upload ) ]] || fail "invalid SIGNING for build format"
if [[ $SIGNING == debug ]]; then command -v keytool >/dev/null 2>&1 || fail "keytool is required"; fi

if [[ -z ${BUILD_TOOLS_DIR:-} ]]; then
    version=$(latest_child "$SDK_ROOT/build-tools")
    [[ -n $version ]] || fail "no build-tools found under $SDK_ROOT/build-tools"
    BUILD_TOOLS_DIR=$SDK_ROOT/build-tools/$version
fi
if [[ -z ${ANDROID_PLATFORM_DIR:-} ]]; then
    version=$(latest_child "$SDK_ROOT/platforms")
    [[ -n $version ]] || fail "no platform found under $SDK_ROOT/platforms"
    ANDROID_PLATFORM_DIR=$SDK_ROOT/platforms/$version
fi
if [[ -z ${ANDROID_NDK_DIR:-} ]]; then
    version=$(latest_child "$SDK_ROOT/ndk")
    [[ -n $version ]] || fail "no NDK found under $SDK_ROOT/ndk"
    ANDROID_NDK_DIR=$SDK_ROOT/ndk/$version
fi

ANDROID_JAR=$ANDROID_PLATFORM_DIR/android.jar
AAPT2=$BUILD_TOOLS_DIR/aapt2
D8=$BUILD_TOOLS_DIR/d8
ZIPALIGN=$BUILD_TOOLS_DIR/zipalign
APKSIGNER=$BUILD_TOOLS_DIR/apksigner
NDK_HOST_TAG=${ANDROID_NDK_HOST_TAG:-linux-x86_64}
NDK_BIN=$ANDROID_NDK_DIR/toolchains/llvm/prebuilt/$NDK_HOST_TAG/bin
LLVM_READELF=$NDK_BIN/llvm-readelf

[[ -f $ANDROID_JAR ]] || fail "android.jar not found: $ANDROID_JAR"
[[ -x $AAPT2 ]] || fail "aapt2 not executable: $AAPT2"
[[ -x $D8 ]] || fail "d8 not executable: $D8"
[[ -x $ZIPALIGN ]] || fail "zipalign not executable: $ZIPALIGN"
[[ -x $APKSIGNER ]] || fail "apksigner not executable: $APKSIGNER"
[[ -x $LLVM_READELF ]] || fail "llvm-readelf not executable: $LLVM_READELF"

if command -v javac >/dev/null 2>&1; then
    JAVAC=(javac)
else
    JAVA_BIN=$(command -v java || true)
    if [[ -n ${JAVA_HOME:-} && -x $JAVA_HOME/bin/java ]]; then
        JAVA_BIN=$JAVA_HOME/bin/java
    fi
    [[ -n $JAVA_BIN ]] || fail "java is required"
    "$JAVA_BIN" -m jdk.compiler/com.sun.tools.javac.Main -version >/dev/null 2>&1 \
        || fail "javac or the jdk.compiler module is required"
    JAVAC=("$JAVA_BIN" -m jdk.compiler/com.sun.tools.javac.Main)
fi

clang_for_abi() {
    case "$1" in
        arm64-v8a) printf '%s\n' "$NDK_BIN/aarch64-linux-android${MIN_API}-clang" ;;
        x86_64) printf '%s\n' "$NDK_BIN/x86_64-linux-android${MIN_API}-clang" ;;
        *) return 1 ;;
    esac
}

check_elf_16k() {
    local file=$1
    local alignment value loads=0 bad=0
    while IFS= read -r alignment; do
        [[ -n $alignment ]] || continue
        loads=$((loads + 1))
        value=$((16#${alignment#0x}))
        if (( value < 16384 )); then
            bad=1
        fi
    done < <("$LLVM_READELF" -lW "$file" 2>/dev/null | awk '$1 == "LOAD" {print $NF}')

    (( loads > 0 )) || fail "cannot inspect ELF LOAD segments: $file"
    if (( bad != 0 )); then
        if [[ $REQUIRE_16K == 1 ]]; then
            fail "$file is not linked for 16 KiB pages; rebuild it with -Wl,-z,max-page-size=16384"
        fi
        printf 'warning: %s is not linked for 16 KiB pages\n' "$file" >&2
    fi
}

for abi in "${ABI_LIST[@]}"; do
    core=$CODDY_CORE_DIR/$abi/libcoddy.so
    [[ -f $core ]] || fail "missing core library: $core"
    check_elf_16k "$core"
done

PROJECT_KEY=$(printf '%s' "$SCRIPT_DIR" | sha256sum | awk '{print substr($1, 1, 12)}')
if [[ $BUILD_FORMAT == aab ]]; then
    OUT_ROOT=${OUT_DIR:-$PROJECT_ROOT/build/aab-release}
else
    OUT_ROOT=${OUT_DIR:-${TMPDIR:-/tmp}/coddy-mobile-android-$PROJECT_KEY}
fi
WORK_DIR=$OUT_ROOT/work
APK_OUT=$OUT_ROOT/coddy-debug.apk
KEYSTORE=${DEBUG_KEYSTORE:-$OUT_ROOT/debug.keystore}

rm -rf "$WORK_DIR"
mkdir -p "$WORK_DIR/classes" "$WORK_DIR/dex" "$WORK_DIR/native" "$WORK_DIR/generated/dev/coddy/mobile" "$OUT_ROOT"
if [[ $SMOKE == 1 ]]; then smoke_value=true; else smoke_value=false; fi
agent_revision=${CODDY_AGENT_SHA:-}
[[ -z $agent_revision || $agent_revision =~ ^[0-9a-f]{40}$ ]] || fail "CODDY_AGENT_SHA must be a full lowercase commit SHA"
printf 'package dev.coddy.mobile; final class BuildOptions { static final boolean SMOKE = %s; static final String AGENT_REVISION = "%s"; }\n' \
    "$smoke_value" "$agent_revision" > "$WORK_DIR/generated/dev/coddy/mobile/BuildOptions.java"

printf '%s\n' "[1/6] Compiling resources and linking manifest"
"$AAPT2" compile --dir "$SCRIPT_DIR/res" -o "$WORK_DIR/resources.zip"
LINK_OPTIONS=(--debug-mode)
LINK_MANIFEST=$SCRIPT_DIR/AndroidManifest.xml
if [[ -n ${VERSION_NAME:-} ]]; then
    LINK_MANIFEST=$WORK_DIR/AndroidManifest.xml
    python3 - "$SCRIPT_DIR/AndroidManifest.xml" "$LINK_MANIFEST" "$VERSION_CODE" "$VERSION_NAME" <<'PYXML'
import sys
import xml.etree.ElementTree as ET
ET.register_namespace('android', 'http://schemas.android.com/apk/res/android')
tree = ET.parse(sys.argv[1])
ns = '{http://schemas.android.com/apk/res/android}'
tree.getroot().set(ns + 'versionCode', sys.argv[3])
tree.getroot().set(ns + 'versionName', sys.argv[4])
tree.write(sys.argv[2], encoding='utf-8', xml_declaration=True)
PYXML
    LINK_OPTIONS=()
fi
if [[ $BUILD_FORMAT == aab ]]; then LINK_OPTIONS=(--proto-format); fi
"$AAPT2" link \
    -o "$WORK_DIR/base.apk" \
    -I "$ANDROID_JAR" \
    --manifest "$LINK_MANIFEST" \
    --java "$WORK_DIR/generated" \
    --min-sdk-version "$MIN_API" \
    --target-sdk-version "$TARGET_API" \
    "${LINK_OPTIONS[@]}" \
    "$WORK_DIR/resources.zip"

printf '%s\n' "[2/6] Compiling Java"
mapfile -t JAVA_SOURCES < <(find "$SCRIPT_DIR/src" -type f -name '*.java' | LC_ALL=C sort)
(( ${#JAVA_SOURCES[@]} > 0 )) || fail "no Java sources found"
"${JAVAC[@]}" \
    -encoding UTF-8 \
    -source 8 \
    -target 8 \
    -classpath "$ANDROID_JAR" \
    -Xlint:-options \
    -d "$WORK_DIR/classes" \
    "${JAVA_SOURCES[@]}" "$WORK_DIR/generated/dev/coddy/mobile/BuildOptions.java" \
    "$WORK_DIR/generated/dev/coddy/mobile/R.java"

printf '%s\n' "[3/6] Dexing"
mapfile -t CLASS_FILES < <(find "$WORK_DIR/classes" -type f -name '*.class' | LC_ALL=C sort)
"$D8" \
    --min-api "$MIN_API" \
    --lib "$ANDROID_JAR" \
    --output "$WORK_DIR/dex" \
    "${CLASS_FILES[@]}"

printf '%s\n' "[4/6] Compiling JNI shim for both ABIs"
for abi in "${ABI_LIST[@]}"; do
    clang=$(clang_for_abi "$abi") || fail "unsupported ABI: $abi"
    [[ -x $clang ]] || fail "NDK clang not executable for $abi: $clang"

    abi_dir=$WORK_DIR/native/$abi
    mkdir -p "$abi_dir"
    cp "$CODDY_CORE_DIR/$abi/libcoddy.so" "$abi_dir/libcoddy.so"

    "$clang" \
        -fPIC -g "-ffile-prefix-map=$PROJECT_ROOT=." \
        -O2 \
        -Wall \
        -Wextra \
        -Werror \
        -c "$SCRIPT_DIR/jni/coddy_jni.c" \
        -o "$abi_dir/coddy_jni.o"

    "$clang" \
        -shared \
        -Wl,--build-id=sha1,-soname,libcoddy_jni.so \
        -Wl,-z,max-page-size=16384 \
        -Wl,--no-undefined \
        -o "$abi_dir/libcoddy_jni.so" \
        "$abi_dir/coddy_jni.o" \
        -L"$CODDY_CORE_DIR/$abi" \
        -lcoddy

    rm -f "$abi_dir/coddy_jni.o"
done

if [[ ${NATIVE_SYMBOLS:-0} == 1 ]]; then
    python3 "$SCRIPT_DIR/native-symbols.py" "$NDK_BIN" "$WORK_DIR" "$OUT_ROOT/coddy-native-debug-symbols.zip"
else
    "$NDK_BIN/llvm-strip" --strip-unneeded "$WORK_DIR"/native/*/*.so
fi
for lib in "$WORK_DIR"/native/*/*.so; do check_elf_16k "$lib"; done

if [[ $BUILD_FORMAT == aab ]]; then
    export WORK_DIR OUT_ROOT SIGNING BUNDLETOOL_JAR
    exec "$SCRIPT_DIR/build-aab.sh"
fi

printf '%s\n' "[5/6] Packaging uncompressed native libraries and aligning for 16 KiB"
cp "$WORK_DIR/base.apk" "$WORK_DIR/unsigned-unaligned.apk"
python3 - "$WORK_DIR/unsigned-unaligned.apk" "$WORK_DIR/dex/classes.dex" "$WORK_DIR/native" <<'PY'
from pathlib import Path
from zipfile import ZIP_DEFLATED, ZIP_STORED, ZipFile
import sys

apk = Path(sys.argv[1])
dex = Path(sys.argv[2])
native = Path(sys.argv[3])

with ZipFile(apk, "a") as archive:
    archive.write(dex, "classes.dex", compress_type=ZIP_DEFLATED)
    for library in sorted(native.rglob("*.so")):
        relative = library.relative_to(native).as_posix()
        archive.write(library, "lib/" + relative, compress_type=ZIP_STORED)
PY

"$ZIPALIGN" -f -P 16 4 "$WORK_DIR/unsigned-unaligned.apk" "$WORK_DIR/unsigned.apk"
"$ZIPALIGN" -c -P 16 4 "$WORK_DIR/unsigned.apk"

if [[ $SIGNING == unsigned ]]; then
    APK_OUT=$OUT_ROOT/coddy-unsigned.apk
    cp "$WORK_DIR/unsigned.apk" "$APK_OUT"
    printf 'APK: %s\n' "$APK_OUT"
    exit 0
fi

printf '%s\n' "[6/6] Debug signing"
if [[ ! -f $KEYSTORE ]]; then
    mkdir -p "$(dirname "$KEYSTORE")"
    keytool -genkeypair \
        -keystore "$KEYSTORE" \
        -storetype PKCS12 \
        -alias androiddebugkey \
        -storepass android \
        -keypass android \
        -keyalg RSA \
        -keysize 2048 \
        -validity 10000 \
        -dname "CN=Android Debug,O=Android,C=US" \
        >/dev/null 2>&1
fi

rm -f "$APK_OUT"
"$APKSIGNER" sign \
    --ks "$KEYSTORE" \
    --ks-key-alias androiddebugkey \
    --ks-pass pass:android \
    --key-pass pass:android \
    --out "$APK_OUT" \
    "$WORK_DIR/unsigned.apk"
"$APKSIGNER" verify --verbose "$APK_OUT" >/dev/null

printf 'APK: %s\n' "$APK_OUT"
printf 'Size: %s bytes\n' "$(stat -c '%s' "$APK_OUT")"
