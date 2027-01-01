# iOS host

Requires Xcode on macOS and the matching arm64 Go archive at `../build/ios/iphonesimulator/libcoddy.a` or `../build/ios/iphoneos/libcoddy.a`. The archive must contain the stock mobile runtime and export `char *CoddyCall(char *root, char *json)` and return a libc-allocated UTF-8 string. It must include the actual Coddy PWA and support the `start`, `status`, and `import` operations. Start returns a loopback URL and session token; status returns active, revision and event fields; import extracts the copied archive and returns a folder or error. The host frees the returned string and invokes start off the UI thread. The root is the app-private Application Support/Coddy directory.

Build from this directory:

```sh
DEVELOPER_DIR=/Applications/Xcode.app/Contents/Developer ./build.sh iphonesimulator
DEVELOPER_DIR=/Applications/Xcode.app/Contents/Developer ./build.sh iphoneos
```

The simulator app is `build/iphonesimulator/Coddy.app` and receives an ad hoc signature. Install it on a booted arm64 simulator with `xcrun simctl install booted build/iphonesimulator/Coddy.app`, then launch `dev.coddy.mobile` with `xcrun simctl launch booted dev.coddy.mobile`.

The device app at `build/iphoneos/Coddy.app` is unsigned. To install it, use an Apple Developer signing identity, an App ID matching the bundle identifier, and a provisioning profile for the device. Change `CFBundleIdentifier` in `Info.plist` if needed, rebuild, copy the matching profile into the app as `embedded.mobileprovision`, and sign the app using `codesign` with the matching identity and entitlements extracted from that profile. Install the signed app using Xcode or `xcrun devicectl`.

The iPhone home-screen icon comes from the upstream `docs/assets/apple-touch-icon.png`, which is identical to the PWA Apple touch icon. The 3× resource is the original 180×180 image; the 2× resource is a 120×120 downsample.

The host loads the PWA from the returned `127.0.0.1` HTTP origin with `lang=ru` for Russian devices and `lang=en` otherwise after installing the HTTP-only, host-only, SameSite Strict session cookie. The cookie is held in a nonpersistent WebKit store. WebKit content rules block network resources other than that exact origin and its websocket endpoint; navigation delegates keep the app on that origin. Eligible HTTPS links from the main frame, including sign-in popups, open in the system browser; links without a user gesture require confirmation. External pages do not receive the app session cookie. There is no JavaScript bridge or packaged HTML. The web view is anchored to the safe area, and reloads the home page after a renderer termination. ATS permits local networking only.

A user-activated main-frame link to `/coddy/mobile/open-report` opens a separate in-app GitHub issue window. It starts at the fixed repository issue URL without app data and uses its own nonpersistent WebKit store, with no cookie sharing or JavaScript bridge. Navigation stays on HTTPS `github.com`; network content is restricted to GitHub and the GitHub asset and image hosts listed in the content rules. New windows and downloads are blocked. The window has close, back and retry controls and reports loading failures. GitHub sign-in is separate from the app session and is not retained after the window is closed.

## Simulator smoke test

On an Apple Silicon macOS runner with Xcode and a booted, dedicated iOS simulator, build the stock runtime and host from the repository root, then run:

```sh
./build-core.sh iphonesimulator
./ios/build.sh iphonesimulator
./ios/smoke.sh "$SIMULATOR_UDID"
```

The script **uninstalls Coddy and deletes its app data** on that simulator before installing the build. Do not use a simulator containing data you need. The simulator-only harness starts the normal stock runtime with `{"op":"start"}` in a fresh `Coddy-Smoke` root. It checks that the consent screen is shown before the provider picker, accepts consent through the real UI, verifies the provider picker and cards are displayed with empty secret inputs, and imports a real fixture ZIP through the native copy-and-import path. It verifies the extracted file contents. The test supplies no provider key, does not choose a provider or start a sign-in, and requires no external provider service. WebKit is restricted to the local app origin; the stock runtime may still do its own background network activity, so use network isolation if a strictly offline environment is required.

The script waits up to 180 seconds and saves `ios/build/smoke/offline.png` on success or `offline-failed.png` on timeout. It depends on the PWA selectors and provider picker appearing on a fresh install. Simulator automation is not compiled into device builds. This is a launch, consent and import smoke test, not a substitute for testing actual provider login, browser return, inference, document picker UI, notifications, or background execution.

## Privacy, notifications and imports

Provider consent and configuration are handled by the stock mobile runtime and its web interface. The host does not create or pass a Keychain master key.

Allow notifications when prompted to receive task completion, error, permission and question alerts while the app is backgrounded. The host polls the core for status and requests UIKit background time while work is active. iOS controls the available time and may suspend or terminate the app; the background task ends on completion or expiration, so notifications and completion are not guaranteed after suspension.

Open a ZIP in Files and choose Coddy, or long-press the Coddy app icon and choose Import ZIP. The first path stages up to 20 MiB locally and opens the same owner confirmation as the shortcut. Choosing a ZIP from that dialog uses the WebKit document input. Project, session and source ZIPs are routed by the selected agent, not unpacked by the iOS shell. The app hands exported ZIPs to Files and reports completion only after the picker confirms the destination. See [ZIP transfer](../docs/usage.md#import-or-save-a-zip).

## Optional status widget

Build with `CODDY_WIDGET_GROUP=group.dev.coddy.mobile ./build.sh iphoneos` to include `PlugIns/CoddyStatusWidget.appex`. Register the app ID `dev.coddy.mobile` and extension ID `dev.coddy.mobile.statuswidget` with the same App Group. Use a matching provisioning profile for each target, merge the generated `build/iphoneos/entitlements` group settings with the corresponding signing entitlements and sign the extension before the app. The default build omits the extension. The widget gets only a state label and timestamp. WidgetKit schedules refreshes; a snapshot can be stale. Opening the widget opens the app, not an independent engine.
