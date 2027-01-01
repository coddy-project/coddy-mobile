# Use Coddy Mobile

Coddy Mobile is a prototype. By default the agent runs on the device, while the selected provider runs inference. Android can also connect to a remote agent. Use a disposable API key with spending limits and a test project. Do not enter production credentials or confidential project data. See [architecture and security](architecture.md) for the trust boundaries.

## Start a conversation

On Android and iOS, review the provider consent disclosure, then configure a provider in the standard Coddy interface. Supported web sign-in opens an external browser over HTTPS. On Android, choose **Session only** to keep provider keys and sign-ins in memory until the app process exits. **Save on device** encrypts them with a key protected by Android Keystore and reuses them after restart. On iOS, keys can still appear in plain text in `config.yaml`. Check the provider and model before sending a request.

When upgrading an older Android test build, revoke the old keys and tokens at their issuers. Coddy clears old credential fields and sign-ins before startup. Enter new credentials in Settings. If the device key becomes unavailable, unlock the device and retry. Confirm **Reset credentials** only if you intend to discard all stored credentials. Choose **Reset and use session** if the device store is no longer available. On a new installation you can go back to **Choose storage** without a reset. None of these operations deletes projects or chats.

The on-device Android agent requires HTTPS with a trusted certificate for providers and proxies outside the device. For services on the phone or the local end of an SSH forward, use a numeric loopback address such as `127.0.0.1` or `[::1]` and set the proxy to **None** if the provider URL uses HTTP. LAN HTTP and `http://localhost` are blocked. A proxy on the phone can still carry HTTPS provider requests. External provider commands such as ACP and Pi CLI are unavailable because the app cannot enforce HTTPS on their traffic. In **Settings > Providers**, fix the API base URL and proxy for each affected provider or remove the entry before saving. This restriction does not change remote agent or iOS settings.

For a first chat on Android, select an HTTPS provider, sign in or enter a disposable key and select a model. Start a new chat and send `Reply with OK`. Check that the selected agent returns a reply before opening a project. If the app cannot start or load its page, see [Android startup and recovery](android-recovery.md) for retry and the optional troubleshooting preview.

The restricted prototype engine, with its fixed provider list and literal API keys, is used only by the Android emulator smoke build.

Prompts and project contents read into context can be sent to a provider. Use test data and review the [mobile privacy policy](https://coddy.dev/privacy/mobile/) and the provider's terms. Legacy imports share a workspace. A portable project import creates a new folder, not a separate security boundary. Neither app adds encryption to projects or chats. See [architecture](architecture.md) for profile differences.

<img src="assets/android-start.png" alt="Coddy Mobile start screen on Android" width="260">
<img src="assets/ios-read.png" alt="Coddy Mobile reading the sample README on iOS" width="260">

## Withdraw provider consent

Open **Settings > Privacy policy > Withdraw consent**. Coddy blocks new covered requests from the local agent and closes its active provider HTTP streams. A tool or provider helper already running can continue, and the provider can still process data it received. If Coddy cannot confirm it saved the refusal, choose **Retry withdrawal** before closing the app. Retry writes the refusal again. If storage rejected every write, a restart may restore your previous choice. You can read the bundled policy while requests are off.

## Connect to a remote agent on Android

In the existing **Environment** control, choose **Connect to**, enter a direct agent address and its bearer token, then confirm the server in the Android dialog. Use a bare HTTPS origin with a certificate trusted by Android, for example `https://agent.example:12345`, without a path, query, credentials or trailing slash. Only connect to a server and operator you trust. The remote server receives your token, messages, attachments and other data sent or accessed there; it uses its own workspace and provider. Native approval is scoped to the current activity, so a recreated activity asks again.

For SSH forwarding, establish the tunnel on the phone with an SSH client, for example `ssh -L 127.0.0.1:22345:127.0.0.1:12345 user@laptop`, and connect to `http://127.0.0.1:22345`. The destination `127.0.0.1:12345` is the laptop's loopback address. Keep the tunnel running while connected. Cleartext HTTP to a LAN or public address is not supported; do not expose an unauthenticated HTTP server.

Set `httpserver.auth_token` on the remote. The local agent forwards approved requests, so you need not open CORS to loopback origins. Choose **Session only** for a new connection, or **Remember** to keep it across restarts if device storage is enabled. Select **Local (this origin)** in Environment to return to the local agent, or **Disconnect remote** on the privacy screen after withdrawal. Withdrawing local consent leaves the remote connected, so the app may still check its status. To ask the server to cancel a turn, use **Stop** in the remote chat before withdrawing or disconnecting. Disconnecting stops status checks and clears the native approval. It does not cancel a task running on the server, revoke its bearer token or delete remote data. Choose **Forget server** to remove local entries for that address, including configured and manually added connections. Revoke the token on the server to invalidate it.

A remote uses its own programs and policies, not the phone's. Builds with the [node capability API](https://github.com/coddy-project/coddy-agent/issues/956) show which actions the selected server supports. An older client or server may have no information. Protected forwarding does not grant access to remote configuration or provider sign-in. Configure providers directly on the remote. Do not enter a remote provider key in the local setup.

If the app cannot restore an approved connection on reload, choose **Retry connection** to try the same server or **Disconnect remote** to return to the on-device agent. Coddy blocks the chat until you choose. This differs from a fresh activity with no session record, which starts locally. Check **Environment** before sending a draft after a restart.

If Forget reports a storage error, the app has stopped monitoring the address but may not have removed every record. Reopen the server list after resolving the error. Coddy retries unfinished token deletion when it loads the list. If the server is still listed, choose **Forget server** again. Using **Session only** to replace a remembered connection removes the previously saved token for that manual connection.

## Import or save a ZIP

Use a mobile build containing the portable archive UI and an agent that supports it. A session ZIP contains chat data, not a checkout. A project ZIP can include chats and sources; plain source ZIPs contain files only. ZIP exports are not encrypted. Check what is included before saving or sharing.

The current default stock build uses agent revision `c6b248e5e4553a894a48f429472b210080895fef`, which lacks that UI integration. Its native portable ZIP import and save are unavailable, and an unhandled import displays a missing-core alert. See the [build instructions](build.md) for selecting a compatible merged agent revision.

1. On Android, tap **Import ZIP**. On a keyboard, use **Ctrl+O**. You can also drop one ZIP on the import bar if the file manager grants read access. Long-press still selects text or opens the normal context menu.
2. On iOS, use **Import ZIP** on the app icon, or open a ZIP in Files and choose Coddy. Tap the **ZIP archive** field in the import dialog to open the system picker.
3. Check the owner in the dialog before uploading. The owner is the local agent or the approved remote selected for the transfer. Opening the dialog or dropping a file does not send it to the remote agent. Confirm only if the owner is correct, then review the detected archive type and follow the import steps.

To export, open the relevant project or session export action, check the preview and confirm the export. Choose a destination in Android's document picker or iOS Files. Saving completes after the system handoff succeeds. To share the archive, use the saved file's Share action. If you cancel during a write, storage runs low or the transfer is interrupted, the document provider may leave an incomplete file. Check the destination and retry with a new filename. Coddy does not delete documents from the provider. The native save limit is 256 MiB; import limits depend on the receiving agent. Dropped files and ZIPs opened directly in the iOS shell are capped at 20 MiB.

The Android prototype retains the legacy source-only ZIP import used by its smoke tests. It refuses root `manifest.json` even if malformed. Do not use prototype imports for portable project or session archives.

## Background work and notifications

On Android, the app can post generic notifications for a question, permission request, completed turn, or failed turn. When the app sees an active turn on the selected agent, it can monitor that agent in the background for up to 10 minutes. Allow notifications in Android settings. The app must see the turn while open before background monitoring can start.

Remote monitoring requires a bearer token and an agent that supports `/coddy/attention`. Without a token, the app can forward unauthenticated requests but does not monitor remote turns. Older agents can still be used in the app, but Android won't notify you about their turns. Remote polling sends the bearer token only to the approved origin and reads an attention status without conversation text or session IDs. The native monitor requests the current token for each poll and stops following the old agent when you disconnect or switch servers.

Do not rely on work completing or notifications arriving after the app leaves the foreground. Platform behavior depends on the build and operating system. Reopen the app to check the conversation.

## Home screen

The launcher uses the Coddy ring. On Android the launcher applies its own shape. On iPhone, long-press the icon to open the ZIP import shortcut.

| Android emulator | iPhone simulator |
|:---:|:---:|
| <img src="assets/android-launcher.png" width="156" alt="Coddy in the Android dock" /> | <img src="assets/ios-launcher.png" width="156" alt="Coddy on the iPhone home screen" /> |

## Status widgets

The app has Android and optional iOS status widgets. Their snapshots can become stale; they do not run an independent agent. Verify widget behavior on the build and device in use.

See the [Android guide](../android/README.md), [iOS guide](../ios/README.md), and [build instructions](build.md) for platform setup and testing.
