# Mobile CI

CI builds Android by default. To include iOS in pull requests, pushes, manual runs and releases, set the repository Actions variable `MOBILE_IOS_ENABLED` to `true`. Set it to `false` or remove it to pause iOS. This does not remove published files or affect local builds. After enabling iOS, dispatch `release.yaml` on `main` for an existing tag to add its missing archives.

[Mobile build](../.github/workflows/build.yaml) runs on pushes to mobile `main`, on pull requests, on calls from the mobile release workflow, and on manual dispatches to mobile `main`. Push and PR runs use the agent revision pinned in `stage.sh`. On manual runs, leave `agent_sha` blank to use that pin or supply a full 40-character lowercase hexadecimal commit SHA:

```sh
gh workflow run build.yaml --repo coddy-project/coddy-mobile --ref main -f agent_sha="$sha"
```

Each job fetches the complete `main` history from the fixed public origin `coddy-project/coddy-agent`. It rejects invalid IDs, non-commit objects, and commits not reachable from the fetched `main`, then checks out the selected commit detached before building. It never substitutes the latest agent `main` for the requested commit. The selected profile overlays and toolchain must be compatible with the selected revision; staging fails if a required patch no longer applies. For local builds, `CODDY_AGENT_SHA` selects a commit from the local `CODDY_AGENT` clone, and `./stage.sh --print-revision` prints the selection without staging. The upstream ancestry check is enforced by CI, not by the offline staging script.

## Releases from Coddy Agent

After the signed Coddy Agent assets are published, [Publish mobile tag](https://github.com/coddy-project/coddy-agent/blob/main/.github/workflows/mobile.yaml) pushes an annotated `X.Y.Z` tag to the current mobile `main` commit. The annotation records `Coddy Agent X.Y.Z <agent-commit>`. Only the sender uses the dedicated `MOBILE_DEPLOY_KEY` secret in `coddy-agent`. Its public key belongs to this repository as a write-enabled SSH deploy key. Never reuse the Homebrew key. A push to mobile `main` alone does not bump the version.

[Mobile release](../.github/workflows/release.yaml) checks both commits against their respective `main` histories, the upstream tag and the published release. It creates a [GitHub Release](https://github.com/coddy-project/coddy-mobile/releases) here before starting the builds. The tagged mobile sources and the exact upstream agent commit override the normal staging pin. When enabled, iOS publishes independently of Android. Consult the linked run for build status. Only the release jobs can create the release and attach files; compilation uses read-only repository permissions.

The release includes a non-debuggable unsigned Android APK and AAB, the matching `coddy-mobile-android-X.Y.Z-native-debug-symbols.zip` on builds with [native symbols](android-release.md#native-crash-reports). With iOS enabled, it also includes two unsigned iPhone archives and an arm64 simulator archive. Each platform has its own `*-provenance.txt` and `*-SHA256SUMS`. Download all files for one platform into a directory and run `shasum -a 256 -c coddy-mobile-android-X.Y.Z-SHA256SUMS` there (substitute `ios` for Apple builds). Files on the release do not expire with the CI downloads. After Android publication, a [separate workflow](android-release.md#play-upload-signing-in-github-actions) adds the upload-signed `coddy-mobile-android-X.Y.Z.aab` and its `.aab.sha256` file. With `PLAY_INTERNAL_ENABLED=true`, the workflow then [rolls out the signed AAB to Google Play Internal testing](play-internal.md) and checks that Play lists it as published.

The version string is the release tag. The Android version code is `major * 10000000 + minor * 10000 + patch` (minor below 1000, patch below 10000, result from 1 through 2100000000). The iOS app and widget use the same release version. The compile jobs do not have signing credentials.

If the mobile tag is missing, repeat delivery from the agent repository. If the tag exists, use the second command to complete missing platforms or files, without moving the tag or replacing existing assets:

```sh
gh workflow run mobile.yaml -R coddy-project/coddy-agent --ref main -f tag=X.Y.Z
gh workflow run release.yaml -R coddy-project/coddy-mobile --ref main -f tag=X.Y.Z
```

A conflicting tag stops publication. If the tagged sources cannot build, fix `main` for the next release rather than moving the tag.

## Jobs and artifacts

- **Linux** (`ubuntu-24.04`) runs the mobile Go tests with `-race` and publishes `coddy-unsigned.apk` for `arm64-v8a` and `x86_64`, with 16 KiB alignment, plus `coddy-native-debug-symbols.zip`. Tagged builds compare the two symbol archives and test the AAB metadata and universal APK with a disposable key. Sign a copy locally before installing it; see the [Android notes](../android/README.md).
- **Apple Silicon** (`macos-15`, optional) publishes `coddy-iphoneos-unsigned.zip` with the plain device app, `coddy-iphoneos-widget-unsigned.zip` with the device app, widget extension and App Group entitlements, and `coddy-iphonesimulator-arm64.zip` with the ad hoc signed simulator app and its `libcoddy.a`/`libcoddy.h`. Only the simulator build is installable as-is, on an arm64 simulator. Pull requests also run the consent, provider picker and ZIP import checks on a disposable simulator. CI does not use a paid Apple Developer account or create an IPA; physical devices require appropriate local signing and provisioning. See the [iOS notes](../ios/README.md).

Download the per-platform artifact from the run page. Each contains `provenance.txt` (including both checkout revisions, the fetched agent `main` tip, the run link, and toolchain details) and `SHA256SUMS`. From the extracted artifact directory, run `shasum -a 256 -c SHA256SUMS`. The checksums and provenance are build records, not signed attestations. Artifacts expire after 14 days. The workflow uses standard hosted runners, not paid signing services or larger runners; private-repository runner usage remains subject to GitHub billing.
