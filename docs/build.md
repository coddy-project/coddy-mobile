# Build and test

These instructions build the shared Android and iOS profile from source. Run commands from the repository root unless a command changes directory. See the [Android host guide](../android/README.md) and [iOS host guide](../ios/README.md) for platform details.

## Source and prerequisites

Install Go 1.27.5, Node.js 26 with npm, Git, Bash and `patch`. Run `./stage.sh --print-revision` to see which agent commit you need, even before cloning the agent. Set `CODDY_AGENT` to the absolute path of a local coddy-agent Git checkout containing that commit. Staging exports the selected revision without modifying the checkout, installs UI dependencies with `npm ci` and builds the UI. Dependency downloads can require network access.

The default `stock` profile builds both apps from `mobile-core/` and the upstream `cmd/coddy`. Use an agent revision with the `credentials` package, protected remote routes and `sdk/providertransport`. Stock staging rejects revisions without the provider transport SDK. The `prototype` profile applies `mobile.patch` to the older onboarding UI and stages `engine/` as `mobileprobe`. Select a profile with `CODDY_MOBILE_TARGET=stock` or `CODDY_MOBILE_TARGET=prototype`. `SMOKE=1` always selects the prototype. Run `SMOKE=1 ./stage.sh --print-revision` to see its separate pin. An explicit `CODDY_AGENT_SHA` overrides the pin in either profile.

The stock pin is coddy-agent 1.5.76 at `c73ff29ff5ccf351e86e39dd354ddd7c4a56952b`, which includes the portable ZIP UI integration. Stock staging rejects incompatible revisions, including an incompatible explicit `CODDY_AGENT_SHA`; there is no compatibility-warning fallback. The source check is not a substitute for testing.

Coddy Mobile 1.5.76 was released before the native portable ZIP integration. Build this branch or use a later mobile release containing it. CI requires the selected agent commit to be reachable from `coddy-agent/main`. Run the archive regression tests before distribution.

```sh
export CODDY_AGENT=/absolute/path/to/coddy-agent
./build-core.sh test
```

With the race detector, the test target runs the stock mobile bridge, credential store, provider sign-in and remote forwarding tests for a stock stage, or the prototype mobile Go tests on `./mobileprobe` for a prototype stage. The stock suite enables the Android provider policy at compile time in the actual Go host and uses local HTTP and TLS fixtures to test legacy settings, catalog, chat, retry, redirects, proxying and sign-in without an account or provider key. Each default invocation stages a fresh copy under `build/source.*`; `SOURCE` must match the intended profile. To reuse a stage, set `SOURCE` to its path; recreate it after changing the engine, patch or upstream revision.

Before Go embeds `styles.css`, `stage.sh` runs `webview-css.mjs` and checks the permission card styles. Android WebView 113 can lose the color in borders and shadows that use `color-mix()` with a variable. The build moves each affected value into a local CSS variable so WebView resolves it before parsing the shorthand. Re-stage after changing this step.

## Android

On Linux x86_64, install a Java runtime with compiler support, Android SDK platform 36, build tools and NDK r27d (`27.3.13750724`). The scripts do not install SDK components. Set `ANDROID_HOME` and build both supported native ABIs before packaging the host.

```sh
export ANDROID_HOME="$HOME/Android/Sdk"
./build-core.sh android
./android/build.sh
```

The core output is `build/android/{arm64-v8a,x86_64}/libcoddy.so`. The host defaults to API 26 minimum and API 36 target, with both ABIs. It builds without Gradle and prints the APK path, normally `/tmp/coddy-mobile-android-<project-hash>/coddy-debug.apk`. Install the debug-signed APK with `adb install -r <path-to-apk>`.

The host build generates a debug keystore in its output directory. Android accepts `install -r` only when the installed and replacement packages have compatible signatures. Reuse the earlier `DEBUG_KEYSTORE`, or uninstall first and lose app data. Debug signing is for development, not release distribution.

```sh
SIGNING=unsigned OUT_DIR=/tmp/coddy-unsigned ./android/build.sh
```

This produces an aligned unsigned APK. Sign a copy with your own appropriate signing key before installing or distributing it. The host checks 16 KiB ELF load alignment, stores native libraries uncompressed and runs `zipalign -P 16`. `REQUIRE_16K=0` disables the alignment check for diagnostics, not a compatible release. The Android guide lists output, SDK, ABI and signing overrides; the core script uses `ANDROID_NDK_HOME`, while the host accepts `ANDROID_NDK_DIR`.

For Google Play, use the [release AAB instructions](android-release.md). The APK path above is not a Play release. Build both native libraries from a fresh stage first. The pinned agent commit must be reachable from `coddy-agent/main` for GitHub Actions. After changing the agent pin, rerun the tests before publishing.

### Android credential storage

Use a disposable emulator and a stock debug build. Run `OUT_DIR=$PWD/build/device ./android/build.sh` after `./build-core.sh android`, then `tests/vault/run.sh emulator-5594 build/device` with the actual emulator serial. The [instrumentation test](../tests/vault/README.md) uses the app's Android Keystore alias and fresh test roots. Run the fresh-install consent test first, since instrumentation creates the wrapped key. Never reuse the debug key for a release.

### Android provider consent

Build the stock core with `./build-core.sh android`, package it with `./android/build.sh`, and use a disposable API 34+ emulator with a fresh installation. Run `python3 tests/android_privacy.py emulator-5580` with its actual serial. This changes the app locale to Russian, selects device storage, opens the offline policy, declines, revisits the choice, accepts, and checks that the provider picker opens again after a restart. No provider key is needed. The script does not reset app data.

### Android monitoring

On a disposable English API 33+ emulator with a fresh stock APK and no notification grant, run `python3 -B tests/android_monitoring.py emulator-5676` with the actual serial. It chooses **Session only** and checks that the provider consent screen opens without a notification prompt. Then open a long synthetic turn, local or on a confirmed remote. Keep Coddy visible, with the turn active for the whole test. Append `--active deny` to exercise the system refusal and check that the service stays off. Dismiss the explanation. With a fresh grant prompt, `--active allow` grants permission, verifies foreground promotion, stops monitoring in the app and checks that it stays off. With notifications enabled, use `--active stop` for the in-app button or `--active notification` for the system notification. The latter presses Home and opens the shade. Expand the Coddy card if Android collapsed it. It checks the stock Android 16 System UI layout and returns to the running turn. These flags operate the UI on the named emulator.

Run `python3 -B -m unittest discover -s tests -p 'test_*.py'` for the offline transport and ownership tests. Use the [review checklist](play-review.md#foreground-service-declaration) for the remaining device checks.

### Android smoke test

Use a disposable emulator with a fresh installation. The scripted demo does not contact a live model provider. A smoke build enables demo mode only for emulator fingerprints containing `sdk_gphone`, `generic` or `emulator`; it uses a separate `filesDir/smoke` root but shares the package and widget preferences with normal builds.

```sh
export SOURCE=$(SMOKE=1 CODDY_MOBILE_TARGET=prototype ./stage.sh)
SMOKE=1 ./build-core.sh android
SMOKE=1 OUT_DIR=/tmp/coddy-smoke ./android/build.sh
adb -s emulator-5580 install -r /tmp/coddy-smoke/coddy-debug.apk
adb -s emulator-5580 shell pm grant dev.coddy.mobile android.permission.POST_NOTIFICATIONS # API 33+
python3 tests/android_smoke.py emulator-5580
```

Unset `SOURCE` before building the stock Android profile again. Replace the serial with the selected emulator. Omit the permission grant below API 33. The test drives the real composer, checks a scripted README read, force-stops the app and checks the restored conversation. It writes screenshots to `build/smoke/`. Its accessibility labels and Russian UI text make it sensitive to UI changes. Uninstalling an existing package to resolve a signature mismatch removes its data.

## iOS

Use Apple Silicon macOS with Xcode and its command-line tools. The scripts target arm64 and iOS 17 or later. Build each core archive for the matching SDK, then its host.

```sh
export DEVELOPER_DIR=/Applications/Xcode.app/Contents/Developer
./build-core.sh iphonesimulator
./ios/build.sh iphonesimulator
./build-core.sh iphoneos
./ios/build.sh iphoneos
```

The core archives are `build/ios/iphonesimulator/libcoddy.a` and `build/ios/iphoneos/libcoddy.a`. The host outputs are `ios/build/iphonesimulator/Coddy.app` and `ios/build/iphoneos/Coddy.app`. The simulator app has an ad hoc signature and runs on a booted arm64 simulator. The device app is unsigned; a simulator binary cannot run on an iPhone.

```sh
xcrun simctl install booted ios/build/iphonesimulator/Coddy.app
xcrun simctl launch booted dev.coddy.mobile
```

For a device, use an Apple Developer identity, matching App ID and device provisioning profile. If necessary change the bundle identifier in `ios/Info.plist` and rebuild. Embed the matching profile, extract its signing entitlements and sign the app with the matching identity, then install through Xcode or `xcrun devicectl`. Follow the [iOS host guide](../ios/README.md) for signing and simulator entitlement details.

The optional widget requires an App Group and separate extension signing. Build with `CODDY_WIDGET_GROUP=group.dev.coddy.mobile ./ios/build.sh iphoneos`, register matching app and extension IDs and profiles, merge the generated group entitlements with each profile's signing entitlements, and sign the extension before the app. The default build omits the extension.

For a split build, run `src=$(CODDY_MOBILE_TARGET=stock ./stage.sh)` on Linux, copy that staged directory, `build-core.sh` and `ios/` to the Mac preserving their relative layout, and set `SOURCE` to the staged directory on the Mac. Re-stage after source changes.

### iOS smoke test

Build the simulator app first, boot a dedicated disposable simulator and run the PR smoke check:

```sh
cd ios
./smoke.sh <booted-simulator-UUID>
```

The script uninstalls Coddy on the selected simulator. It runs the shared server with an isolated data directory, checks the consent screen and the provider picker, imports a test ZIP, verifies its contents and saves a screenshot under `ios/build/smoke/`. No provider credentials are needed. Device builds exclude the automation code.

## Next steps

Read [usage](usage.md) for setup, import and background behavior, and [architecture](architecture.md) for the trust boundaries. Smoke tests do not verify live provider integration or device signing.

### Archive transfer checks

The stock stage runs the JS handoff tests. To run the archive regressions separately from the worktree root:

```sh
node --test tests/mobile-archive-hook.test.mjs
go test -race mobile-core/archive_stage.go mobile-core/archive_stage_test.go
go test engine/import.go engine/import_test.go
mkdir -p build/zip-picker-test
javac -d build/zip-picker-test android/src/dev/coddy/mobile/ZipPickerPolicy.java tests/ZipPickerPolicyTest.java
java -cp build/zip-picker-test dev.coddy.mobile.ZipPickerPolicyTest
```

On a disposable Android emulator with an integrated stock APK, `python3 tests/android_desktop.py emulator-5554` checks keyboard and mouse import, cancellation and draft retention. Pass `--prototype` for the older direct picker. The stock run requires a core revision with the portable archive PWA dialog.
