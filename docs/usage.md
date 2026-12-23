# Use Coddy Mobile

Coddy Mobile is a prototype. The agent runs on the device, while the selected provider runs inference. Use a disposable API key with spending limits and a test project. Do not enter production credentials or confidential project data. See [architecture and security](architecture.md) for the trust boundaries.

## Start a conversation

Read the provider disclosure before connecting. **Not now** keeps provider access off. **Allow and continue** enables provider requests, including model discovery before the first message. Providers may bill you for usage. Choose a provider in the first-run picker, or configure one in Settings. The mobile profile accepts literal API keys for OpenAI, Anthropic, NeuralDeep and OpenCode at the approved HTTPS endpoints. OAuth, ACP, shell-based credentials, custom endpoints and proxies are not supported. If model listing fails, the picker may select a preset model; check the selected model before sending a prompt.

Enter a request in the composer and send it. The app creates a sample `README.md` in its private project on first start; ask `read README.md` to try the read tool. Review questions and permission requests in the app. You can reopen conversations from History. The mobile agent can read, search, write and edit files, create directories and ask questions within its project. It cannot run commands or use MCP, remote tools or workspace switching.

<img src="assets/android-start.png" alt="Coddy Mobile start screen on Android" width="260">
<img src="assets/ios-read.png" alt="Coddy Mobile reading the sample README on iOS" width="260">

Your prompts and files that the agent reads into context can be sent to the provider. Imports live in one shared project, not separate security boundaries. Settings are encrypted with a device-protected key, but project files and session history are ordinary files in app-private storage, not encrypted by the mobile adapter. There is no project export or migration from the old `history.json` fixture. Uninstalling or losing the device key can make data unavailable; see [architecture](architecture.md).

## Privacy and reports

Read the [mobile privacy policy](https://coddy.dev/privacy/mobile/) without a network connection on the first screen or in **Settings → Privacy policy**. **Withdraw consent** stops new provider requests, including retries, but cannot recall requests already sent. It does not erase local files, credentials or provider records. Revoke a key at the provider. To remove local data, clear Android app storage or choose Delete App on iOS. An iOS Keychain entry may survive removal.

Tap the flag below a finished answer, read the warning and choose **Open GitHub**. A separate window inside Coddy opens [a new public issue](https://github.com/coddy-project/coddy-mobile/issues/new). Sign in to GitHub to post. Describe the problem without sharing private code, passwords, keys or personal details. Coddy does not fill in the answer or attach your chat. GitHub publishes the issue under your GitHub name. **Close** returns to the chat without submitting the form.

## Import a project ZIP

- **Android phones:** long-press the web page, choose **Import project ZIP**, then select a file in the system document picker.
- **Android desktop and Chromebooks:** click **Import ZIP** or press **Ctrl+O** to open the system picker. You can also drag a single ZIP from a file manager onto the import bar if the file manager grants read access. The shortcut works even when the bar is hidden. In desktop mode the web view keeps its own text selection and context menu.
- **iOS:** open a ZIP in Files and choose Coddy from the share/open menu, or long-press the Coddy home-screen icon and choose **Import ZIP**.

The host copies the selected ZIP to private storage, asks the core to extract it and reports the resulting folder or an error. Each successful import creates a new `project/import-...` folder. Ask Coddy to list or read that folder; imports do not switch workspaces.

Archives are limited to 20 MiB compressed, 100 MiB extracted, 32 MiB per file, 10,000 entries and 512 bytes per path. Hidden paths, `AGENTS.md`, `CLAUDE.md`, `AGENT.md`, `node_modules` and `__MACOSX` are skipped. The importer rejects unsafe paths, symlinks, unsupported entry types and files over 1 MiB whose integer compression ratio exceeds 100. Check the reported error if an archive fails; don't assume skipped files were imported.

## Background work and notifications

Allow notifications when prompted if you want task completion, error, permission and question alerts. On Android 13 and later, notification permission requires your approval. Android shows a foreground-service notification when it detects an active turn; the service polls for up to ten minutes and can stop earlier on completion or a polling error. A turn started just before backgrounding can be missed. Android can also stop the process or restrict foreground services.

On iOS the app requests limited UIKit background time while work is active. The system controls that time and can suspend or terminate the app. Completion and notifications are not guaranteed once either platform suspends or terminates the process. A short turn can finish between status polls. Open the app to inspect the conversation and respond to requests. The app does not automatically start work unattended or resubmit interrupted turns.

<img src="assets/android-notifications.png" alt="Coddy Mobile notification on Android" width="390">

## Home screen

The launcher uses the Coddy ring. On Android the launcher applies its own shape. On iPhone, long-press the icon to open the ZIP import shortcut.

| Android emulator | iPhone simulator |
|:---:|:---:|
| <img src="assets/android-launcher.png" width="156" alt="Coddy in the Android dock" /> | <img src="assets/ios-launcher.png" width="156" alt="Coddy on the iPhone home screen" /> |

## Status widgets

On Android, add **Coddy status** from the launcher widget picker. It shows a fixed label for the latest status observed by the app or foreground service and opens the app when tapped. It does not poll by itself. Before the first successful poll it asks you to open Coddy; after polling stops the snapshot can become stale.

The iOS widget is optional and must be included and signed in the build with an App Group. Add it through the system widget picker if your build includes it. It displays a state label and timestamp, opens the app when tapped, and relies on WidgetKit scheduling, so its snapshot can be stale. Neither widget contains turn content or credentials or runs an independent agent.

See the [Android guide](../android/README.md), [iOS guide](../ios/README.md), and [build instructions](build.md) for platform setup and testing.
