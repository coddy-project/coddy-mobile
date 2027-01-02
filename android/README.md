# Coddy Mobile Android host

Android wrapper for the local Coddy PWA. It has no Gradle dependency and is built directly with the Android SDK and NDK.

## Inputs

Relative to this directory:

- `../build/android/arm64-v8a/libcoddy.so` is the arm64 core;
- `../build/android/x86_64/libcoddy.so` is the x86_64 core.

## Build

```sh
cd android
ANDROID_HOME="$HOME/Android/Sdk" ./build.sh
```

The script uses `javac` when available and otherwise invokes the `jdk.compiler` module of the installed Java runtime. It does not download anything. Sources, intermediates, the debug keystore, and the APK are kept outside the repository in:

```text
/tmp/coddy-mobile-android-<project-hash>/
```

The final artifact is printed by the script and is normally:

```text
/tmp/coddy-mobile-android-<project-hash>/coddy-debug.apk
```

Install it with:

```sh
adb install -r /tmp/coddy-mobile-android-<project-hash>/coddy-debug.apk
```

Useful overrides:

```sh
CODDY_CORE_DIR=/path/build/android \
OUT_DIR=/tmp/coddy-apk \
ANDROID_HOME="$HOME/Android/Sdk" \
./build.sh
```

`ABIS`, `MIN_API`, `TARGET_API`, `DEBUG_KEYSTORE`, `ANDROID_NDK_DIR`, `BUILD_TOOLS_DIR`, and `ANDROID_PLATFORM_DIR` can also be overridden. The defaults are `arm64-v8a x86_64`, API 26, and API 36.

## Runtime contract

Android uses JNI to start the same `cmd/coddy` server as iOS, with the `http,ui,scheduler,memory,gateway,swarm,metrics,browser,desktop,computeruse` build tags. It serves the stock SPA and uses normal provider authentication and configuration. The stock host requires an explicit session or device store before loading `config.yaml`. The latter uses Android Keystore to wrap a random data key. Provider keys and configured remote tokens appear in YAML only as opaque references. Supported web sign-in opens an external HTTPS browser. Do not infer encryption, isolation, background execution or support for every desktop OS feature from this profile.

Only the Android emulator smoke profile uses the older mobile engine (`mobileprobe`). Its settings, restrictions and host integration differ from the stock profile; see [architecture](../docs/architecture.md).

## Remote agent

The stock UI can connect to a direct remote agent through **Environment > Connect to**. HTTPS requires an Android-trusted certificate; HTTP is limited to a phone loopback address used for an SSH local forward. A native confirmation is required per activity. The WebView uses a protected same-origin route. The embedded agent adds the bearer at the approved destination. Disconnect stops monitoring. Forget removes local records; revoke the token at the server. For configuration, an SSH example and security limitations, see [usage](../docs/usage.md#connect-to-a-remote-agent-on-android) and [architecture](../docs/architecture.md#web-hosts-and-platform-restrictions).

After Android observes an active turn, choose **Monitor in background** to watch the selected agent for up to 10 minutes. **Stop monitoring** ends only the watch. See [notification permissions and limits](../docs/usage.md#background-work-and-notifications). The native client calls `GET /coddy/attention` with the token resolved for the approved route. It does not forward cookies, follow redirects, or put credentials in service intents. The endpoint supplies only an activity flag, revision and generic event. Opening a connection does not announce a prior completion or failure. An agent without the endpoint still works in the UI, but cannot provide remote turn notifications. The Android status widget remains local. For the embedded agent, supported cores provide local wake hints while the main screen is visible or a background watch is running. Android reads a fresh status snapshot after subscribing and after hints; the widget keeps the time of its last published local snapshot, not a live heartbeat. Older cores and remote agents retain status polling.

## JNI and UTF-8

The Java side converts strings to and from UTF-8 byte arrays with `StandardCharsets.UTF_8`; it does not use JNI modified UTF-8. This preserves valid 4-byte UTF-8 sequences such as supplementary-plane emoji.

`jni/coddy_jni.c` copies each byte array into mutable NUL-terminated memory, calls:

```c
char *CoddyCall(char *root, char *request);
```

copies the returned bytes into a Java byte array, and only then releases the returned pointer with libc `free()`. Embedded NUL bytes cannot be represented by this C ABI and are rejected.

## 16 KiB page compatibility

The JNI shim is linked with `-Wl,-z,max-page-size=16384`. Both `libcoddy.so` inputs and `libcoddy_jni.so` are checked for ELF `LOAD` alignment of at least 16 KiB. APK native libraries are stored uncompressed, `android:extractNativeLibs="false"` is set, and the APK is processed with `zipalign -P 16` before signing. Set `REQUIRE_16K=0` only for a diagnostic build with a noncompliant input library.

## ZIP transfer

The stock app shows **Import ZIP** in the native toolbar on phones and larger screens. The shared UI also offers **History filter > Import project** and **Export project** from the project or folder heading **⋮** menu. **Ctrl+O** opens the same PWA dialog; a ZIP dropped on the bar preselects the file without uploading. The PWA shows the owner before upload. Its ZIP-only input uses Android's scoped document picker. Exports use the system create-document picker and resolve after the copy completes. See [ZIP transfer](../docs/usage.md#import-or-save-a-zip).

## Prototype host features

The prototype host has ZIP import, status polling and notification code. These are not a guarantee of corresponding stock Android behavior. Test the actual profile and device before relying on any platform integration.

For an aligned unsigned development APK (not directly installable until signed):

```sh
SIGNING=unsigned OUT_DIR=/tmp/coddy-unsigned ./build.sh
```

The default `SIGNING=debug` remains suitable for emulator installation.

## Isolated emulator smoke build

Build a dedicated debug APK with `SMOKE=1`; normal builds default to `SMOKE=0`:

```sh
cd ..
export ANDROID_HOME=/path/to/Android/Sdk
export SOURCE=$(SMOKE=1 CODDY_MOBILE_TARGET=prototype ./stage.sh)
SMOKE=1 ./build-core.sh android
SMOKE=1 OUT_DIR=/tmp/coddy-smoke ./android/build.sh
adb install -r /tmp/coddy-smoke/coddy-debug.apk
adb shell pm grant dev.coddy.mobile android.permission.POST_NOTIFICATIONS  # API 33+
adb shell am start -n dev.coddy.mobile/.MainActivity
```

Unset `SOURCE` before building the stock Android profile again. On an emulator whose `Build.FINGERPRINT` contains `sdk_gphone`, `generic` or `emulator`, this build passes `demo:true` in the native start request and uses the private `filesDir/smoke` root for start, status and import. It does not expose a JavaScript interface or use a marker file. On other fingerprints, even a smoke build uses the normal root and does not request demo mode. Use a disposable emulator: the app package is shared with normal builds, and installation with `-r` retains app data. The permission grant is optional for chat and unnecessary before API 33. To test the permission flow, omit it. Widget snapshots are shared with the app package and can remain stale across build changes.

From the repository root, run `python3 tests/android_smoke.py emulator-5590 --issues` with your emulator serial to check the public warning, load GitHub sign-in inside the app and return to the same answer. This optional check contacts GitHub but never signs in or submits an issue. Omit `--issues` for the offline smoke test.

Debug keystores are generated under each `OUT_DIR`. To replace a previously installed debug build with `adb install -r`, set `DEBUG_KEYSTORE` to the same keystore used for that build, or uninstall the old app first (which deletes its app data).
