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

Coddy Mobile 1.5.76 predates native portable ZIP support, even though its agent supports it. Use a newer mobile build containing the integration. See the [build instructions](build.md).

1. In the shared UI, choose **History filter > Import project**. On Android, you can also tap the toolbar **Import ZIP** or use **Ctrl+O** on a keyboard. You can also drop one ZIP on the import bar if the file manager grants read access. Long-press still selects text or opens the normal context menu.
2. On iOS, use **Import ZIP** on the app icon, or open a ZIP in Files and choose Coddy. Tap the **ZIP archive** field in the import dialog to open the system picker.
3. Check the owner in the dialog before uploading. The owner is the local agent or the approved remote selected for the transfer. Opening the dialog or dropping a file does not send it to the remote agent. Confirm only if the owner is correct, then review the detected archive type and follow the import steps.

To export a project, choose **Export project** from the project or folder heading **⋮** menu, check the preview and confirm the export. Choose a destination in Android's document picker or iOS Files. Saving completes after the system handoff succeeds. To share the archive, use the saved file's Share action. If you cancel during a write, storage runs low or the transfer is interrupted, the document provider may leave an incomplete file. Check the destination and retry with a new filename. Coddy does not delete documents from the provider. The native save limit is 256 MiB; import limits depend on the receiving agent. Dropped files and ZIPs opened directly in the iOS shell are capped at 20 MiB.

The Android smoke prototype imports sources only. It rejects a root `manifest.json` even if malformed. Its limits are 20 MiB compressed, 100 MiB extracted, 32 MiB per file, 10,000 entries and 512 bytes per path. For files over 1 MiB it also rejects a compression ratio of 101:1 or higher. Use the stock app for project and session archives.

## Background work on iPhone

On iPhone, start a turn and tap **Background options** above the chat. **Enable alerts** asks for notification access. If you decline, the chat still works. You can change the permission in Settings. Coddy can alert you about a question, a permission request, completion or failure without showing the conversation.

On iOS 26 or later, choose **Continue in background** while one local turn is running. If iOS accepts the request, its system activity counts up to 20 completed steps from the moment you opt in. Each completion reported by the tool stream counts, including automatic context compaction and work before you switch apps. This is a limit on the background request, not an estimate of the work left. Waiting for the model does not advance it. The request ends when the turn ends, another turn overlaps, Coddy needs your input, or iOS withdraws the time. Reopen Coddy to answer. **Stop background mode** releases the request. Use **Stop** in the chat to cancel the turn itself.

On iOS 17 and 18, or when the longer mode is unavailable, Coddy can only request a short time to finish. iOS can suspend the app or end the process. Reopen the chat to check the result. See the [iOS guide](../ios/README.md#background-execution) for build and device checks.

## Background work and notifications

On Android, start a turn and keep the app open until **Monitor in background** appears above the chat. Tap it, choose **Start monitoring** and allow notifications if Android asks. Wait for the ongoing notification before switching apps. If you leave immediately, Android may never see the active turn. If you decline, chat still works. Enable notifications for Coddy and the **Coddy turns** channel in Android settings, then start monitoring again.

The watch covers activity across the selected agent, including other chats. It can notify you of a question, a permission request, completion, or failure or cancellation. Open the chat to respond. Notifications contain no conversation text. **Stop monitoring** in the notification or above the chat ends the watch. To cancel work, use **Stop** in the chat.

A watch lasts up to 10 minutes from its first start. Stopping and restarting it during the same observed activity does not reset that limit. Loss of contact, switching servers or Android ending the process can interrupt it sooner. If Android recreates the activity, reconnect to the remote agent before starting a new watch. Short events can fall between polls. The app cannot wake a terminated process, replay missed alerts or guarantee that local work continues.

For remote alerts, connect with a bearer token to an agent that supports `/coddy/attention`. Older agents and connections without a token can still support chat. Tap the status above the chat for details and choose **Check again** after fixing the connection. Android sends the token only to the approved origin and stops polling it on disconnect or a server change.

## Home screen

The launcher uses the Coddy ring. On Android the launcher applies its own shape. On iPhone, long-press the icon to open the ZIP import shortcut.

| Android emulator | iPhone simulator |
|:---:|:---:|
| <img src="assets/android-launcher.png" width="156" alt="Coddy in the Android dock" /> | <img src="assets/ios-launcher.png" width="156" alt="Coddy on the iPhone home screen" /> |

## Status widgets

The app has Android and optional iOS status widgets. Android shows the last local snapshot and its sample time, even while connected to a remote. Both widgets can become stale; they do not run an independent agent. Verify widget behavior on the build and device in use.

See the [Android guide](../android/README.md), [iOS guide](../ios/README.md), and [build instructions](build.md) for platform setup and testing.
