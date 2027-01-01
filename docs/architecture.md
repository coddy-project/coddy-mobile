# Architecture and security

Coddy Mobile is an embedded prototype, not a hardened isolation boundary. Use test projects and disposable, spending-limited keys. The checks described here have not had an independent security audit. For operation and imports see [usage](usage.md); for reproducible staging and platform builds see [build](build.md).

## Profiles and startup

Staging defaults to the stock profile on Linux and macOS. Both Android and iOS link the same stock `cmd/coddy` server through the `mobile-core` bridge and start `runServeContext` with the `http,ui,scheduler,memory,gateway,swarm,metrics,browser,desktop,computeruse` build tags. Both use app-private storage. The Android host selects a credential store before configuration loading. Supported web sign-in opens an external HTTPS browser.

The stock Android host installs a process-wide provider transport policy before starting the agent. Settings cannot turn it off. Provider calls and off-device proxies require HTTPS with a trusted certificate. Direct HTTP is allowed only to numeric loopback addresses on the device, including a local SSH forward. A loopback proxy may forward provider HTTPS, but may not forward plaintext HTTP provider calls. The host cannot verify where an on-device service forwards data, and this policy does not govern a remote agent or change iOS behavior.

Only the Android emulator smoke build uses the restricted prototype engine, selected by `CODDY_MOBILE_TARGET=prototype` or `SMOKE=1`. Sections marked "prototype" below describe that engine, not guarantees for the shipping apps. Verify behavior on the actual device and build; no particular OS integration, isolation, encryption or background execution is implied by using the stock server.

## Runtime and startup

The stock stage copies `mobile-core/` into the staged `cmd/coddy` and applies `mobile-core/host.patch`; `tests/mobile-stock.sh` fails staging if the overlaid provider, onboarding, settings or serve sources diverge from the pinned agent revision. Both hosts call the C ABI `CoddyCall(root, request)` with UTF-8 JSON and free the returned C string: Android links the Go shared library through a JNI shim, iOS links the Go archive. Startup runs off the UI thread.

The runtime confines `HOME`, `TMPDIR` and `CODDY_HOME` to the app-private root, creates `project/` and `coddy/`, starts one server per process on a random `127.0.0.1` port and returns the URL and a fresh session token. Repeated starts for the same root and storage mode return the existing endpoint. A running core rejects a different root, a storage-mode change or a reset. The host installs the token as a host-only, HttpOnly, SameSite Strict cookie and loads the shared Coddy PWA. Both platforms request `lang=ru` when the primary device language is Russian and `lang=en` otherwise. The token is not passed to page JavaScript. The Android WebView uses a restricted native prompt for remote connections. It has no general-purpose JavaScript interface.

A wrapper around the server checks the cookie, Host, Origin and cross-site fetch metadata and sets referrer and cache response headers. The runtime reports turn status for native polling through the `status` operation. Cookies are not port-scoped. The host and server checks have not been independently audited. Recheck the overlay and provider transport coverage when updating the pinned upstream revision.

## Prototype smoke engine

`stage.sh` exports a pinned coddy-agent revision, applies `mobile.patch`, builds the upstream UI and copies `engine/` into the staged Go module as `mobileprobe`. The core embeds that UI with the `http,ui,browser` build tags. The native host passes an app-private absolute root and a 32-byte storage key to `start`. The engine creates `project/` and `coddy/sessions/`, seeds a sample README if absent, starts one session manager and one HTTP server per process, and returns a random `127.0.0.1` port and fresh session token.

The server checks the cookie, Host, Origin and cross-site fetch metadata, sets CSP and other response headers, and exposes a restricted API route set. Its workspace handlers constrain sessions to the private project. The overlay supplies a turn restriction before mention expansion. The runner checks the workspace again and confines the toolset to `read`, `print_tree`, `glob`, `grep`, `write`, `edit`, `mkdir` and `question`, with permission requests required by the restriction. Shell commands, MCP, remote tools and workspace switching are outside this profile. The `browser` build tag compiles browser support but does not add the browser tool to the mobile allowlist or provide a browser extension. Detached background permission and question requests are refused.

Cookies are not port-scoped. The host and server checks, CSP, API allowlist and overlay have not been independently audited. Recheck the overlay and provider transport coverage when updating the pinned upstream revision.

## Providers and data leaving the device

By default the agent executes on the phone, but model requests go to a remote provider. On Android, a chosen remote agent instead handles the remote environment and can receive the bearer token, messages, attachments and other data sent or accessed there. Prompts and project content read into context can leave the device. On the stock profile, provider setup and authentication follow the pinned upstream `cmd/coddy` behavior; check what the selected provider, model and sign-in flow send before approving prompts or keys. On iOS, API keys can persist in `config.yaml` in plain text. Use disposable, spending-limited keys.

For the smoke prototype only, settings accept literal API keys and these exact HTTPS base endpoints:

| Provider | Approved base endpoints |
| --- | --- |
| OpenAI | `https://api.openai.com/v1` |
| Anthropic | `https://api.anthropic.com` |
| NeuralDeep | `https://api.neuraldeep.ru/v1`, `https://api.neuraldeep.tech/v1` |
| OpenCode | `https://opencode.ai/inference/go/v1`, `https://opencode.ai/inference/v1` |

The adapter rejects custom endpoints, command credentials, OAuth/ACP configurations and proxies. It disables usage collectors and rejects conflicting NeuralDeep or OpenCode process endpoint overrides. The staged transport overlay refuses provider redirects; coverage needs review on upstream updates. Settings responses redact stored API keys. The first-run picker shows the four supported providers, but a failed model listing can leave a preset selected, so inspect it before sending.

## Consent and bug reports

The mobile overlay mounts `MobilePrivacy` before the provider picker or chat on both platforms. It loads a bundled, text-only copy of [the policy](https://coddy.dev/privacy/mobile/) without accessing the website. `GET /coddy/mobile/consent` reads the decision and an explicit `PUT` writes it outside the project. New decisions use `coddy/provider-consent-decision`; a release with a current `coddy/provider-consent` receipt can upgrade without asking again. The stock host denies its `/coddy/` and `/v1/` API routes except for consent until the user allows provider requests. The transport also checks clients created before withdrawal. The Android emulator demonstration does not connect to a provider.

When the selected stock revision includes `sdk/providerconsent`, the host installs its policy before startup. The policy reads the live decision for the providers the user chooses, including sign-in and credential helpers. This decision covers all configured providers, not an allowlist of individual addresses. Earlier releases use the HTTP and ACP overlay. Both paths keep the HTTP wrapper to cancel active requests. No provider policy disconnects the selected remote or terminates an already running helper.

The local consent endpoint stays on the embedded origin even when Android selects a remote server. Both reads and writes reject redirects. The host blocks covered provider sends and cancels admitted provider HTTP requests before saving a withdrawal. It keeps a pending marker in the app-private root through the decision write and does not fall back to an older acceptance if it finds an incomplete or unreadable decision. If the journal cannot be created, the host still tries to save a refusal directly in the decision directory and reports the incomplete update. If storage rejects all writes, the current process still blocks requests. A restart can only detect the failure if storage is still unavailable for writing or the host wrote a journal entry before the failure. The app asks the user to retry before closing it in that case. Before confirming refusal the host removes the old receipt and syncs its directory. A withdrawal supersedes an approval whose request body is still arriving. Re-acceptance replaces the refusal in place. If the final journal removal takes effect but its sync and both recovery writes fail, a restart may see the new decision even though the previous process could not confirm it.

In Settings, **Report a bug** warns that GitHub issues are public. After an explicit tap on **Open GitHub**, the native host intercepts the exact local link `/coddy/mobile/open-report`. The Go server refuses that path and has no reporting API. A separate WebView opens the fixed `https://github.com/coddy-project/coddy-mobile/issues/new` URL without a referrer from the chat or any query parameters. Main-frame navigation in the reporting window is limited to GitHub over HTTPS. The chat WebView keeps its loopback restrictions. GitHub handles sign-in and public issue creation. Coddy does not read the form or know whether an issue was submitted.

The bundled policy is `mobile-ui/mobile-policy.txt`. When the disclosure changes, coordinate an update to the separately maintained English website policy as well. For a new recipient or scope, update both localized summaries and increment the disclosure version in `engine/consent.go` (including the record) and `mobile-ui/MobilePrivacy.tsx`. Test both a fresh install and an upgrade from a previous decision.

## Storage and key lifecycle

On stock Android, `StorageKey` wraps a random 32-byte data key with a dedicated Android Keystore AES-GCM key. The host passes the unwrapped data key through JNI at startup, never through an environment variable or the page. The running process holds the key in memory; locking the screen does not end a session. The embedded agent binds `credentials.WithHost` before reading configuration. Each record under `coddy/mobile-credentials` has an opaque name bound to owner, purpose, destination and generation. AES-GCM authenticates the path with a fresh nonce per write. A missing or invalid key does not enable plaintext storage. Session mode keeps secret values in process memory only.

Managed account files for Codex, Devin, Kimi, NeuralDeep and OpenCode, including Kimi refresh intents, use the same storage policy under `coddy/providers`. The manual remote registry and pending credential deletions use `coddy/mobile-remotes.enc` and `coddy/mobile-remote-cleanup.enc` in device mode. Do not import CLI credentials. The first upgrade removes legacy key and remote token fields from configuration and recovery copies, clears managed sign-ins and interrupted credential writes, and removes the app WebView's Local Storage and Session Storage directories across old ports before Chromium opens the profile. This can reset WebView preferences. Revoke old credentials separately. On iOS the original account files and YAML behavior remain unchanged. Neither host encrypts projects or chats at the application layer. Exported ZIPs are also unencrypted. Only share a ZIP after reviewing the selected contents.

For the smoke prototype only, the engine saves provider and model settings in `coddy/mobile-settings.enc` using AES-GCM with a fresh random nonce per save. The Android host generates a random 32-byte storage key, wraps it with an AndroidKeyStore AES-GCM key and stores the wrapped value in private preferences; the key is not exposed to the web view.

The adapter does **not** encrypt `coddy/sessions` or `project` files. They remain ordinary files in app-private storage, subject to the platform's storage protections. Android uninstall removes private data and its keystore key. Loss of the key can make encrypted settings inaccessible; uninstall and device loss can also destroy app data.

The smoke prototype copies an imported source ZIP to the private root and extracts into a new directory under the same `project` workspace. It enforces compressed, extracted, per-file, entry and path limits; validates entry types and paths; and skips hidden components, agent instruction files and tooling directories. Imports are not mutually isolated. See [usage](usage.md#import-or-save-a-zip) for limits and entry points.

## Web hosts and platform restrictions

On Android, the Environment control can connect to a direct HTTPS agent with a trusted certificate or to an HTTP agent at `127.0.0.1` through an SSH local forward. Native approval is held per activity and requested again after activity recreation; choosing local disconnects the remote. The embedded agent checks the local session cookie and requires an approved route. It forwards API requests without the cookie and refuses redirects. Consent stays local. This does not turn WebView interception into complete network isolation. The WebView keeps address and route metadata in session storage, never the bearer. Closing or replacing the activity invalidates its active route. Forget revokes approval first, then removes configured and manual records for the address. It journals configured credential references before saving the configuration. Reading the server list retries pending deletions after checking that the live configuration no longer uses those references. See [usage](usage.md#connect-to-a-remote-agent-on-android).

The Android chat WebView enables JavaScript and DOM storage but disables file and content access, downloads, file choosers, geolocation, permission requests, third-party cookies and WebView debugging. Its network security policy allows cleartext only to `127.0.0.1`. The host hands eligible HTTPS sign-in links to the browser and filters navigation, resource and service-worker requests to the returned HTTP origin and port, without a direct remote API exception. **Android request interception does not cover every network mechanism or later redirect hop**, including WebSocket traffic. These filters and the host-level cleartext policy do not enforce complete exact-origin isolation; use independent network isolation if that property is required. See the [Android host guide](../android/README.md).

On iOS, the chat WKWebView uses a nonpersistent cookie store. WebKit content rules block network resources other than the exact loopback origin and its WebSocket endpoint; navigation delegates keep the app on that origin. Eligible HTTPS links from the main frame, including provider sign-in popups, open in the system browser; links without a user gesture require confirmation, and external pages do not receive the app session cookie. The ATS exception is limited to local networking. The web view uses the safe area and reloads the home page after renderer termination. See the [iOS host guide](../ios/README.md).

## Status, background execution and widgets

The runtime's native `status` operation returns an active flag, revision and event, without session IDs, paths, prompts or answers. Native code polls the snapshot rather than reading the transcript. Events can be missed between polls.

The native bridge reads the same in-process snapshot as `GET /coddy/attention`. A pending HTTP permission takes priority over a question, then a running turn. The last turn to finish sets the terminal state.

When Android switches to an approved remote, the activity and foreground service poll that server's `/coddy/attention` with its bearer token instead of asking the embedded core. The snapshot covers the whole server. The monitor resolves the token over JNI for the approved route on each poll, rejects redirects and ignores responses from a previous connection. The widget only stores local state. iOS uses the embedded agent.

Android polls while visible and starts a foreground service on detecting an active turn. The service polls until completion, error or a ten-minute deadline; OS restrictions and process termination can prevent completion. iOS asks UIKit for finite background time while work is active; suspension or expiration can interrupt it. Notifications report generic state, not turn content. Neither platform guarantees completion or notifications, starts work unattended or resubmits interrupted turns.

Android's widget shows a snapshot updated by the app or service and does not poll itself. The optional iOS widget receives only a state label and timestamp through an App Group and depends on WidgetKit scheduling. Both can show stale information and open the app rather than running their own engine.

### Native archive transfer

`stage.sh` injects the stock-only `mobileArchive.js` hook into the mobile bundle. `window.coddyArchiveSave(response, filename, signal)` reads the export response incrementally and sends chunks of at most 256 KiB to the authenticated same-origin loopback host. The host limits staging to 256 MiB, validates ZIP structure before publication and uses an unpredictable transfer ID. The native prompt handlers accept only that ID and a safe ZIP basename, atomically claim the private archive, and use the OS document picker. They never accept an arbitrary source URL or filesystem path. The hook awaits the native result and treats cancellation as `AbortError`. Android never deletes a document selected through the picker. A provider can leave a partial file if writing stops early.

Stock import actions dispatch `coddy:import-zip` to the PWA. A native drop or Files open uses a single-use authenticated local read, then dispatches the same event with a `File`; it does not route data to a remote until the user confirms the displayed owner. The native generic extractor is reserved for legacy source import and blocks portable ZIPs by the reserved root manifest name before touching editable sources.
