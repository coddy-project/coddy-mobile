import { cleanup, fireEvent, render, screen } from "@testing-library/react";
import { afterEach, expect, test, vi } from "vitest";
import { MobilePrivacy } from "./MobilePrivacy";

afterEach(() => {
  cleanup();
  Reflect.deleteProperty(window, "__coddyFetchShimmed");
  localStorage.clear();
  sessionStorage.clear();
  vi.resetModules();
  vi.unstubAllGlobals();
  vi.restoreAllMocks();
});

test("Android Remote keeps consent local and never forwards cookies or follows redirects", async () => {
  const { installRemoteFetchShim, setEnv } = await import("./ui/env/remoteEnv");
  let resolveRefusal!: (response: Response) => void;
  const refusal = new Promise<Response>((resolve) => {
    resolveRefusal = resolve;
  });
  const api = vi.fn(async (_url: string, init?: RequestInit) =>
    init?.method === "PUT"
      ? refusal
      : Response.json({ accepted: true, state: "accepted", version: 4 }),
  );
  vi.stubGlobal("fetch", api);
  vi.spyOn(navigator, "userAgent", "get").mockReturnValue(
    "CoddyAndroid/1 CoddyAttention/1",
  );
  vi.stubGlobal(
    "prompt",
    vi.fn(() => "allow"),
  );
  setEnv({ mode: "remote", baseUrl: "https://box.test", token: "test" });
  try {
    installRemoteFetchShim();
    expect(window.prompt).toHaveBeenNthCalledWith(
      1,
      "coddy:remote",
      "https://box.test",
    );
    expect(window.prompt).toHaveBeenNthCalledWith(
      2,
      "coddy:remote-attention",
      JSON.stringify({ origin: "https://box.test", token: "test" }),
    );
    render(<MobilePrivacy>Connected</MobilePrivacy>);
    await screen.findByText("Connected");
    expect(api.mock.calls[0]?.[0]).toBe("/coddy/mobile/consent");
    expect(api.mock.calls[0]?.[1]).toMatchObject({ redirect: "error" });
    await fetch("/v1/models");
    const [url, init] = api.mock.calls.at(-1)!;
    expect(url).toBe("https://box.test/v1/models");
    expect(new Headers(init?.headers).get("Authorization")).toBe("Bearer test");
    expect(init).toMatchObject({ credentials: "omit", redirect: "error" });
    window.dispatchEvent(new Event("coddy:mobile-privacy"));
    fireEvent.click(await screen.findByText("Withdraw consent"));
    const disconnect = await screen.findByRole("button", {
      name: "Disconnect remote",
    });
    expect(screen.getByText("Saving your withdrawal…")).toBeTruthy();
    expect(api.mock.calls.at(-1)).toEqual([
      "/coddy/mobile/consent",
      expect.objectContaining({
        method: "PUT",
        redirect: "error",
        body: '{"accepted":false,"version":4}',
      }),
    ]);
    expect(window.prompt).toHaveBeenCalledTimes(2);
    fireEvent.click(disconnect);
    expect(window.prompt).toHaveBeenLastCalledWith("coddy:remote", "");
    resolveRefusal(
      Response.json({ accepted: false, state: "refused", version: 4 }),
    );
    await screen.findByText("Review data sharing");
    await fetch("/v1/models");
    expect(api.mock.calls.at(-1)).toEqual(["/v1/models", undefined]);
  } finally {
    setEnv({ mode: "local" });
  }
});

test("cancelling native approval does not remember a bearer token", async () => {
  const { connectRemote, getEnv, hasRemoteToken } =
    await import("./ui/env/remoteEnv");
  vi.spyOn(navigator, "userAgent", "get").mockReturnValue(
    "CoddyAndroid/1 CoddyAttention/1",
  );
  vi.stubGlobal(
    "prompt",
    vi.fn(() => null),
  );
  connectRemote("https://cancel.test", "never-save");
  expect(getEnv().mode).toBe("local");
  expect(hasRemoteToken("https://cancel.test")).toBe(false);
  expect(window.prompt).toHaveBeenCalledTimes(1);
});

test("Android preserves the host route without sending a saved token to the native bridge", async () => {
  const env = await import("./ui/env/remoteEnv");
  const {
    connectConfiguredRemote,
    refreshConfiguredRemotes,
    snapshotConfiguredRemotes,
  } = await import("./ui/env/configuredRemotes");
  const url = "https://box.test";
  const route = "/coddy/remotes/" + "a".repeat(64);
  vi.spyOn(navigator, "userAgent", "get").mockReturnValue(
    "CoddyAndroid/1 CoddyAttention/1",
  );
  const prompt = vi.fn(() => "allow");
  vi.stubGlobal("prompt", prompt);
  vi.stubGlobal("fetch", async () =>
    Response.json({
      httpserver: {
        remotes: [
          { name: "box", url, token_configured: true, token_route: route },
        ],
      },
    }),
  );
  env.setEnv({ mode: "remote", baseUrl: "https://old.test", token: "" });
  env.setRemoteToken(url, "saved-token");
  await refreshConfiguredRemotes();
  connectConfiguredRemote(snapshotConfiguredRemotes()[0]!);
  expect(prompt).toHaveBeenNthCalledWith(1, "coddy:remote", url);
  expect(prompt).toHaveBeenNthCalledWith(
    2,
    "coddy:remote-attention",
    JSON.stringify({ origin: url, token: "" }),
  );
  expect(env.getRemoteToken(url)).toBe("saved-token");
  expect(env.getEnv()).toMatchObject({
    protectedRoot: url,
    tokenRoute: route,
    token: "",
  });
  const request = env.remoteApiRequest("/v1/models");
  expect(request?.url).toBe(route + "/v1/models");
  const headers = new Headers(request?.init.headers);
  expect(headers.get("X-Coddy-Remote")).toBe("1");
  expect(headers.has("Authorization")).toBe(false);
});

test("refusing a restored server keeps startup requests local", async () => {
  const { installRemoteFetchShim, getEnv, setEnv } =
    await import("./ui/env/remoteEnv");
  const api = vi.fn(async () => Response.json({}));
  vi.stubGlobal("fetch", api);
  vi.spyOn(navigator, "userAgent", "get").mockReturnValue(
    "CoddyAndroid/1 CoddyAttention/1",
  );
  vi.stubGlobal(
    "prompt",
    vi.fn(() => null),
  );
  setEnv({ mode: "remote", baseUrl: "https://box.test", token: "secret" });
  installRemoteFetchShim();
  expect(getEnv().mode).toBe("local");
  expect(window.prompt).toHaveBeenCalledTimes(1);
  await fetch("/v1/models");
  expect(api).toHaveBeenCalledWith("/v1/models", undefined);
});

test("switching between approved Android remotes replaces native monitoring credentials", async () => {
  const { connectRemote, getEnv, getRemoteToken, setEnv } =
    await import("./ui/env/remoteEnv");
  vi.spyOn(navigator, "userAgent", "get").mockReturnValue(
    "CoddyAndroid/1 CoddyAttention/1",
  );
  vi.stubGlobal(
    "prompt",
    vi.fn(() => {
      expect(getRemoteToken("https://new.test")).toBe("");
      return "allow";
    }),
  );
  setEnv({ mode: "remote", baseUrl: "https://old.test", token: "old" });
  connectRemote("https://new.test", "new");
  expect(getRemoteToken("https://new.test")).toBe("new");
  expect(getEnv()).toMatchObject({ baseUrl: "https://new.test" });
  expect(window.prompt).toHaveBeenNthCalledWith(
    1,
    "coddy:remote",
    "https://new.test",
  );
  expect(window.prompt).toHaveBeenNthCalledWith(
    2,
    "coddy:remote-attention",
    JSON.stringify({ origin: "https://new.test", token: "new" }),
  );
});

test("Android hosts without the attention bridge never receive a token prompt", async () => {
  const { connectRemote, getEnv, setEnv } = await import("./ui/env/remoteEnv");
  vi.spyOn(navigator, "userAgent", "get").mockReturnValue("CoddyAndroid/1");
  vi.stubGlobal(
    "prompt",
    vi.fn(() => "allow"),
  );
  setEnv({ mode: "remote", baseUrl: "https://old.test", token: "old" });
  connectRemote("https://new.test", "new");
  expect(getEnv()).toMatchObject({ baseUrl: "https://new.test" });
  expect(window.prompt).toHaveBeenCalledExactlyOnceWith(
    "coddy:remote",
    "https://new.test",
  );
});

const vaultRoute = `/coddy/remotes/${"a".repeat(64)}`;
const vaultOrigin = "https://vault.example";

function mockVault(result: string | null) {
  vi.spyOn(navigator, "userAgent", "get").mockReturnValue(
    "CoddyAndroid/1 CoddyAttention/1 CoddyVault/1",
  );
  return vi.spyOn(window, "prompt").mockReturnValue(result);
}

test("vault cancellation leaves the environment local and clears legacy secrets", async () => {
  const prompt = mockVault(null);
  localStorage.setItem("coddy_env", JSON.stringify({ mode: "remote", baseUrl: vaultOrigin, token: "legacy" }));
  localStorage.setItem("coddy_vault_env", JSON.stringify({ mode: "remote", baseUrl: vaultOrigin, tokenRoute: vaultRoute }));
  localStorage.setItem("coddy_env_tokens", "legacy");
  sessionStorage.setItem("coddy_env", "legacy");
  sessionStorage.setItem("coddy_env_tokens", "legacy");
  const { connectRemote, getEnv, installRemoteFetchShim } = await import("./ui/env/remoteEnv");
  installRemoteFetchShim();
  expect(getEnv()).toEqual({ mode: "local" });
  expect(localStorage.getItem("coddy_env")).toBeNull();
  expect(sessionStorage.getItem("coddy_env_tokens")).toBeNull();
  expect(localStorage.getItem("coddy_env_tokens")).toBeNull();
  expect(sessionStorage.getItem("coddy_env")).toBeNull();
  expect(localStorage.getItem("coddy_vault_env")).toBeNull();
  expect(prompt).not.toHaveBeenCalled();
  connectRemote(vaultOrigin, "canceled-token");
  expect(prompt).toHaveBeenCalledTimes(1);
  expect(getEnv()).toEqual({ mode: "local" });
  expect(JSON.stringify({ ...localStorage, ...sessionStorage })).not.toContain("canceled-token");
});

test("vault manual connection, reload and disconnect keep the bearer native", async () => {
  const prompt = mockVault(vaultRoute);
  const fetcher = vi.fn(async (_url: string, _init?: RequestInit) => Response.json({}));
  vi.stubGlobal("fetch", fetcher);
  const env = await import("./ui/env/remoteEnv");
  env.installRemoteFetchShim();
  env.connectRemote(`${vaultOrigin}/`, "typed-secret", "Manual");
  expect(prompt).toHaveBeenLastCalledWith("coddy:vault", JSON.stringify({ op: "connect", origin: vaultOrigin, name: "Manual", token: "typed-secret", route: "" }));
  expect(env.getEnv()).toMatchObject({ protectedRoot: vaultOrigin, tokenRoute: vaultRoute, token: "" });
  expect(JSON.stringify({ ...localStorage, ...sessionStorage })).not.toContain("typed-secret");
  expect(localStorage.getItem("coddy_vault_env")).toBeNull();
  expect(JSON.parse(sessionStorage.getItem("coddy_vault_env") || "null")).toEqual({
    mode: "remote", baseUrl: vaultOrigin, name: "Manual", protectedRoot: vaultOrigin, tokenRoute: vaultRoute,
  });
  await fetch("/v1/models", { headers: { Authorization: "Bearer should-not-forward" } });
  expect(fetcher.mock.calls.at(-1)?.[0]).toBe(`${vaultRoute}/v1/models`);
  expect(new Headers(fetcher.mock.calls.at(-1)?.[1]?.headers).has("Authorization")).toBe(false);
  expect(new Headers(fetcher.mock.calls.at(-1)?.[1]?.headers).get("X-Coddy-Remote")).toBe("1");
  expect(fetcher.mock.calls.at(-1)?.[1]).toMatchObject({ credentials: "same-origin", redirect: "error" });
  await fetch(`${vaultRoute}/v1/models`);
  expect(fetcher.mock.calls.at(-1)?.[0]).toBe(`${vaultRoute}/v1/models`);
  await fetch("/coddy/mobile/consent?check=1", { method: "PUT" });
  expect(fetcher.mock.calls.at(-1)).toEqual(["/coddy/mobile/consent?check=1", { method: "PUT" }]);
  await expect(fetch(`${vaultOrigin}/v1/models`, { headers: { Authorization: "Bearer blocked" } })).rejects.toThrow("Direct remote request blocked");
  Reflect.deleteProperty(window, "__coddyFetchShimmed");
  vi.stubGlobal("fetch", fetcher);
  vi.resetModules();
  const restored = await import("./ui/env/remoteEnv");
  restored.installRemoteFetchShim();
  expect(prompt).toHaveBeenLastCalledWith("coddy:vault", JSON.stringify({ op: "connect", origin: vaultOrigin, name: "Manual", token: "", route: vaultRoute }));
  prompt.mockReturnValue("ok");
  restored.connectLocal();
  expect(prompt).toHaveBeenLastCalledWith("coddy:vault", JSON.stringify({ op: "disconnect" }));
  expect(restored.getEnv()).toEqual({ mode: "local" });
});

test("vault connects configured and forgets remembered records without reading browser tokens", async () => {
  const prompt = mockVault(vaultRoute);
  const { connectConfiguredRemote, refreshConfiguredRemotes, forgetConfiguredRemote } = await import("./ui/env/configuredRemotes");
  const { getEnv } = await import("./ui/env/remoteEnv");
  vi.stubGlobal("fetch", vi.fn(async () => Response.json({ httpserver: { remotes: [] } })));
  connectConfiguredRemote({ url: vaultOrigin, name: "Host", token: "not-typed", hostCredentials: true, tokenRoute: vaultRoute });
  expect(prompt).toHaveBeenLastCalledWith("coddy:vault", JSON.stringify({ op: "connect", origin: vaultOrigin, name: "Host", token: "", route: vaultRoute }));
  prompt.mockReturnValueOnce("ok").mockReturnValue(null);
  expect(await forgetConfiguredRemote(vaultOrigin)).toBe(true);
  expect(prompt).toHaveBeenCalledWith("coddy:vault", JSON.stringify({ op: "forget", origin: vaultOrigin }));
  expect(getEnv()).toEqual({ mode: "local" });
  await refreshConfiguredRemotes();
  expect(prompt).toHaveBeenCalledWith("coddy:vault", JSON.stringify({ op: "list" }));
});


test("vault merges remembered remotes but only probes the active approved route", async () => {
  const prompt = mockVault(vaultRoute);
  const direct = "https://unapproved.example";
  const fetcher = vi.fn(async (_url: string, _init?: RequestInit) => Response.json({
    httpserver: { remotes: [{ name: "Configured", url: direct, token: "configured-secret" }] },
  }));
  vi.stubGlobal("fetch", fetcher);
  const env = await import("./ui/env/remoteEnv");
  const configured = await import("./ui/env/configuredRemotes");
  env.installRemoteFetchShim();
  env.connectRemote(vaultOrigin, "typed-secret", "Manual");
  prompt.mockReturnValueOnce(JSON.stringify([
    { name: "Manual", url: vaultOrigin, token_route: vaultRoute, token_configured: true },
  ]));
  await configured.refreshConfiguredRemotes();
  expect(configured.configuredRemoteFor(vaultOrigin)).toMatchObject({ name: "Manual", tokenRoute: vaultRoute });
  expect(configured.configuredRemoteFor(direct)?.token).toBeUndefined();
  await expect(env.localFetch(direct + "/v1/models")).rejects.toThrow("Protected remote route unavailable");
  await env.localFetch(vaultOrigin + "/v1/models", { headers: { Authorization: "Bearer ignored" } });
  expect(fetcher.mock.calls.at(-1)?.[0]).toBe(`${vaultRoute}/v1/models`);
  expect(new Headers(fetcher.mock.calls.at(-1)?.[1]?.headers).has("Authorization")).toBe(false);
  expect(fetcher.mock.calls.every(([url]) => url.startsWith("/"))).toBe(true);
  prompt.mockReturnValue(null);
  expect(await configured.forgetConfiguredRemote(vaultOrigin)).toBe(false);
  expect(env.getEnv().mode).toBe("remote");
  Reflect.deleteProperty(window, "__coddyFetchShimmed");
  vi.stubGlobal("fetch", fetcher);
  vi.resetModules();
  const restored = await import("./ui/env/remoteEnv");
  restored.installRemoteFetchShim();
  fetcher.mockClear();
  await expect(fetch("/v1/responses", { method: "POST", body: "private draft" })).rejects.toThrow();
  await expect(fetch("/coddy/info")).rejects.toThrow();
  expect(fetcher).not.toHaveBeenCalled();
  expect(restored.getEnv()).toMatchObject({ mode: "remote", baseUrl: vaultOrigin, token: "", tokenRoute: "" });
  expect(sessionStorage.getItem("coddy_vault_env")).toContain(vaultRoute);
  expect(localStorage.getItem("coddy_vault_env")).toBeNull();
  expect(prompt).toHaveBeenLastCalledWith("coddy:vault", JSON.stringify({ op: "connect", origin: vaultOrigin, name: "Manual", token: "", route: vaultRoute }));
  fetcher.mockImplementation(async () => Response.json({ accepted: true, state: "accepted", version: 4 }));
  const { MobilePrivacy: RestoredPrivacy } = await import("./MobilePrivacy");
  render(<RestoredPrivacy>Local chat</RestoredPrivacy>);
  await screen.findByRole("button", { name: "Retry connection" });
  expect(screen.queryByText("Local chat")).toBeNull();
  expect(fetcher.mock.calls.map(([url]) => url)).toEqual(["/coddy/mobile/consent"]);
  prompt.mockReturnValue("ok");
  fireEvent.click(screen.getByRole("button", { name: "Disconnect remote" }));
  expect(restored.getEnv()).toEqual({ mode: "local" });
  expect(sessionStorage.getItem("coddy_vault_env")).toBeNull();
});


test.each(["unreadable", "corrupt"])("vault blocks a send when the session receipt is %s", async (state) => {
  mockVault(null);
  const api = vi.fn(async () => Response.json({}));
  vi.stubGlobal("fetch", api);
  sessionStorage.setItem("coddy_vault_env", "{");
  const get = Storage.prototype.getItem;
  if (state === "unreadable") {
    vi.spyOn(Storage.prototype, "getItem").mockImplementation(function (this: Storage, key) {
      if (key === "coddy_vault_env") throw new DOMException("Storage unavailable");
      return get.call(this, key);
    });
  }
  const env = await import("./ui/env/remoteEnv");
  env.installRemoteFetchShim();
  await expect(fetch("/v1/responses", { method: "POST" })).rejects.toThrow("Protected remote route unavailable");
  expect(api).not.toHaveBeenCalled();
  expect(env.getEnv().mode).toBe("remote");
});

test("vault Activity recreation without session storage does not restore a remote", async () => {
  const prompt = mockVault(vaultRoute);
  const env = await import("./ui/env/remoteEnv");
  env.connectRemote(vaultOrigin, "typed-secret", "Manual");
  sessionStorage.clear();
  prompt.mockClear();
  vi.resetModules();
  const restored = await import("./ui/env/remoteEnv");
  expect(restored.getEnv()).toEqual({ mode: "local" });
  expect(prompt).not.toHaveBeenCalled();
});

test.each(["configured", "manual"])("incomplete vault Forget clears active %s remote, refreshes, and allows retry", async (kind) => {
  const prompt = mockVault(vaultRoute);
  const row = { name: "Host", url: vaultOrigin, token_route: vaultRoute, token_configured: true };
  const fetcher = vi.fn(async () => Response.json({ httpserver: { remotes: kind === "configured" ? [row] : [] } }));
  vi.stubGlobal("fetch", fetcher);
  let forgetReply: string | null = null;
  let remembered = true;
  prompt.mockImplementation((_name, payload) => {
    switch (JSON.parse(payload || "{}").op) {
      case "list": return JSON.stringify(kind === "manual" && remembered ? [row] : []);
      case "forget": return forgetReply;
      case "connect": return vaultRoute;
      default: return null;
    }
  });
  const configured = await import("./ui/env/configuredRemotes");
  const env = await import("./ui/env/remoteEnv");
  await configured.refreshConfiguredRemotes();
  const entry = configured.configuredRemoteFor(vaultOrigin)!;
  configured.connectConfiguredRemote(entry);
  expect(env.getEnv().mode).toBe("remote");
  expect(await configured.forgetConfiguredRemote(vaultOrigin)).toBe(false);
  expect(env.getEnv().mode).toBe("remote");
  expect(fetcher).toHaveBeenCalledTimes(1);
  forgetReply = "incomplete";
  expect(await configured.forgetConfiguredRemote(vaultOrigin)).toBe(false);
  expect(env.getEnv()).toEqual({ mode: "local" });
  expect(sessionStorage.getItem("coddy_vault_env")).toBeNull();
  expect(fetcher).toHaveBeenCalledTimes(2);
  expect(configured.configuredRemoteFor(vaultOrigin)).toMatchObject({ url: vaultOrigin });
  forgetReply = "ok";
  remembered = false;
  expect(await configured.forgetConfiguredRemote(vaultOrigin)).toBe(true);
  expect(fetcher).toHaveBeenCalledTimes(3);
  expect(!!configured.configuredRemoteFor(vaultOrigin)).toBe(kind === "configured");
});
