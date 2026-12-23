# Android Play release bundle

This build consumes the existing `build/android/{arm64-v8a,x86_64}/libcoddy.so` files. It does not rebuild the core. Use a current Android SDK, NDK, JDK with `jdk.compiler` and `jdk.jartool`, Python 3, and an independently obtained and verified bundletool 1.18.2 or newer. Keep the upload keystore outside the checkout. The bundletool download is not part of the build; verify its provenance and checksum before use.

From the worktree root, make a scratch directory and set the tool paths:

```sh
mkdir -p "$PWD/build/aab-tmp"
export TMPDIR="$PWD/build/aab-tmp"
export ANDROID_HOME="$HOME/Android/Sdk"
export BUNDLETOOL_JAR="$PWD/build/aab-tmp/bundletool.jar"
```

Set `BUNDLETOOL_JAR` to the verified bundletool jar. Build an unsigned bundle, changing both version values for the release. Play requires a new increasing version code for each upload.

```sh
BUILD_FORMAT=aab SIGNING=unsigned VERSION_CODE=1 VERSION_NAME=0.1.0 \
  OUT_DIR="$PWD/build/aab-unsigned" android/build.sh
java -jar "$BUNDLETOOL_JAR" validate --bundle="$PWD/build/aab-unsigned/coddy-unsigned.aab"
```

For upload signing, independently verify the SHA-256 fingerprint of the intended Play upload certificate, then enter the keystore and key passwords at the interactive `jarsigner` prompts. The fingerprint is public and is not a password. Do not pass passwords in environment variables or command arguments. No key is created by the release build.

```sh
BUILD_FORMAT=aab SIGNING=upload VERSION_CODE=1 VERSION_NAME=0.1.0 \
  UPLOAD_KEYSTORE=/secure/path/upload.p12 UPLOAD_KEY_ALIAS=upload \
  UPLOAD_CERT_SHA256=REPLACE_WITH_VERIFIED_CERTIFICATE_SHA256 \
  OUT_DIR="$PWD/build/aab-upload" android/build.sh
java -jar "$BUNDLETOOL_JAR" validate --bundle="$PWD/build/aab-upload/coddy-upload.aab"
java -m jdk.jartool/sun.security.tools.jarsigner.Main -verify -verbose -certs "$PWD/build/aab-upload/coddy-upload.aab"
keytool -printcert -jarfile "$PWD/build/aab-upload/coddy-upload.aab"
```

The helper verifies the signature and checks the signed certificate fingerprint against `UPLOAD_CERT_SHA256`. It refuses to overwrite an existing signed output. The fingerprint check confirms the key chosen by the operator, not Play Console enrollment or ownership. Upload only the signed AAB. Unsigned output is available for a separate, controlled signing process; use `jarsigner`, not `apksigner`, for AAB signing. Verify its signature, fingerprint and bundletool validation after external signing.

Run the packaging checks on the unsigned AAB. The test generates a disposable key and deletes it with its temporary directory; it must never be used for Play upload.

```sh
TMPDIR="$PWD/build/aab-tmp" python3 tests/android_aab.py \
  build/aab-unsigned/coddy-unsigned.aab --bundletool "$BUNDLETOOL_JAR" \
  --build-tools "$ANDROID_HOME/build-tools/37.0.0" --version-code 1 --version-name 0.1.0
java -jar "$BUNDLETOOL_JAR" dump manifest --bundle=build/aab-unsigned/coddy-unsigned.aab
java -jar "$BUNDLETOOL_JAR" dump config --bundle=build/aab-unsigned/coddy-unsigned.aab
```

Change the build-tools path to an installed version supporting `zipalign -P 16`. The release build checks ELF `LOAD` alignment of all input and JNI libraries and refuses `REQUIRE_16K=0`; bundletool config requests 16 KiB native library alignment. The packaging test validates a generated universal APK's uncompressed libraries and ZIP alignment. This does not substitute for testing on a 16 KiB Android device or emulator. Review the rebuilt core, app behavior, and Play pre-launch results before publishing.

The manifest retains `FOREGROUND_SERVICE_SPECIAL_USE` and the `specialUse` service declaration. Play policy requires a truthful special-use declaration and may reject the use case; review the service behavior, foreground-service type, Play Console declaration and any alternative types against current policy before submission. This build does not claim policy approval. APK debug and smoke builds continue to use the existing default flow; AAB rejects smoke and debug signing.
