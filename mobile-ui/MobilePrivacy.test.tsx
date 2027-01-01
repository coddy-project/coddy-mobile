import {
  act,
  cleanup,
  fireEvent,
  render,
  screen,
  waitFor,
} from "@testing-library/react";
import { afterEach, expect, test, vi } from "vitest";
import { MobilePrivacy } from "./MobilePrivacy";
import { initLocale } from "./ui/i18n/i18n";

afterEach(() => {
  cleanup();
  vi.useRealTimers();
  sessionStorage.clear();
  vi.unstubAllGlobals();
  vi.restoreAllMocks();
});
function start(accepted = false) {
  initLocale("en");
  const api = vi.fn(async (_: string, init?: RequestInit) => {
    if (init?.method === "PUT")
      accepted = JSON.parse(String(init.body)).accepted;
    return Response.json({
      accepted,
      state: accepted
        ? "accepted"
        : init?.method === "PUT"
          ? "refused"
          : "undecided",
      version: 4,
      demo: false,
    });
  });
  vi.stubGlobal("fetch", api);
  render(
    <MobilePrivacy>
      <p>Provider picker</p>
    </MobilePrivacy>,
  );
  return api;
}
test("no provider UI or write until explicit opt-in, refusal stays local", async () => {
  const api = start();
  await screen.findByText(/Android Keystore/);
  expect(screen.getByText(/On iOS, Coddy may save API keys in plain text/)).toBeTruthy();
  expect(screen.getByText(/remote agent can receive/)).toBeTruthy();
  expect(screen.getByRole("main", { name: "Share data with your AI provider?" })).toBeTruthy();
  fireEvent.click(screen.getByText("Not now"));
  expect(document.activeElement).toBe(screen.getByRole("heading"));
  expect(screen.queryByText("Provider picker")).toBeNull();
  expect(api).toHaveBeenCalledTimes(1);
  fireEvent.click(screen.getByText("Review data sharing"));
  fireEvent.click(screen.getByText("Allow and continue"));
  await screen.findByText("Provider picker");
  expect(api).toHaveBeenLastCalledWith(
    "/coddy/mobile/consent",
    expect.objectContaining({
      method: "PUT",
      body: JSON.stringify({ accepted: true, version: 4 }),
    }),
  );
});
test("opens the offline policy and can withdraw a saved decision from settings", async () => {
  const api = start(true);
  await screen.findByText("Provider picker");
  window.dispatchEvent(new Event("coddy:mobile-privacy"));
  await screen.findByText("Privacy policy for Coddy Mobile");
  expect(api).toHaveBeenCalledTimes(1);
  fireEvent.click(screen.getByText("Withdraw consent"));
  await waitFor(() => expect(screen.queryByText("Provider picker")).toBeNull());
  expect(api).toHaveBeenLastCalledWith(
    "/coddy/mobile/consent",
    expect.objectContaining({
      method: "PUT",
      body: JSON.stringify({ accepted: false, version: 4 }),
    }),
  );
});
test("read failure cannot enable the provider", async () => {
  initLocale("en");
  vi.stubGlobal(
    "fetch",
    vi.fn(async () => new Response("unavailable", { status: 503 })),
  );
  render(
    <MobilePrivacy>
      <p>Provider picker</p>
    </MobilePrivacy>,
  );
  await screen.findByText("Retry");
  expect(screen.queryByText("Provider picker")).toBeNull();
});

test.each<["en" | "ru", string, string]>([
  ["en", "Withdraw consent", "Retry withdrawal"],
  ["ru", "Отозвать согласие", "Повторить отзыв согласия"],
])(
  "%s retries the refusal write rather than reading a stale acceptance",
  async (locale, withdraw, retry) => {
    initLocale(locale);
    let puts = 0;
    const api = vi.fn(async (_input: RequestInfo | URL, init?: RequestInit) => {
      if (init?.method !== "PUT")
        return Response.json({ accepted: true, state: "accepted", version: 4 });
      if (++puts === 1)
        return Response.json(
          { accepted: false, state: "withdrawal-pending", version: 4 },
          { status: 500 },
        );
      return Response.json({ accepted: false, state: "refused", version: 4 });
    });
    vi.stubGlobal("fetch", api);
    render(
      <MobilePrivacy>
        <p>Provider picker</p>
      </MobilePrivacy>,
    );
    await screen.findByText("Provider picker");
    window.dispatchEvent(new Event("coddy:mobile-privacy"));
    fireEvent.click(await screen.findByText(withdraw));
    expect(screen.queryByText("Provider picker")).toBeNull();
    await screen.findByText(
      locale === "ru"
        ? /запросы к провайдеру могут продолжаться/i
        : /provider requests may still be running/i,
    );
    fireEvent.click(await screen.findByText(retry));
    await waitFor(() => expect(puts).toBe(2));
    expect(api).toHaveBeenLastCalledWith(
      "/coddy/mobile/consent",
      expect.objectContaining({
        method: "PUT",
        body: JSON.stringify({ accepted: false, version: 4 }),
      }),
    );
    expect(screen.queryByText("Provider picker")).toBeNull();
  },
);

test("a lost refusal response verifies the saved refusal without reopening the app", async () => {
  initLocale("en");
  let refused = false;
  const api = vi.fn(async (_input: RequestInfo | URL, init?: RequestInit) => {
    if (init?.method === "PUT") {
      refused = true;
      throw new TypeError("connection closed before response");
    }
    return Response.json({
      accepted: !refused,
      state: refused ? "refused" : "accepted",
      version: 4,
    });
  });
  vi.stubGlobal("fetch", api);
  render(
    <MobilePrivacy>
      <p>Provider picker</p>
    </MobilePrivacy>,
  );
  await screen.findByText("Provider picker");
  window.dispatchEvent(new Event("coddy:mobile-privacy"));
  fireEvent.click(await screen.findByText("Withdraw consent"));
  await screen.findByText("Review data sharing");
  expect(api.mock.calls.map(([, init]) => init?.method ?? "GET")).toEqual([
    "GET",
    "PUT",
    "GET",
  ]);
  expect(screen.queryByText("Provider picker")).toBeNull();
});

test("reloading the WebView does not clear an unconfirmed withdrawal", async () => {
  initLocale("en");
  const api = vi.fn(async (_input: RequestInfo | URL, init?: RequestInit) => {
    if (init?.method === "PUT")
      throw new TypeError("request did not reach the host");
    return Response.json({ accepted: true, state: "accepted", version: 4 });
  });
  vi.stubGlobal("fetch", api);
  const { unmount } = render(
    <MobilePrivacy>
      <p>Provider picker</p>
    </MobilePrivacy>,
  );
  await screen.findByText("Provider picker");
  window.dispatchEvent(new Event("coddy:mobile-privacy"));
  fireEvent.click(await screen.findByText("Withdraw consent"));
  await waitFor(() => expect(api).toHaveBeenCalledTimes(3));
  unmount();
  render(
    <MobilePrivacy>
      <p>Provider picker</p>
    </MobilePrivacy>,
  );
  await screen.findByText("Retry withdrawal");
  expect(screen.queryByText("Provider picker")).toBeNull();
});

test("a stalled refusal times out and offers an explicit retry", async () => {
  initLocale("en");
  const api = vi.fn(async (_input: RequestInfo | URL, init?: RequestInit) => {
    if (init?.method !== "PUT")
      return Response.json({ accepted: true, state: "accepted", version: 4 });
    return new Promise<Response>((_resolve, reject) => {
      init.signal?.addEventListener(
        "abort",
        () => reject(new DOMException("request aborted", "AbortError")),
        { once: true },
      );
    });
  });
  vi.stubGlobal("fetch", api);
  render(
    <MobilePrivacy>
      <p>Provider picker</p>
    </MobilePrivacy>,
  );
  await screen.findByText("Provider picker");
  window.dispatchEvent(new Event("coddy:mobile-privacy"));
  const withdraw = await screen.findByText("Withdraw consent");
  vi.useFakeTimers();
  fireEvent.click(withdraw);
  expect(screen.getByText("Saving your withdrawal…")).toBeTruthy();
  expect(screen.queryByText("Provider picker")).toBeNull();
  await act(async () => vi.advanceTimersByTimeAsync(10_000));
  expect(
    screen.getByRole<HTMLButtonElement>("button", { name: "Retry withdrawal" })
      .disabled,
  ).toBe(false);
  expect(api.mock.calls.map(([, init]) => init?.method ?? "GET")).toEqual([
    "GET",
    "PUT",
    "GET",
  ]);
});
