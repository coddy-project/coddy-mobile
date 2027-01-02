# Android startup and recovery

The stock app first asks how to store provider credentials. **Session only** keeps them until the process exits. **Save on device** uses Android Keystore. Neither choice gives providers permission to receive data. Provider consent is a separate step in the web UI. Android asks for notification permission only when you choose [background monitoring](usage.md#background-work-and-notifications). You can decline and keep using chat.

## If the app can't open

- **Couldn't start the agent:** retry with the same storage choice. Retry does not clear chats, projects or saved keys. A separate credential reset requires confirmation and only appears when saved records exist and the vault could not open;
- **Couldn't load the page:** retry loads only the same trusted local document, using GET. For a failed submission, choose **Close Coddy**. Native recovery does not repeat a submission or change the selected remote. A failed request inside an already loaded view is left to the web UI, so it can keep the current composer and target;
- **WebView stopped:** a replacement view cannot recover the selected server from the previous tab. Choose **Close Coddy**, reopen the app and reconnect explicitly if you were using a remote agent. The app does not load the last URL or resubmit anything. Text not saved before the renderer stopped can be lost.

![Retry and Troubleshooting details on the phone](assets/android-startup-failure.png)

*Startup failure on an Android 16 phone emulator at 200% font size. Retry keeps the selected storage mode.*

Rotation keeps the activity and WebView. Back closes a native dialog first. On the main screen, Back backgrounds the task without detaching the agent. This does not guarantee restoration after Android kills the process or the user explicitly closes the app.

## Troubleshooting details

Choose **Troubleshooting details** on the native recovery screen. Look over the exact text that would be shared. Cancel to leave without sending anything, or choose **Share details** to open the Android share sheet and choose a destination. Coddy does not upload the report itself.

The report contains only the app version, embedded agent revision, Android release and API level, WebView version, and one fixed Android error code. It does not collect the active server address or version, any account or device identifier, credentials, file paths, logs, attachments, chat text or drafts. This is native fallback information, not the agent support endpoint tracked in [coddy-agent#960](https://github.com/coddy-project/coddy-agent/issues/960). Missing or unrecognized versions are reported as unknown. CI passes the matching `CODDY_AGENT_SHA` to packaging. When packaging manually, supply it only if it identifies the agent revision used to build the included native libraries.

![Russian report preview with Cancel and Share details](assets/android-recovery-preview.png)

*The same failure on an Android 16 tablet emulator in Russian. Both screenshots use a debug-signed stock build with the pinned agent, not a Play installation.*

| Code | Stage |
| --- | --- |
| `ANDROID_STORAGE` | Preparing or opening credential storage |
| `ANDROID_CORE_START` | Starting the on-device engine |
| `ANDROID_CORE_REPLY` | Validating the startup reply |
| `ANDROID_WEBVIEW_SESSION` | Establishing the local web session |
| `ANDROID_WEBVIEW_INIT` | Initializing Android WebView |
| `ANDROID_WEBVIEW_PAGE` | Loading the main document |
| `ANDROID_WEBVIEW_HTTP` | HTTP error loading the main document |
| `ANDROID_WEBVIEW_RENDERER` | Android stopped the renderer |

## Verify on Android

Run `python3 tests/test_android_recovery.py` on a host with a Java compiler. Build a stock APK using the [Android build guide](build.md), using a dedicated debug key. Install the APK on a fresh and disposable phone or tablet emulator. `python3 tests/android_recovery_device.py emulator-PORT --lang en` (or `--lang ru`) injects a synthetic startup blocker, checks the large-font dialogs, Back, rotation, report preview and share sheet, removes the blocker, then retries back to consent. `--captures` optionally saves synthetic evidence outside the checkout. The script requires Android 13 or later and a fresh debug-signed install and refuses an app data directory that already contains agent or project data. Use `tests/android_privacy.py` separately on a fresh install to test consent and offline privacy policy.

For release evidence, repeat with TalkBack, a software keyboard and a disposable configured provider/remote. Check that the selected target and an unsent draft survive rotation, Back and a transient connection loss. Do not select a destination when testing the share sheet. Test actual Play upgrades and splits separately from these debug APK checks.
