#!/usr/bin/env bash
set -euo pipefail
export LC_ALL=C

fail() { printf 'error: %s\n' "$*" >&2; exit 1; }
: "${WORK_DIR:?}" "${OUT_ROOT:?}" "${BUNDLETOOL_JAR:?}" "${SIGNING:?}"
command -v java >/dev/null || fail 'java is required'
java_opts=()
if [[ -n ${TMPDIR:-} ]]; then java_opts+=("-Djava.io.tmpdir=$TMPDIR"); fi

python3 - "$WORK_DIR" <<'PY'
from pathlib import Path
from zipfile import ZipFile, ZIP_DEFLATED
import sys
work = Path(sys.argv[1])
with ZipFile(work / 'base.apk') as source, ZipFile(work / 'base-module.zip', 'w', ZIP_DEFLATED) as dest:
    for item in source.infolist():
        if item.is_dir():
            continue
        name = 'manifest/AndroidManifest.xml' if item.filename == 'AndroidManifest.xml' else item.filename
        dest.writestr(name, source.read(item))
    for dex in sorted((work / 'dex').glob('*.dex')):
        dest.write(dex, 'dex/' + dex.name)
    for library in sorted((work / 'native').rglob('*.so')):
        dest.write(library, 'lib/' + library.relative_to(work / 'native').as_posix())
PY
cat > "$WORK_DIR/bundle-config.json" <<'JSON'
{"optimizations":{"uncompressNativeLibraries":{"enabled":true,"alignment":"PAGE_ALIGNMENT_16K"}}}
JSON
output=$OUT_ROOT/coddy-unsigned.aab
rm -f "$output"
metadata=()
if [[ ${NATIVE_SYMBOLS:-0} == 1 ]]; then
    for debug in "$WORK_DIR"/symbols/*/*.so.dbg; do
        relative=${debug#"$WORK_DIR/symbols/"}
        metadata+=("--metadata-file=com.android.tools.build.debugsymbols/$relative:$debug")
    done
fi
java "${java_opts[@]}" -jar "$BUNDLETOOL_JAR" build-bundle "${metadata[@]}" --modules="$WORK_DIR/base-module.zip" --config="$WORK_DIR/bundle-config.json" --output="$output"
java "${java_opts[@]}" -jar "$BUNDLETOOL_JAR" validate --bundle="$output"
java "${java_opts[@]}" -jar "$BUNDLETOOL_JAR" dump manifest --bundle="$output" > "$WORK_DIR/release-manifest.xml"
python3 - "$WORK_DIR/release-manifest.xml" <<'PYXML'
import sys
import xml.etree.ElementTree as ET
app = ET.parse(sys.argv[1]).getroot().find('application')
key = '{http://schemas.android.com/apk/res/android}debuggable'
if app is None or app.get(key, 'false') != 'false':
    sys.exit('error: release manifest must not be debuggable')
PYXML
if [[ $SIGNING == upload ]]; then
    [[ -f ${UPLOAD_KEYSTORE:-} && -n ${UPLOAD_KEY_ALIAS:-} && -n ${UPLOAD_CERT_SHA256:-} ]] || fail 'UPLOAD_KEYSTORE, UPLOAD_KEY_ALIAS and UPLOAD_CERT_SHA256 are required'
    [[ -t 0 ]] || fail 'upload signing requires an interactive terminal for password prompts'
    expected=${UPLOAD_CERT_SHA256//:/}
    expected=${expected^^}
    [[ $expected =~ ^[0-9A-F]{64}$ ]] || fail 'UPLOAD_CERT_SHA256 must be a SHA-256 certificate fingerprint'
    if command -v jarsigner >/dev/null 2>&1; then signer=(jarsigner); else signer=(java -m jdk.jartool/sun.security.tools.jarsigner.Main); fi
    signed=$OUT_ROOT/coddy-upload.aab
    [[ ! -e $signed ]] || fail "refusing to overwrite $signed"
    trap 'rm -f "$signed"' EXIT
    "${signer[@]}" -keystore "$UPLOAD_KEYSTORE" -signedjar "$signed" "$output" "$UPLOAD_KEY_ALIAS"
    "${signer[@]}" -verify "$signed"
    actual=$(keytool -printcert -jarfile "$signed" | sed -n 's/^[[:space:]]*SHA256: //p' | head -n 1 | tr -d ':' | tr '[:lower:]' '[:upper:]')
    if [[ $actual != "$expected" ]]; then rm -f "$signed"; fail 'signed certificate fingerprint does not match UPLOAD_CERT_SHA256'; fi
    java "${java_opts[@]}" -jar "$BUNDLETOOL_JAR" validate --bundle="$signed"
    output=$signed
    trap - EXIT
fi
printf 'AAB: %s\n' "$output"
