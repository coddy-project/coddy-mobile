import {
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
  vi.unstubAllGlobals();
  vi.restoreAllMocks();
});
function start(accepted = false) {
  initLocale("en");
  const api = vi.fn(async (_: string, init?: RequestInit) => {
    if (init?.method === "PUT")
      accepted = JSON.parse(String(init.body)).accepted;
    return Response.json({ accepted, version: 4, demo: false });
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
  await screen.findByText(/save API keys in plain text/);
  expect(screen.getByText(/remote agent can receive/)).toBeTruthy();
  fireEvent.click(screen.getByText("Not now"));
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
