# Architecture and security

Coddy Mobile is an embedded prototype, not a hardened isolation boundary. Use test projects and disposable, spending-limited keys. The checks described here have not had an independent security audit. For operation and imports see [usage](usage.md); for reproducible staging and platform builds see [build](build.md).

## Profiles and startup

On Linux, staging defaults to the Android profile. Android links the stock `cmd/coddy` server into the JNI library and starts `runServeContext`, with every shipped build tag except `cli`. It serves the stock SPA, configuration and provider authentication. The app uses a normal `config.yaml` and account credentials in its private storage. On upgrade it attempts a one-time import of legacy mobile settings when no stock config exists; an existing stock config takes precedence. This is not a migration of all app data. Supported web sign-in opens an external HTTPS browser.

macOS defaults to the prototype profile, used by iOS. The Android emulator smoke build also uses this older engine. Select a profile explicitly with `CODDY_MOBILE_TARGET=android` or `prototype`. The sections below describe the prototype, not guarantees for stock Android. Verify Android behavior on the actual device and build; no particular OS integration, isolation, encryption or background execution is implied by using the stock server.

## Prototype engine

`stage.sh` exports a pinned coddy-agent revision, applies `mobile.patch`, builds the upstream UI and copies `engine/` into the staged Go module. The core embeds that UI with the `http,ui,browser` build tags. In this profile Android links the Go shared library through a JNI shim; iOS links the Go archive. Both call the C ABI `CoddyCall(root, request)` with UTF-8 JSON and free the returned C string. Startup runs off the UI thread.

The native host passes an app-private absolute root and a 32-byte storage key to `start`. The engine creates `project/` and `coddy/sessions/`, seeds a sample README if absent, starts one session manager and one HTTP server per process, and returns a random `127.0.0.1` port and fresh session token. Repeated starts for the same root return the existing endpoint; a different root is rejected. The host installs the token as a host-only, HttpOnly, SameSite Strict cookie and loads the shared Coddy PWA. Android requests `lang=ru` if the primary device language is Russian and `lang=en` otherwise. iOS requests `lang=ru`. The token and storage key are not passed to page JavaScript. There is no native JavaScript bridge or separate mobile transcript renderer.

The server checks the cookie, Host, Origin and cross-site fetch metadata, sets CSP and other response headers, and exposes a restricted API route set. Its workspace handlers constrain sessions to the private project. The overlay supplies a turn restriction before mention expansion. The runner checks the workspace again and confines the toolset to `read`, `print_tree`, `glob`, `grep`, `write`, `edit`, `mkdir` and `question`, with permission requests required by the restriction. Shell commands, MCP, remote tools and workspace switching are outside this profile. The `browser` build tag compiles browser support but does not add the browser tool to the mobile allowlist or provide a browser extension. Detached background permission and question requests are refused.

Cookies are not port-scoped. The host and server checks, CSP, API allowlist and overlay have not been independently audited. Recheck the overlay and provider transport coverage when updating the pinned upstream revision.

## Prototype providers and data leaving the device

The agent executes on the phone, but model requests go to a remote provider. Prompts and project content read into context can leave the device. Settings accept literal API keys and these exact HTTPS base endpoints:

| Provider | Approved base endpoints |
| --- | --- |
| OpenAI | `https://api.openai.com/v1` |
| Anthropic | `https://api.anthropic.com` |
| NeuralDeep | `https://api.neuraldeep.ru/v1`, `https://api.neuraldeep.tech/v1` |
| OpenCode | `https://opencode.ai/inference/go/v1`, `https://opencode.ai/inference/v1` |

The adapter rejects custom endpoints, command credentials, OAuth/ACP configurations and proxies. It disables usage collectors and rejects conflicting NeuralDeep or OpenCode process endpoint overrides. The staged transport overlay refuses provider redirects; coverage needs review on upstream updates. Settings responses redact stored API keys. The first-run picker shows the four supported providers, but a failed model listing can leave a preset selected, so inspect it before sending.

## Prototype consent and response reports

The mobile overlay mounts `MobilePrivacy` before the provider picker or chat. It loads a bundled, text-only copy of [the policy](https://coddy.dev/privacy/mobile/) without accessing the website. `GET /coddy/mobile/consent` reads the decision. An explicit `PUT` records the disclosure version in `coddy/provider-consent` outside the project. Without a current decision, the engine blocks model discovery, response turns and prompt suggestions. A transport check also blocks new provider requests from previously constructed clients. Withdrawal removes the record. It does not undo requests already in flight. The offline smoke profile does not use a provider connection or grant permission to one.

After an explicit tap on **Open GitHub**, the native host intercepts the exact local link `/coddy/mobile/open-report`. The Go server refuses that path and has no reporting API. A separate WebView opens the fixed `https://github.com/coddy-project/coddy-mobile/issues/new` URL without a referrer from the chat or any query parameters. Main-frame navigation in the reporting window is limited to GitHub over HTTPS. The chat WebView keeps its loopback restrictions. GitHub handles sign-in and public issue creation. Coddy does not read the form or know whether an issue was submitted.

When the disclosure changes, update the English policy and `mobile-ui/mobile-policy.txt` together. For a new recipient or scope, update both localized summaries and increment the disclosure version in `engine/consent.go` (including the record) and `mobile-ui/MobilePrivacy.tsx`. Test both a fresh install and an upgrade from a previous decision.

## Prototype storage and key lifecycle

The engine saves provider and model settings in `coddy/mobile-settings.enc` using AES-GCM with a fresh random nonce per save. Android generates a random 32-byte storage key, wraps it with an AndroidKeyStore AES-GCM key and stores the wrapped value in private preferences. iOS stores the random key in the device-only Keychain, accessible while the device is unlocked. Neither host exposes the key to the web view.

The adapter does **not** encrypt `coddy/sessions` or `project` files. They remain ordinary files in app-private storage, subject to the platform's storage protections. Android uninstall removes private data and its keystore key. An iOS Keychain item can survive app removal. Loss of the key can make encrypted settings inaccessible; uninstall and device loss can also destroy app data. There is no project export or migration from the old `history.json` fixture.

A ZIP import copies an archive to the private root and extracts into a new directory under the same `project` workspace. It enforces compressed, extracted, per-file, entry and path limits; validates entry types and paths; and skips hidden components, agent instruction files and tooling directories. Imports are not mutually isolated. See [usage](usage.md#import-a-project-zip) for limits and entry points.

## Prototype web hosts and platform restrictions

The Android chat WebView enables JavaScript and DOM storage but disables file and content access, downloads, file choosers, geolocation, permission requests, new windows, third-party cookies and WebView debugging. Its network security policy allows cleartext only to `127.0.0.1`. The host filters navigation, resource and service-worker requests to the returned HTTP origin and port. **Android request interception does not cover every network mechanism or later redirect hop**, including WebSocket traffic. These filters and the host-level cleartext policy do not enforce complete exact-origin isolation; use independent network isolation if that property is required. See the [Android host guide](../android/README.md).

On iOS, the chat WKWebView uses a nonpersistent cookie store. WebKit content rules block network resources other than the exact loopback origin and its WebSocket endpoint; navigation delegates reject other origins and new windows. The ATS exception is limited to local networking. The web view uses the safe area and reloads the home page after renderer termination. See the [iOS host guide](../ios/README.md).

## Prototype status, background execution and widgets

The engine's native `status` operation returns an active flag, revision and event, without session IDs, paths, prompts or answers. Native code polls the snapshot rather than reading the transcript. Events can be missed between polls.

Android polls while visible and starts a foreground service on detecting an active turn. The service polls until completion, error or a ten-minute deadline; OS restrictions and process termination can prevent completion. iOS asks UIKit for finite background time while work is active; suspension or expiration can interrupt it. Notifications report generic state, not turn content. Neither platform guarantees completion or notifications, starts work unattended or resubmits interrupted turns.

Android's widget shows a snapshot updated by the app or service and does not poll itself. The optional iOS widget receives only a state label and timestamp through an App Group and depends on WidgetKit scheduling. Both can show stale information and open the app rather than running their own engine.
