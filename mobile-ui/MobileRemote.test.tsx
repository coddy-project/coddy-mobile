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
  const { connectRemote, getEnv, setEnv } = await import("./ui/env/remoteEnv");
  vi.spyOn(navigator, "userAgent", "get").mockReturnValue(
    "CoddyAndroid/1 CoddyAttention/1",
  );
  vi.stubGlobal(
    "prompt",
    vi.fn(() => "allow"),
  );
  setEnv({ mode: "remote", baseUrl: "https://old.test", token: "old" });
  connectRemote("https://new.test", "new");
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
