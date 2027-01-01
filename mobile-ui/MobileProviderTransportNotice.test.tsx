import { cleanup, fireEvent, render, screen } from "@testing-library/react";
import { afterEach, expect, test, vi } from "vitest";
import { MobileProviderTransportNotice } from "./MobileProviderTransportNotice";
import { initLocale } from "./ui/i18n/i18n";

const env = vi.hoisted(() => ({ mode: "local" }));
vi.mock("./ui/env/remoteEnv", () => ({
  getEnv: () => env,
  subscribeEnv: () => () => {},
}));

function android() {
  vi.spyOn(navigator, "userAgent", "get").mockReturnValue("WebView CoddyAndroid/1");
}

afterEach(() => {
  cleanup();
  env.mode = "local";
  vi.restoreAllMocks();
});

test("explains Android HTTPS and direct loopback at setup", () => {
  android();
  initLocale("en");
  render(<MobileProviderTransportNotice />);
  expect(screen.getByText(/Use HTTPS with a trusted certificate/)).toBeTruthy();
  const summary = screen.getByText("Loopback and proxy rules");
  expect(summary.parentElement?.hasAttribute("open")).toBe(false);
  fireEvent.click(summary);
  expect(summary.parentElement?.hasAttribute("open")).toBe(true);
  expect(screen.getByText(/127.0.0.1 or \[::1\].*without a proxy/)).toBeTruthy();
  expect(screen.queryByText(/Before saving/)).toBeNull();
});

test("explains changing an existing Android provider in Russian", () => {
  android();
  initLocale("ru");
  render(<MobileProviderTransportNotice settings />);
  expect(screen.getByText(/HTTPS с\sдоверенным сертификатом/)).toBeTruthy();
  expect(screen.getByText(/измените адрес API и\sпрокси/)).toBeTruthy();
});

test("does not claim to govern a remote agent or the iOS host", () => {
  env.mode = "remote";
  const ua = vi.spyOn(navigator, "userAgent", "get");
  ua.mockReturnValue("WebView CoddyAndroid/1");
  const { rerender } = render(<MobileProviderTransportNotice settings />);
  expect(screen.queryByRole("complementary")).toBeNull();
  env.mode = "local";
  ua.mockReturnValue("iPhone");
  rerender(<MobileProviderTransportNotice settings />);
  expect(screen.queryByRole("complementary")).toBeNull();
});
