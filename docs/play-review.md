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

The manifest declares `specialUse`. Verify whether the shipping profile actually uses the service, and assess eligibility against [Google's requirements](https://support.google.com/googleplay/android-developer/answer/13392821). Base any declaration and video on observed behavior of the release build; do not promise background execution.

## Provider transport and Data safety

For the stock Android app, verify that the on-device Go agent uses HTTPS with certificate validation for provider requests to hosts outside the device. This includes model catalogs, sign-in requests and chat data such as prompts and attachments. Retries and redirects must follow the same policy. An off-device proxy must use HTTPS. The app allows HTTP to numeric loopback addresses on the device only when the connection is direct, which includes the local end of a user-configured SSH forward. A loopback proxy can carry provider HTTPS; the provider connection still uses TLS. The app does not verify how a local service forwards data after receiving it.

This scope does not establish how a remote agent talks to its providers, how the chosen provider retains data, or whether every other app flow uses encryption. The app's connection to a remote agent, external browser pages, reports and other outbound traffic need their own review. The loopback WebView bridge and Android Keystore are separate from transport to providers. Review the exact release build and the remaining flows in #20 before answering the app-wide encryption-in-transit question; a stock-host fixture is not device or Play Console evidence.

## Closed test

Create a closed track in Play Console. Select countries, configure a tester list or Google Group and a private feedback address, then upload the signed AAB. Complete the app content declarations and submit the track for review. After approval, send the opt-in link to eligible testers. Ask testers to join and install with the same Google account. An invitation alone does not count.

For this personal account, keep at least 12 testers continuously opted in for 14 days. Recruit extra participants in case someone leaves. Use Play Console's count and dates. Internal testers do not replace closed testers. Ask for feedback on the tasks above, record actual devices and failures without keys or private projects, and distribute fixes with increasing version codes. Apply for production access only when Play permits it. Summarize actual engagement, feedback, fixes and remaining risks; do not invent review results.
