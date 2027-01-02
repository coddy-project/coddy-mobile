# Play review and closed testing

Use [the release bundle instructions](android-release.md), not a debug APK. Check the listing name, application ID `dev.coddy.mobile`, territories and developer contact against the final bundle and [privacy policy](https://coddy.dev/privacy/mobile/). Do not send a release for review until each gate below passes.

## Mobile credential storage before Production

**Block Production while provider secrets can persist in plain text.** Use disposable, spending-limited credentials for internal tests.

- Protect provider keys and sign-in tokens with Android Keystore or iOS Keychain. Keep only references in configuration. Resolve secrets for the intended provider at request time, without exporting them to child processes.
- Test clean installs, restart, sign-out and key removal on both platforms. Check configuration files, backups, logs, exports and child environments for secrets.
- Update the offline and published policies and recheck Play Data safety against the shipping build before lifting this restriction.

## Before review

- Publish the matching privacy policy. To report a problem with an AI answer, use **Settings > Report a bug**. Read the public posting warning, tap **Open GitHub** and describe the problem in your own words. Verify on the shipping build that Coddy does not attach the answer, chat or credentials. Test GitHub sign-in (including two-factor authentication), issue creation and return to chat. Check what happens without a GitHub account. If a user cannot report without leaving the app, resolve this before submission. Assign reviewers for incoming issues.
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

This scope does not establish how a remote agent talks to its providers, how the chosen provider retains data, or whether every other app flow uses encryption. The app's connection to a remote agent, external browser pages, reports and other outbound traffic need their own review. The loopback WebView bridge and Android Keystore are separate from transport to providers. [Compare the policies](#compare-the-policies) and complete the [Data safety and User Data checklist](#data-safety-and-user-data-checklist) on the exact release build before answering the app-wide encryption question. A stock-host fixture is not device or Play Console evidence.

## Compare the policies

Android CI compares [the bundled text](../mobile-ui/mobile-policy.txt) with a [snapshot](../tests/fixtures/mobile-policy.html) from [the site repository](https://github.com/coddy-project/coddy-project.github.io/blob/9c29ad800c6a6f3336bf6ace42d479d16216233f/privacy/mobile/index.html). Run `python3 -B -m unittest discover -s tests -p 'test_mobile_policy.py'` offline. The check compares the policy heading (`h1`), ordered section headings and paragraphs, link targets, visible date and `time` metadata. The snapshot also defines the clickable text for each link. The check ignores navigation, line wrapping and inline formatting. A difference prints the affected blocks and exits nonzero.

CI cannot detect a site-only edit. From a trusted checkout of the candidate's mobile commit, check the deployed page and its English-language mirror under `/ru/` after publication and before submission. Run from the repository root, outside PR automation:

```sh
mkdir -p build &&
curl -fsS https://coddy.dev/privacy/mobile/ -o build/policy.html &&
curl -fsS https://coddy.dev/ru/privacy/mobile/ -o build/policy-ru.html &&
python3 -B scripts/check_mobile_policy.py build/policy.html build/policy-ru.html
```

Confirm both addresses serve public HTML with HTTP 200. Open both in a browser to check visibility and follow the links. Open the policy offline on the installed build too. To refresh the snapshot, review the site change and link labels, copy its `privacy/mobile/index.html` verbatim, update the source commit link above and run both checks. Do not copy the bundle into the fixture to silence a difference.

## Data safety and User Data checklist

Use the [Data safety form definitions](https://support.google.com/googleplay/android-developer/answer/10787469?hl=en) and [User Data policy](https://support.google.com/googleplay/android-developer/answer/10144311?hl=en). Internal-only testing is exempt from the form. Complete it before Closed testing. This worksheet records what to verify, not submitted Console answers.

| Flow and purpose | Recipient and data to check | Choice, retention and deletion |
| --- | --- | --- |
| Provider sign-in, refresh and model discovery (account management and app functionality) | Selected provider, sign-in service, external browser and any configured proxy. Check key or token, account identifiers, requested catalog, IP and connection metadata **before the first prompt**. | Sign-in method varies. Provider access requires consent. Session secrets expire at process exit; saved secrets use Keystore protection. Remove local credentials, revoke at the issuer and confirm provider and browser retention separately. |
| Generate replies and run tools (app functionality) | Provider and downstream model services receive prompts, history and tool results. Check messages, other user-generated content, paths, source, files and photos, including images read from a ZIP. | Prompts are core to chat. Files and images need separate review: the agent can read across imports. Local import alone sends nothing to a model. Local copies and chats have no automatic expiry. Clear app storage or uninstall; the original ZIP remains. Ask the provider about logs, retention and deletion. |
| [ZIP preview and import](usage.md#import-or-save-a-zip) (app functionality) | The local agent previews the file on the device. The selected remote agent receives the entire ZIP for preview, before import confirmation. Preview and import alone do not send the archive to a model. | With synthetic files, compare cancellation before and after preview. Check what the user sees before upload. Cancelling cannot recall bytes already sent. Verify retention and deletion with the server operator. |
| Save or share a ZIP (app functionality) | Exports are unencrypted. Test source files, a session with messages, tool results and attachments, and a full project with chat history. **Save** writes to the selected storage provider, which may sync to the cloud. **Share** on the saved file gives the selected app access to it. | Check cancellation, partial files and deletion outside Coddy. Record which app initiates each handoff and what the recipient can read. Assess any user-initiated sharing exception separately for preview, Save and Share. |
| Optional remote agent and background status (app functionality) | Approved server receives the token if supplied, requests, messages, attachments and tool data. Its provider can receive context. Status polls send the bearer to the server even when the app is in the background. | Check native confirmation, Session only and Remember. Disconnect stops monitoring, not remote work. Forget removes local records; revoke on the server. Obtain retention and deletion terms from the operator and its providers. |
| Optional Settings > Report a bug (support) | Opening the separate WebView exposes IP, connection data and cookies to GitHub. Check sign-in and asset hosts. Posting makes the user name and submitted text public to maintainers and everyone else. | Test cancellation before opening and before posting. Check isolated storage and cleanup on Android 9+; cookies can persist on Android 8. Ask GitHub about retention and removal. Withdrawal and uninstall cannot retract a post. |
| Optional [Android troubleshooting details](android-recovery.md#troubleshooting-details) (support) | The app the user selects in the Android share sheet receives the previewed text: app version, agent revision, Android release and API level, WebView version and a fixed error code. | Test cancellation at the preview and share sheet. Coddy does not upload the report. Check the selected app's handling, retention and deletion separately. |

- [ ] Record the version code, bundle digest, mobile and agent revisions, device, Android/WebView versions, date and result per path. Use synthetic markers. Keep accounts, credentials, private URLs, raw captures and Console exports out of Git and public issues.
- [ ] Map each observed field to the current form's types and purposes across all distributed variants. Count off-device transfers even with a user-supplied key or ephemeral processing. Claim ephemeral processing only for documented real-time, memory-only use. Exclude local-only processing. Mark a type optional only if all users can avoid it without losing primary functionality.
- [ ] Decide sharing separately, including transfers to another app, SDKs and onward transfers. Record evidence for each exception: processing solely under the developer's instructions, a specific action with an expected recipient and payload, or qualifying disclosure and consent. Do not extend an exception for posting to background requests. Assess who controls each WebView flow before applying the open-web exception.
- [ ] Test a fresh start and upgrade, decline, restart, sign-in, catalog, chat, retry, withdrawal and failed-save recovery. Verify no binary update request to GitHub on startup. Internal 1.5.73 can make this request independently of reports; check older distributed builds separately. Confirm the local WebView and public report never copy provider credentials or chat content into the report.
- [ ] Before answering **encryption in transit**, verify [provider transport](#provider-transport-and-data-safety), proxy and redirect rejection, remote requests and polling, local forwards, browser sign-in, GitHub resources, enabled tools and other library traffic. Record each destination and TLS result, including unverified downstream hops. Keystore protects saved secrets at rest, not chats or transport. Resolve unexplained traffic and insecure paths before submission.
- [ ] Verify a public, non-geofenced policy URL, publisher identity, contact and deletion instructions. Check permission denial and a prominent disclosure before unexpected sensitive access, including background collection. Require affirmative consent, never dismissal. No Coddy account is required; reassess account deletion if account creation changes.
- [ ] Compare the [chosen build](https://github.com/coddy-project/coddy-mobile/issues/23) with both policies and reconcile the private form with the observed data flows. Keeping the existing GitHub form and removing the automatic update check do not broaden provider consent v4. If provider access expands to new recipients or data, [revise both summaries and the consent version](architecture.md#consent-and-bug-reports) and verify that an old receipt cannot authorize the new flow.

## Closed test

Create a closed track in Play Console. Select countries, configure a tester list or Google Group and a private feedback address, then upload the signed AAB. Complete the app content declarations and submit the track for review. After approval, send the opt-in link to eligible testers. Ask testers to join and install with the same Google account. An invitation alone does not count.

For this personal account, keep at least 12 testers continuously opted in for 14 days. Recruit extra participants in case someone leaves. Use Play Console's count and dates. Internal testers do not replace closed testers. Ask for feedback on the tasks above, record actual devices and failures without keys or private projects, and distribute fixes with increasing version codes. Apply for production access only when Play permits it. Summarize actual engagement, feedback, fixes and remaining risks; do not invent review results.
