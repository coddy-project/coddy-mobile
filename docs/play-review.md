# Play review and closed testing

Use [the release bundle instructions](android-release.md), not a debug APK. Check the listing name, application ID `dev.coddy.mobile`, territories and developer contact against the final bundle and [privacy policy](https://coddy.dev/privacy/mobile/). Do not send a release for review until each gate below passes.

## Before review

- Publish the matching privacy policy. Test the response flag, public warning, GitHub sign-in (including two-factor authentication), issue creation and return to chat on the shipping build. Verify that Coddy sends no answer, chat or credentials to GitHub. Assign reviewers for incoming issues. A public GitHub account requirement can prevent some users from reporting. Do not assume that an embedded page alone satisfies Google Play. If a user cannot report without leaving the app, resolve this before submission.
- Check the provider filters with each enabled provider/model. The mobile system instruction asks the model to refuse harmful content. It is not a reliable output filter. Test both direct requests and untrusted instructions in imported files. Address unsafe results or restrict the supported models before launch. Reassess the content rating, especially online content, against actual outputs.
- Recheck Data safety for provider authentication, prompts, tool results, files and images. Account for the optional GitHub WebView, its cookies and connection data, and the public issue text and author. Check sharing exceptions separately. Revoking provider consent does not erase provider records or delete a GitHub issue.
- Confirm Play App Signing, record both certificate fingerprints and keep the upload key backed up outside Git. Test Play-delivered splits on a physical device, a 16 KiB device and a large screen. Check English and Russian first launch, declining and accepting provider access, offline policy access, withdrawal, restart, the file picker, chat, permissions, reports and cancellation. Review pre-launch findings.

## App access

Obtain a provider-authorized, isolated review account or credential with a spending cap. Keep it available for repeat reviews without OTP, personal payment, IP restrictions or registration. Never use an operator's own key or include credentials in a listing, report, source file, screenshot or video. Do not ask a reviewer to supply a key. Confirm the instructions work from a clean install in the reviewer region. Provide credentials only through the review team's private fields.

Suggested instructions for the reviewer (replace the provider and model with the ones actually provisioned):

> No Coddy account is required. Review the data sharing screen, then tap Allow and continue. Choose [provider], enter the supplied test key and select [model]. Save the settings. Ask the assistant to read README.md and summarize the sample project. Approve the read if prompted. To report a response, tap the flag below it, read the warning and tap Open GitHub. This opens a blank public issue inside Coddy. A GitHub account is required to post. Do not include private data. Tap Close to return. To stop provider access, open Settings, Privacy policy, Withdraw consent.

To test another project, run `python3 tests/review_project.py` and give the reviewer the resulting `build/reviewer-sample.zip` if the review channel supports it. A ZIP is optional. On Android, long-press the chat to choose **Import project ZIP** or use **Import ZIP** in desktop mode. Ask the agent to read the imported `timer.py`, explain why 60 seconds is wrong, and propose a fix. Inspect the diff and accept or reject it. Do not claim that Coddy runs tests on the device.

## Foreground service declaration

The manifest declares `specialUse`. Confirm eligibility against [Google's requirements](https://support.google.com/googleplay/android-developer/answer/13392821) before relying on this description. If the task can be deferred, reconsider the service rather than selecting another type for convenience.

> While the app is visible it detects an active coding task started by the user. A foreground service checks the local task status every two seconds and shows an ongoing notification. It can notify the user when a file operation needs approval, a question requires input or the task finishes. Without monitoring, the user may miss a pending approval while another app is open. The notification opens Coddy, where the user can stop the task. Monitoring stops on the next inactive poll, on a polling error or after ten minutes. The time limit applies to monitoring, not to the underlying model request.

Record the actual release on a test device. Start a task long enough to show the ongoing notification, switch apps, show the notification, return through it, tap Stop and show that monitoring ends. Provide a reviewer-accessible video free of secrets. A store promo is not evidence of this workflow.

## Closed test

Create a closed track in Play Console. Select countries, configure a tester list or Google Group and a private feedback address, then upload the signed AAB. Complete the app content declarations and submit the track for review. After approval, send the opt-in link to eligible testers. Ask testers to join and install with the same Google account. An invitation alone does not count.

For this personal account, keep at least 12 testers continuously opted in for 14 days. Recruit extra participants in case someone leaves. Use Play Console's count and dates. Internal testers do not replace closed testers. Ask for feedback on the tasks above, record actual devices and failures without keys or private projects, and distribute fixes with increasing version codes. Apply for production access only when Play permits it. Summarize actual engagement, feedback, fixes and remaining risks; do not invent review results.
