# iOS host

Requires Xcode on macOS and the matching arm64 Go archive at `../build/ios/iphonesimulator/libcoddy.a` or `../build/ios/iphoneos/libcoddy.a`. The archive must export `char *CoddyCall(char *root, char *json)` and return a libc-allocated UTF-8 string. It must include the actual Coddy PWA and support the `start`, `status`, and `import` operations. Start returns a loopback URL and session token; status returns active, revision and event fields; import extracts the copied archive and returns a folder or error. The host frees the returned string and invokes start off the UI thread. The root is the app-private Application Support/Coddy directory.

Build from this directory:

```sh
DEVELOPER_DIR=/Applications/Xcode.app/Contents/Developer ./build.sh iphonesimulator
DEVELOPER_DIR=/Applications/Xcode.app/Contents/Developer ./build.sh iphoneos
```

The simulator app is `build/iphonesimulator/Coddy.app` and receives an ad hoc signature. Install it on a booted arm64 simulator with `xcrun simctl install booted build/iphonesimulator/Coddy.app`, then launch `dev.coddy.mobile` with `xcrun simctl launch booted dev.coddy.mobile`.

The device app at `build/iphoneos/Coddy.app` is unsigned. To install it, use an Apple Developer signing identity, an App ID matching the bundle identifier, and a provisioning profile for the device. Change `CFBundleIdentifier` in `Info.plist` if needed, rebuild, copy the matching profile into the app as `embedded.mobileprovision`, and sign the app using `codesign` with the matching identity and entitlements extracted from that profile. Install the signed app using Xcode or `xcrun devicectl`.

The iPhone home-screen icon comes from the upstream `docs/assets/apple-touch-icon.png`, which is identical to the PWA Apple touch icon. The 3× resource is the original 180×180 image; the 2× resource is a 120×120 downsample.

The host loads the PWA from the returned `127.0.0.1` HTTP origin with `lang=ru` after installing the HTTP-only, host-only, SameSite Strict session cookie. The cookie is held in a nonpersistent WebKit store. WebKit content rules block network resources other than that exact origin and its websocket endpoint; navigation delegates also reject other origins and new windows. There is no JavaScript bridge or packaged HTML. The web view is anchored to the safe area, and reloads the home page after a renderer termination. ATS permits local networking only.

A user-activated main-frame link to `/coddy/mobile/open-report` opens a separate in-app GitHub issue window. It starts at the fixed repository issue URL without app data and uses its own nonpersistent WebKit store, with no cookie sharing or JavaScript bridge. Navigation stays on HTTPS `github.com`; network content is restricted to GitHub and the GitHub asset and image hosts listed in the content rules. New windows and downloads are blocked. The window has close, back and retry controls and reports loading failures. GitHub sign-in is separate from the app session and is not retained after the window is closed.

## Simulator smoke test

Run `./smoke.sh <booted-simulator-UUID>` after building. Use a dedicated test simulator. The host resets its isolated `Application Support/Coddy-Smoke` root on each smoke launch and starts the core with `demo: true`, including the scripted provider and sample README. The script explicitly launches with `--coddy-smoke-read`; simulator-only test code submits `read README.md` through the real composer and checks the user message, a README tool target, an assistant response containing `Coddy Mobile`, and the absence of tool failure. It waits up to 180 seconds and saves `build/smoke/read.png` on success. A normal launch does not automate the UI; the test code is not compiled for devices. The test depends on the PWA selectors and the model's response, so a provider or UI change can require updating it.

## Device key, notifications and imports

On first launch the host creates a random 32-byte master key in the device-only Keychain, accessible while the device is unlocked. Each start request passes its lowercase hexadecimal representation directly to the native core, not to the web view. Removing the app does not necessarily remove its Keychain item; losing the key can make data protected by it inaccessible.

Allow notifications when prompted to receive task completion, error, permission and question alerts while the app is backgrounded. The host polls the core for status and requests UIKit background time while work is active. iOS controls the available time and may suspend or terminate the app; the background task ends on completion or expiration, so notifications and completion are not guaranteed after suspension.

To import a project, open a ZIP in Files and choose Coddy from the share/open menu, or long-press the Coddy home-screen icon and choose Import ZIP. The selected archive must be at most 20 MiB. The app copies it into its private root as `import.zip` and asks the core to extract it into `project/import-...`; an alert reports the resulting folder or an error. Extraction and archive validation are handled by the core.

## Optional status widget

Build with `CODDY_WIDGET_GROUP=group.dev.coddy.mobile ./build.sh iphoneos` to include `PlugIns/CoddyStatusWidget.appex`. Register the app ID `dev.coddy.mobile` and extension ID `dev.coddy.mobile.statuswidget` with the same App Group. Use a matching provisioning profile for each target, merge the generated `build/iphoneos/entitlements` group settings with the corresponding signing entitlements and sign the extension before the app. The default build omits the extension. The widget gets only a state label and timestamp. WidgetKit schedules refreshes; a snapshot can be stale. Opening the widget opens the app, not an independent engine.

The simulator uses a linker-provided `__TEXT,__entitlements` section for Keychain access. Do not copy simulator identifiers to device profiles.
