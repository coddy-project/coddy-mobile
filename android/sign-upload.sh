#!/usr/bin/env bash
# This step has the upload secrets but no GitHub token. Never print keytool output.
set -euo pipefail
umask 077
: "${ANDROID_UPLOAD_KEYSTORE:?}" "${ANDROID_KEYSTORE_PASSWORD:?}" "${ANDROID_KEY_PASSWORD:?}"
: "${ANDROID_KEY_ALIAS:?}" "${ANDROID_UPLOAD_CERT_SHA256:?}"
[[ $ANDROID_UPLOAD_CERT_SHA256 =~ ^[0-9A-F]{64}$ && $ANDROID_KEY_ALIAS =~ ^[a-zA-Z0-9_-]+$ ]]
work=$(mktemp -d "${RUNNER_TEMP:?}/sign.XXXXXXXX")
trap 'rm -rf -- "$work"' EXIT
key=$work/upload.p12
printf '%s' "$ANDROID_UPLOAD_KEYSTORE" | base64 --decode >"$key"
unset ANDROID_UPLOAD_KEYSTORE
store=(-keystore "$key" -storetype PKCS12 -storepass:env ANDROID_KEYSTORE_PASSWORD)
keytool -exportcert "${store[@]}" -alias "$ANDROID_KEY_ALIAS" >"$work/cert.der"
actual=$(sha256sum "$work/cert.der" | cut -d' ' -f1)
[[ ${actual^^} == "$ANDROID_UPLOAD_CERT_SHA256" ]] || { echo 'Upload key fingerprint mismatch' >&2; exit 1; }
signer=(java -m jdk.jartool/sun.security.tools.jarsigner.Main)
if [[ ! -e signed.aab ]]; then
    "${signer[@]}" "${store[@]}" -keypass:env ANDROID_KEY_PASSWORD -digestalg SHA-256 \
        -sigalg SHA256withRSA -signedjar signed.aab unsigned.aab "$ANDROID_KEY_ALIAS"
fi
unset ANDROID_KEY_PASSWORD
"${signer[@]}" -verify -strict "${store[@]}" signed.aab "$ANDROID_KEY_ALIAS"
unset ANDROID_KEYSTORE_PASSWORD
keytool -printcert -jarfile signed.aab -rfc | openssl x509 -outform DER >"$work/signer.der"
cmp "$work/cert.der" "$work/signer.der"
