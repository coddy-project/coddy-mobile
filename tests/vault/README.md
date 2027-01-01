# Android stock vault instrumentation (issue #14)

Use a disposable Android Studio emulator (API 26 or newer) and an issue #14 stock debug APK built for its ABI. Run from the worktree root:

```sh
ANDROID_HOME=/path/to/sdk tests/vault/run.sh emulator-5594 build/device
```

The SDK needs platform and build-tools 36, plus platform-tools for emulator runs. The stock output directory must contain `coddy-debug.apk` and its matching `debug.keystore`. To compile, package, sign, and verify signer equality without calling adb:

```sh
ANDROID_HOME=/path/to/sdk tests/vault/run.sh --build-only build/device
```

The runner gates installs on an emulator serial, a QEMU property and recognized emulator hardware. It installs both APKs with `--no-incremental -r` and force-stops Coddy between phases to restart the native core. It does not uninstall anything or clear app data. `StorageKey.device(context, false)` uses the target package's real Android Keystore alias and wrapped-key preference, creating them if missing; the test does not reset them. All core storage uses fresh, randomly named private directories under the target's `files/`. Test roots and APK build outputs are left for inspection.

The four phases check migration of synthetic legacy config and backups, redacted config readback, plaintext absence across the disposable roots, credential replacement, rejection of missing/wrong keys, persistence across a process restart, clearing provider credentials, and session-only credential loss on restart. The test also removes a separate test-only Keystore alias to verify that unwrap fails closed, repeats migration on a simulated WebView profile with multiple old ports, disconnects a manual server and forgets manual and configured servers after restarting the core. It does not erase the app's own alias. The settings requests use only the authenticated loopback API. The test does not contact a provider or external server, lock the device or use live network credentials. The runner reports only pass/fail and fixed checkpoint names, not response bodies, keys, or cookies.

## Stock build evidence

The non-SMOKE debug APK built against Coddy Agent 1.5.67 (`31df70029aa9f4b09e16e1e07409a4f043b065d6`) ran on an AOSP Android 14 (API 34, x86_64) emulator. The tested APK's SHA-256 was `755ec8b66f128295027c61f079641292c7ed31e955f2278063d8206bc6497378`. This identifies the local artifact, not a reproducible release signature. `apksigner verify` and `zipalign -c -P 16 4` passed. The APK contains arm64-v8a and x86_64 libraries. Only x86_64 ran on the emulator.

`tests/android_privacy.py` passed on a fresh install. All four instrumentation phases passed, and the synthetic credential marker was absent from `adb logcat -d`. After removing the provider and both servers, only the encrypted check record remained in the test credential directory. The host race tests also exercised the agent's `run_command` child environment, failed writes, retry after a failed Forget, sign-out and refresh recovery. Android backups are disabled in the manifest. The test scans the agent's configuration backups, not a vendor device-transfer image. The tested version had no project export. These results do not cover portable project ZIPs.

An additional check on the disposable emulator seeded the app's own `app_webview/Default/Local Storage` and `Session Storage` directories with fixtures for old ports and an interrupted provider write. The upgrade removed all three. With the app stopped, removing the wrapped-key preference but leaving the check record produced the recovery dialog, not a replacement key. **Reset and use session** preserved a project file and a chat fixture. A cold start offered the storage choice again without repeating the upgrade warning. This checks missing and invalidated keys, not a physical device's lock-screen or hardware security behavior.
