# Android Play release bundle

## Play upload signing in GitHub Actions

Download `coddy-mobile-android-X.Y.Z.aab` and its `.aab.sha256` file from the [mobile release](https://github.com/coddy-project/coddy-mobile/releases). Check the digest with `sha256sum -c coddy-mobile-android-X.Y.Z.aab.sha256`. For a manual upload, use that AAB, not the `-unsigned.aab` or the APK. Google signs the APKs delivered to users with the app signing key. The upload key only authenticates bundles sent to Play.

The Android publisher dispatches [Sign Android upload bundle](../.github/workflows/play-upload.yaml) on `main` without waiting for iOS. It checks the release tags and original Actions artifact, validates the application ID, version and debug flag, signs with `jarsigner`, verifies the signature and certificate, and checks that the bundle payload did not change. The signing run has its own status. To sign an existing release or complete a partial upload without overwriting existing files, run this while the original Actions artifact is available (14 days):

```sh
gh workflow run play-upload.yaml -R coddy-project/coddy-mobile --ref main -f tag=X.Y.Z -f rollout_internal=false
```

The command above signs only. For automatic rollout to testers, follow [Google Play Internal testing](play-internal.md).

Keep the `play-upload` GitHub environment restricted to the `main` branch. In that environment set the secrets `ANDROID_UPLOAD_KEYSTORE` (base64 PKCS#12), `ANDROID_KEYSTORE_PASSWORD`, `ANDROID_KEY_ALIAS` and `ANDROID_KEY_PASSWORD`, plus the variable `ANDROID_UPLOAD_CERT_SHA256` (64 uppercase hex digits, no separators). Verify the fingerprint against the original public upload certificate. Only the signing step receives the secrets. Keep a separate encrypted keystore backup and store the password in a password manager. Neither the keystore nor passwords belong in Git, build artifacts or logs.

## Native crash reports

CI builds the Go core and JNI shim with debug information and a GNU build ID for each ABI. The packager extracts the symbols before stripping the runtime libraries and checks that the build IDs still match. The AAB carries the `.so.dbg` files in `BUNDLE-METADATA/com.android.tools.build.debugsymbols/`, outside the APKs installed on devices. The APKs and bundle use the same symbol sets.

If Play requests a separate file, download `coddy-mobile-android-X.Y.Z-native-debug-symbols.zip` from the **same release** and check it against the Android `SHA256SUMS`. In Play Console, open **Test and release > Latest releases and bundles**, select the version code, then **Downloads > Assets** and upload the ZIP under native debug symbols. Never use a later build's symbols for an earlier release. D8 runs without R8 or ProGuard, so there is no Java mapping file.

For a local build, rerun `./build-core.sh android` and set `NATIVE_SYMBOLS=1` when running `android/build.sh`. The output directory will contain `coddy-native-debug-symbols.zip` alongside the package. Pass `--symbols path/to/coddy-native-debug-symbols.zip` to the packaging check below to compare the archive with the bundle metadata.

## Local build and signing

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
