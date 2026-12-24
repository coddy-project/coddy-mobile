# Use Coddy Mobile

Coddy Mobile is a prototype. The agent runs on the device, while the selected provider runs inference. Use a disposable API key with spending limits and a test project. Do not enter production credentials or confidential project data. See [architecture and security](architecture.md) for the trust boundaries.

## Start a conversation

On Android, configure a provider in the standard Coddy interface. Supported web sign-in opens an external browser over HTTPS. The app stores a normal `config.yaml` and account credentials in its private storage, and attempts a one-time import of legacy mobile settings. Check the provider and model before sending a request.

On iOS, the prototype asks for provider consent and supports literal API keys for OpenAI, Anthropic, NeuralDeep and OpenCode at its approved endpoints. It does not support OAuth, ACP, shell credentials, custom endpoints or proxies. The Android smoke profile uses the same prototype engine.

Prompts and project contents read into context can be sent to a provider. Use test data and review the [mobile privacy policy](https://coddy.dev/privacy/mobile/) and the provider's terms. Imports share a workspace; they are not separate security boundaries. There is no project export. Do not assume that app-private data or credentials are encrypted by the Android profile. See [architecture](architecture.md) for profile differences.

<img src="assets/android-start.png" alt="Coddy Mobile start screen on Android" width="260">
<img src="assets/ios-read.png" alt="Coddy Mobile reading the sample README on iOS" width="260">

## Import a project ZIP

The following describes the prototype importer. Verify the flow on the Android build you use.

- **Android phones:** long-press the web page, choose **Import project ZIP**, then select a file in the system document picker.
- **Android desktop and Chromebooks:** click **Import ZIP** or press **Ctrl+O** to open the system picker. You can also drag a single ZIP from a file manager onto the import bar if the file manager grants read access. The shortcut works even when the bar is hidden. In desktop mode the web view keeps its own text selection and context menu.
- **iOS:** open a ZIP in Files and choose Coddy from the share/open menu, or long-press the Coddy home-screen icon and choose **Import ZIP**.

The host copies the selected ZIP to private storage, asks the core to extract it and reports the resulting folder or an error. Each successful import creates a new `project/import-...` folder. Ask Coddy to list or read that folder; imports do not switch workspaces.

Archives are limited to 20 MiB compressed, 100 MiB extracted, 32 MiB per file, 10,000 entries and 512 bytes per path. Hidden paths, `AGENTS.md`, `CLAUDE.md`, `AGENT.md`, `node_modules` and `__MACOSX` are skipped. The importer rejects unsafe paths, symlinks, unsupported entry types and files over 1 MiB whose integer compression ratio exceeds 100. Check the reported error if an archive fails; don't assume skipped files were imported.

## Background work and notifications

Do not rely on work completing or notifications arriving after the app leaves the foreground. Platform behavior depends on the build and operating system. Reopen the app to check the conversation.

## Home screen

The launcher uses the Coddy ring. On Android the launcher applies its own shape. On iPhone, long-press the icon to open the ZIP import shortcut.

| Android emulator | iPhone simulator |
|:---:|:---:|
| <img src="assets/android-launcher.png" width="156" alt="Coddy in the Android dock" /> | <img src="assets/ios-launcher.png" width="156" alt="Coddy on the iPhone home screen" /> |

## Status widgets

The prototype has Android and optional iOS status widgets. Their snapshots can become stale; they do not run an independent agent. Verify widget behavior on the build and device in use.

See the [Android guide](../android/README.md), [iOS guide](../ios/README.md), and [build instructions](build.md) for platform setup and testing.
