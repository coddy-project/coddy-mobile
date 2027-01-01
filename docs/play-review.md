# Play review and closed testing

Use [the release bundle instructions](android-release.md), not a debug APK. Check the listing name, application ID `dev.coddy.mobile`, territories and developer contact against the final bundle and [privacy policy](https://coddy.dev/privacy/mobile/). Do not send a release for review until each gate below passes.

## Mobile credential storage before Production

**Block Production while provider secrets can persist in plain text.** Use disposable, spending-limited credentials for internal tests.

- Protect provider keys and sign-in tokens with Android Keystore or iOS Keychain. Keep only references in configuration. Resolve secrets for the intended provider at request time, without exporting them to child processes.
- Test clean installs, restart, sign-out and key removal on both platforms. Check configuration files, backups, logs, exports and child environments for secrets.
- Update the offline and published policies and recheck Play Data safety against the shipping build before lifting this restriction.

## Before review

- Publish the matching privacy policy. Test **Report a bug** in Settings, the public warning, GitHub sign-in (including two-factor authentication), issue creation and return to chat on the shipping build. Verify that Coddy sends no answer, chat or credentials to GitHub. Assign reviewers for incoming issues. A public GitHub account requirement can prevent some users from reporting. Do not assume that an embedded page alone satisfies Google Play. If a user cannot report without leaving the app, resolve this before submission.
- Check each enabled provider/model and the shipping profile. Do not assume the prototype provider filters or system instruction apply to either shipping app. Test both direct requests and untrusted instructions in imported files. Address unsafe results or restrict the supported models before launch. Reassess the content rating, especially online content, against actual outputs.
- Recheck Data safety for provider authentication, prompts, tool results, files and images. Account for the optional GitHub WebView, its cookies and connection data, and the public issue text and author. Check sharing exceptions separately. Revoking provider consent does not erase provider records or delete a GitHub issue.
- Confirm Play App Signing, record both certificate fingerprints and keep the upload key backed up outside Git. Test Play-delivered splits on a physical device, a 16 KiB device and a large screen. Check English and Russian first launch, the actual provider-access and policy flow, restart, the file picker, chat, permissions, reports and cancellation. Review pre-launch findings.

## App access

Obtain a provider-authorized, isolated review account or credential with a spending cap. Keep it available for repeat reviews without OTP, personal payment, IP restrictions or registration. Never use an operator's own key or include credentials in a listing, report, source file, screenshot or video. Do not ask a reviewer to supply a key. Confirm the instructions work from a clean install in the reviewer region. Provide credentials only through the review team's private fields.

Prepare reviewer instructions against the actual shipping build and provisioned provider. Verify sign-in, provider consent and reporting behavior before submission; do not assume the emulator smoke flow applies to either app. Supported web sign-in opens an external HTTPS browser.

## Foreground service declaration

Keep `specialUse` under review. The [Play policy](https://support.google.com/googleplay/android-developer/answer/13315670#foreground_service) requires a user-beneficial core feature, a perceptible or user-initiated start, a stop control, a reason the task cannot wait, and a bounded lifetime. A manifest entry does not establish eligibility. Recheck the [declaration requirements](https://support.google.com/googleplay/android-developer/answer/13392821?hl=en) on the submission date. If this use does not qualify, remove background monitoring and the service declaration and permissions before submission. Do not relabel polling as a file transfer.

**Draft for App content.** While an agent is active, the user can ask Coddy to watch for decisions and results while using another app. The service reads only the selected agent’s current activity, revision and event. It does not run the model, transfer a project or relay conversations. A deferred job can miss a short permission or question wait and leave work blocked until the user returns. An interruption can also hide the outcome. The ongoing notification identifies the watch and offers **Stop monitoring**. The watch ends on inactivity, loss of contact or notification access, disconnect, user stop or the ten-minute limit. It does not restart after process death. [Durable catch-up](https://github.com/coddy-project/coddy-agent/issues/959) is separate.

**Device record.** Record the candidate version, digest, Play track, device, OS, WebView, timestamps, observed states and failures. Repeat on a physical phone and tablet with local and confirmed remote turns. Use synthetic data. A local debug APK or the smoke profile cannot establish Play delivery or physical-device behavior.

| Exercise | Check |
| --- | --- |
| Fresh install, Android 13+, denied permission and blocked channel | No prompt on launch. Request only after **Monitor in background** and **Start monitoring**. Denial explains settings. Chat works without a service. |
| Home immediately, then repeat after starting a watch | No implicit start. With a watch, check the ongoing notification, rotate, return to the same activity, then background again. Verify actual agent progress separately. |
| Permission, question, success, failure and chat cancellation | Hold each state across a poll. Check generic alerts, no prompt, answer, token, address or ID, no approval action. The agent reports cancellation as an error. Verify the service ends. |
| Stop and restart during work, then reach 10 minutes | Stop from the notification and from the app. No cancellation or automatic restart. The original deadline still applies. Confirm no service or background traffic after expiry. |
| Old server, missing token, loss of contact, A to B to Local | Explain unavailable alerts. Check request counts on both servers, including a delayed reply after disconnect. No new checks or stale alerts from A. No automatic retry of the turn. |
| Process death and widget | Kill the process, complete a remote turn, then reopen. No revival or replay. The widget retains a dated local snapshot, never remote activity. |

**Video for review.** Record the Play candidate from a clean start. Show a long synthetic turn, the monitoring explanation, permission grant, Home, the ongoing notification and a decision alert. Expand the notification and tap **Stop monitoring**. Show that the watch is gone and the turn is still open, then cancel in chat. Check the recording for secrets and provide a reviewer-accessible link in App content. Block submission until the candidate recording and device results are available.

### Emulator findings for [#21](https://github.com/coddy-project/coddy-mobile/issues/21)

Tests used stock debug APKs on an Android 16 x86_64 emulator (API 36, WebView 133.0.6943.137) with synthetic data. These were local installs, not Play builds.

On `ba06152` the system asked for notifications at launch. After #29 (`3b92ee1`) it asked when the web page loaded, covering the provider consent screen before any turn. With the fix the consent screen opened without a notification prompt. Both sides of the comparison used the same agent (`c6b248e5e4553a894a48f429472b210080895fef`). Fixed APK SHA-256: `c7015c0933e02e176e40d040f80326418887d70ee696d03f0bdde7cf3668ee8c`.

![Provider consent screen before and after the fix](assets/android-monitoring-permission.png)

On the fixed APK, denying notifications left the service off. Granting access started the requested watch. Stopping from the app or notification did not cancel the active work or restart monitoring. With a confirmed synthetic remote held active, the service ended at the ten-minute limit (598 seconds after checking foreground promotion about three seconds into the watch). The request count stayed at 322 over the next six seconds. A new watch worked after an observed inactive state. HTTP 503 ended the watch with a generic alert. HTTP 404 stopped polling until **Check again**. After switching A to B and then disconnecting B, the respective counters stayed at 352 and 10 over six-second checks.

Killing the app process during a watch and completing the remote turn while it was gone produced neither a resumed service nor a replayed notification on reopening. The server count remained at 371. Repeat on the Play candidate, including channel blocking, real network loss, launcher widget layout and an in-place upgrade.

Earlier checks and the recording used the 1.5.73 agent revision `bbce22a464c9fbfd7f9feab2156b87f1399ec0b2` (APK SHA-256 `659bad47609b73c0fe2b7b3c3b241e50bb34b622455d1ce0578ee76299bf1cef`).

- **Local agent.** Going Home immediately after sending did not start a watch. After returning, starting and then stopping the watch from the notification left the chat running. Rotation kept the same service during a later watch. Chat cancellation ended the watch and produced the combined failure/cancellation alert. [Emulator recording](assets/android-monitoring.mp4) (28 seconds, pauses shortened, permission already granted).
- **Confirmed test servers.** Synthetic status changes produced permission, question, completion and failure alerts without chat text. The widget's stored local event and timestamp did not change during the remote events. This checks stored data, not launcher layout.

## Provider transport and Data safety

For the stock Android app, verify that the on-device Go agent uses HTTPS with certificate validation for provider requests to hosts outside the device. This includes model catalogs, sign-in requests and chat data such as prompts and attachments. Retries and redirects must follow the same policy. An off-device proxy must use HTTPS. The app allows HTTP to numeric loopback addresses on the device only when the connection is direct, which includes the local end of a user-configured SSH forward. A loopback proxy can carry provider HTTPS; the provider connection still uses TLS. The app does not verify how a local service forwards data after receiving it.

This scope does not establish how a remote agent talks to its providers, how the chosen provider retains data, or whether every other app flow uses encryption. The app's connection to a remote agent, external browser pages, reports and other outbound traffic need their own review. The loopback WebView bridge and Android Keystore are separate from transport to providers. Review the exact release build and the remaining flows in #20 before answering the app-wide encryption-in-transit question; a stock-host fixture is not device or Play Console evidence.

## Closed test

Create a closed track in Play Console. Select countries, configure a tester list or Google Group and a private feedback address, then upload the signed AAB. Complete the app content declarations and submit the track for review. After approval, send the opt-in link to eligible testers. Ask testers to join and install with the same Google account. An invitation alone does not count.

For this personal account, keep at least 12 testers continuously opted in for 14 days. Recruit extra participants in case someone leaves. Use Play Console's count and dates. Internal testers do not replace closed testers. Ask for feedback on the tasks above, record actual devices and failures without keys or private projects, and distribute fixes with increasing version codes. Apply for production access only when Play permits it. Summarize actual engagement, feedback, fixes and remaining risks; do not invent review results.
