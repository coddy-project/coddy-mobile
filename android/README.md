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

On a background worker the host calls `CoddyNative.call` once with the private `filesDir` path and UTF-8 `{"op":"start","key":"<64 lowercase hex>"}`. It validates the returned loopback URL and token, installs a host-only, HttpOnly, SameSite=Strict `coddy_mobile` cookie, then opens the local URL with `?lang=ru` for Russian as the primary device language or `?lang=en` otherwise. No HTML is packaged and no JavaScript interface is exposed. Startup and main-page errors are shown in the app without exposing the token.

JavaScript and DOM storage are enabled for the PWA. File and content access, downloads, WebView file choosers, geolocation, permission requests, additional windows, third-party cookies, and WebView debugging are disabled. The network security configuration permits cleartext only for `127.0.0.1`. Navigation, WebView resource requests, and service worker requests are filtered to the returned HTTP origin and port.

The chat intercepts a user tap on the exact local report link. A non-exported activity opens a fixed GitHub Issues URL in another WebView. GitHub sign-in is required to post a public issue. The WebView allows HTTPS navigation to `github.com` and loads GitHub assets and avatars. It cannot pick files, download attachments or open new windows. On Android 9 and later this activity uses a separate process and WebView data directory and requests cookie and web storage cleanup on open and close. On Android 8 the views share a process and storage; GitHub cookies may persist. Coddy does not inspect the login form or prefill the issue.

**Security limitation:** Android WebView request interception does not cover every network mechanism or subsequent redirect hop. The filters and Android's host-level cleartext policy do not enforce complete exact-origin isolation, including against WebSocket traffic or redirects. Do not rely on this wrapper to prevent external network leakage without additional independently enforced network isolation.

On Android API 30 and newer the host applies combined `systemBars`, `displayCutout`, and `ime` insets as WebView padding and consumes them. The activity uses `adjustResize`; on older Android versions the framework applies its legacy inset behavior.

## JNI and UTF-8

The Java side converts strings to and from UTF-8 byte arrays with `StandardCharsets.UTF_8`; it does not use JNI modified UTF-8. This preserves valid 4-byte UTF-8 sequences such as supplementary-plane emoji.

`jni/coddy_jni.c` copies each byte array into mutable NUL-terminated memory, calls:

```c
char *CoddyCall(char *root, char *request);
```

copies the returned bytes into a Java byte array, and only then releases the returned pointer with libc `free()`. Embedded NUL bytes cannot be represented by this C ABI and are rejected.

## 16 KiB page compatibility

The JNI shim is linked with `-Wl,-z,max-page-size=16384`. Both `libcoddy.so` inputs and `libcoddy_jni.so` are checked for ELF `LOAD` alignment of at least 16 KiB. APK native libraries are stored uncompressed, `android:extractNativeLibs="false"` is set, and the APK is processed with `zipalign -P 16` before signing. Set `REQUIRE_16K=0` only for a diagnostic build with a noncompliant input library.

## Native key, notifications and import

A random 32-byte storage key is encrypted with an AndroidKeyStore AES-GCM key and kept in private app preferences. The host passes it as lowercase hexadecimal in the native start request, not to the WebView. Losing the AndroidKeyStore key makes existing encrypted data inaccessible; uninstalling the app removes its private data and key.

The host polls native status while visible and starts a visible foreground service when it detects an active turn. The service polls for completion, errors, permission requests and questions, and stops when the turn ends, on a polling error, or after ten minutes. Android may still stop the process; a turn beginning immediately before the app is backgrounded can be missed. Notification permission is requested on Android 13 and later. Notifications contain no turn content. Android may restrict foreground services, and special-use foreground services are subject to store policy review.

On touch devices, long-press the web page and select **Import project ZIP** to open the system document picker. This replaces long-press text selection only while the desktop bar is hidden. The host copies at most 20 MiB to private `filesDir/import.zip`, calls native `{"op":"import"}`, displays the returned folder or error, and removes the ZIP. Extraction and validation are performed by the Go core under `project/<folder>`.

### Desktop and Chromebook

The manifest makes touch and emulated touch optional. The activity keeps its WebView across window size and keyboard changes. On PC, desk-mode and non-touch devices the native import bar stays visible. With an exposed hardware keyboard it also appears in multi-window mode or at a width of 960 dp or more. Click **Import ZIP** or press **Ctrl+O** to open the picker. A drop onto the bar accepts one ZIP content URI, releases the temporary grant after import, and uses the same size limit and validation as the picker. No filesystem access is granted to the WebView.

To check keyboard and mouse import, install the smoke APK on a fresh Android 14 desktop emulator with a hardware keyboard and a DocumentsUI picker. Grant notification permission first, then run `python3 tests/android_desktop.py emulator-5576` from the repository root with the emulator's serial. The test enters a draft, opens the picker with Ctrl+O and the mouse, and checks the draft after each cancellation.

For an aligned unsigned development APK (not directly installable until signed):

```sh
SIGNING=unsigned OUT_DIR=/tmp/coddy-unsigned ./build.sh
```

The default `SIGNING=debug` remains suitable for emulator installation.

## Home-screen status widget

Add **Coddy status** from the launcher's widget picker. The widget shows the latest locally observed status as a fixed label and opens the app when tapped. It contains no turn content or credentials. It does not poll independently: the app or foreground service updates it while running, so its last snapshot may be stale after either stops. Before the first successful status poll it asks you to open Coddy.

## Isolated emulator smoke build

Build a dedicated debug APK with `SMOKE=1`; normal builds default to `SMOKE=0`:

```sh
ANDROID_HOME=/path/to/Android/Sdk SMOKE=1 OUT_DIR=/tmp/coddy-smoke ./build.sh
adb install -r /tmp/coddy-smoke/coddy-debug.apk
adb shell pm grant dev.coddy.mobile android.permission.POST_NOTIFICATIONS  # API 33+
adb shell am start -n dev.coddy.mobile/.MainActivity
```

On an emulator whose `Build.FINGERPRINT` contains `sdk_gphone`, `generic` or `emulator`, this build passes `demo:true` in the native start request and uses the private `filesDir/smoke` root for start, status and import. It does not expose a JavaScript interface or use a marker file. On other fingerprints, even a smoke build uses the normal root and does not request demo mode. Use a disposable emulator: the app package and AndroidKeyStore key are shared with normal builds, and installation with `-r` retains app data. Grant notifications before launch to avoid the runtime prompt; on pre-33 emulators omit the grant. Widget snapshots are shared with the app package and can remain stale across build changes.

From the repository root, run `python3 tests/android_smoke.py emulator-5590 --issues` with your emulator serial to check the public warning, load GitHub sign-in inside the app and return to the same answer. This optional check contacts GitHub but never signs in or submits an issue. Omit `--issues` for the offline smoke test.

Debug keystores are generated under each `OUT_DIR`. To replace a previously installed debug build with `adb install -r`, set `DEBUG_KEYSTORE` to the same keystore used for that build, or uninstall the old app first (which deletes its app data).
