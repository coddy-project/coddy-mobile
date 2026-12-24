# Coddy Mobile documentation

[Project home](../README.md) · [Coddy agent](https://github.com/coddy-project/coddy-agent)

| I want to… | Read |
|---|---|
| Set up a provider, import a ZIP, review a turn or use a widget | [Using the app](usage.md) |
| Check which data stays on the phone and which tools the model can call | [Architecture and security](architecture.md) |
| Build both targets, sign test packages or run smoke tests | [Build and test](build.md) |
| Change Android SDK paths, ABIs, debug signing or foreground behavior | [Android host](../android/README.md) |
| Run the iOS simulator or provision the app and widget | [iOS host](../ios/README.md) |
| Connect the repositories, trigger a build or trace an artifact to its commits | [GitHub Actions](ci.md) |
| Plan TestFlight, Play testing and store review | [Store releases](stores.md) |

Both apps use the [shared overlay](../mobile-core/host.patch). Only the Android emulator smoke build uses [mobile.patch](../mobile.patch). When updating that revision, check the picker, HTTP restrictions and provider transport before testing both hosts. A successful build alone does not check these boundaries.
