<p align="center">
  <a href="https://github.com/coddy-project/coddy-mobile/actions/workflows/build.yaml"><img src="https://github.com/coddy-project/coddy-mobile/actions/workflows/build.yaml/badge.svg?branch=main" alt="Mobile builds" /></a>
  <a href="android/README.md"><img src="https://img.shields.io/badge/Android-8.0%2B-26734d?logo=android&logoColor=white" alt="Android 8 or later" /></a>
  <a href="ios/README.md"><img src="https://img.shields.io/badge/iOS-17%2B-333344?logo=apple&logoColor=white" alt="iOS 17 or later" /></a>
  <a href="https://github.com/coddy-project/coddy-agent"><img src="https://img.shields.io/badge/engine-Coddy-6951bb?logo=go&logoColor=white" alt="Coddy agent core" /></a>
</p>

<p align="center">
  <picture>
    <source media="(prefers-color-scheme: dark)" srcset="docs/assets/coddy-mobile.svg" />
    <img src="docs/assets/coddy-mobile-light.svg" alt="Coddy Mobile" width="524" />
  </picture>
</p>

<p align="center">
  <strong>Run the Coddy agent on Android and iPhone.</strong><br />
  Import a ZIP, ask questions about the code and edit files on your phone.<br />
  The app runs the Go agent and the same web UI as <a href="https://github.com/coddy-project/coddy-agent">Coddy</a>. No separate Coddy server is required.
</p>

| Android · Choose a provider | iPhone · Read a project file | Android · Continue a chat |
|:---:|:---:|:---:|
| <img src="docs/assets/android-start.png" alt="First-run provider picker" width="254" /> | <img src="docs/assets/ios-read.png" alt="A read tool call in the iPhone simulator" width="254" /> | <img src="docs/assets/android-read.png" alt="The Android composer below a tool result" width="254" /> |

The screenshots show the Russian UI. The file examples use a scripted test provider and the real `read` tool. In a normal build, **the model runs at your provider**. It can receive prompts and file contents. Use a disposable key and a test project while this is a development build.

## Try it

1. Download the [mobile release](https://github.com/coddy-project/coddy-mobile/releases) with the same version as Coddy Agent, use a [CI build](https://github.com/coddy-project/coddy-mobile/actions/workflows/build.yaml), or [build it locally](docs/build.md). Device packages need signing. CI builds Android by default. For iOS, [build locally](docs/build.md#ios) or [enable iOS in CI](docs/ci.md). The arm64 simulator app runs on Apple Silicon only.
2. Review the [privacy policy](https://coddy.dev/privacy/mobile/) and decide whether to allow provider requests. Configure a provider in the standard Coddy settings; supported web sign-in opens an external HTTPS browser. Check the selected provider and model, then ask `Read README.md` to inspect an imported project.
3. Use **Import ZIP** on Android or iPhone, and check the owner before uploading. On a build with portable archive support, export through the system save picker. See [ZIP transfer](docs/usage.md#import-or-save-a-zip).

The default stock pin predates portable ZIP integration, so its compatibility build cannot import or save portable archives through the native picker. See [build instructions](docs/build.md) for the warning and the override after a compatible agent revision is merged.

Android and iOS run the same stock Coddy server, UI, configuration and provider authentication inside the native app. Only the Android emulator smoke profile uses the restricted prototype engine. Platform integration and background execution must be verified on the target device. See [Using the app](docs/usage.md) and [Data and security](docs/architecture.md).

## Build from source

Use a local clone of `coddy-agent`. The staging script exports a pinned commit and embeds the upstream PWA. Linux and macOS default to the stock profile used by both shipping apps. It does not modify the clone or include uncommitted changes.

```bash
export CODDY_AGENT=/absolute/path/to/coddy-agent
SOURCE=$(./stage.sh) && export SOURCE
./build-core.sh test
```

| Target | Host | Build after staging |
|---|---|---|
| Android APK | Linux x86_64 with SDK and NDK | `./build-core.sh android && SIGNING=unsigned ./android/build.sh` |
| iPhone app | Apple Silicon with Xcode | `./build-core.sh iphoneos && ./ios/build.sh iphoneos` |
| iPhone simulator | Apple Silicon with Xcode | `./build-core.sh iphonesimulator && ./ios/build.sh iphonesimulator` |

[Build prerequisites and tests](docs/build.md) · [Android host](android/README.md) · [iOS host and widget](ios/README.md)

## Documentation

- [Guide index](docs/README.md) - setup, storage, imports and platform limits;
- [Builds and releases](docs/ci.md) - follow Coddy Agent release tags and verify the source revisions;
- [Android App Bundle](docs/android-release.md) and [Play review checklist](docs/play-review.md) - sign, validate and test a release;
- [App Store and Google Play](docs/stores.md) - prepare signed releases and plan the first review.
