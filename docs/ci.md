# Mobile CI

[Mobile build](../.github/workflows/build.yaml) runs on pushes to mobile `main`, on pull requests, on calls from `coddy-agent`, and on manual dispatches to mobile `main`. Push and PR runs use the agent revision pinned in `stage.sh`. On manual runs, leave `agent_sha` blank to use that pin or supply a full 40-character lowercase hexadecimal commit SHA:

```sh
gh workflow run build.yaml --repo coddy-project/coddy-mobile --ref main -f agent_sha="$sha"
```

Each job fetches the complete `main` history from the fixed public origin `coddy-project/coddy-agent`. It rejects invalid IDs, non-commit objects, and commits not reachable from the fetched `main`, then checks out the selected commit detached before building. It never substitutes the latest agent `main` for the requested commit. The mobile patch and toolchain must still be compatible with the selected revision; the build fails if the patch no longer applies. For local builds, `CODDY_AGENT_SHA` selects a commit from the local `CODDY_AGENT` clone, and `./stage.sh --print-revision` prints the selection without staging. The upstream ancestry check is enforced by CI, not by the offline staging script.

## Builds from coddy-agent

The [agent workflow](https://github.com/coddy-project/coddy-agent/blob/main/.github/workflows/mobile.yaml) calls `coddy-project/coddy-mobile/.github/workflows/build.yaml@main` with `agent_sha` on each push to agent `main`. The caller needs only `contents: read`. Do not pass `secrets: inherit`, a personal token or a deploy key. Both repositories must allow GitHub Actions and the public reusable workflow.

GitHub runs the jobs in the caller's context. Find the logs and downloads under **Actions** in **coddy-agent** for these builds. For pushes, pull requests and manual runs in **coddy-mobile**, look under **Actions** here. The checkout step explicitly selects the mobile repository. Calls use the mobile `main` branch, while native mobile runs check out the event SHA. Check `provenance.txt` for both actual source commits. To reproduce an agent build, pass the recorded `agent_sha` in the manual command above, and check the recorded mobile revision if the wrapper has moved since then.

## Jobs and artifacts

- **Linux** (`ubuntu-24.04`) runs the mobile Go tests with `-race` and publishes `coddy-unsigned.apk` for `arm64-v8a` and `x86_64`, with 16 KiB alignment. Sign a copy locally before installing it; see the [Android notes](../android/README.md).
- **Apple Silicon** (`macos-15`) publishes `coddy-iphoneos-unsigned.zip` with the plain device app, `coddy-iphoneos-widget-unsigned.zip` with the device app, widget extension and App Group entitlements, and `coddy-iphonesimulator-arm64.zip` with the ad hoc signed simulator app and its `libcoddy.a`/`libcoddy.h`. Only the simulator build is installable as-is, on an arm64 simulator. CI does not use a paid Apple Developer account or create an IPA; physical devices require appropriate local signing and provisioning. See the [iOS notes](../ios/README.md).

Download the per-platform artifact from the run page. Each contains `provenance.txt` (including both checkout revisions, the fetched agent `main` tip, the run link, and toolchain details) and `SHA256SUMS`. From the extracted artifact directory, run `shasum -a 256 -c SHA256SUMS`. The checksums and provenance are build records, not signed attestations. Artifacts expire after 14 days. The workflow uses standard hosted runners, not paid signing services or larger runners; private-repository runner usage remains subject to GitHub billing.
