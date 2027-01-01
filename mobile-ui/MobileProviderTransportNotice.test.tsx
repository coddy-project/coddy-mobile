import { cleanup, fireEvent, render, screen } from "@testing-library/react";
import { afterEach, expect, test, vi } from "vitest";
import { MobileProviderTransportNotice } from "./MobileProviderTransportNotice";
import { initLocale } from "./ui/i18n/i18n";

const env = vi.hoisted(() => ({ mode: "local" }));
const capabilities = vi.hoisted(() => ({ status: "ready", acp: "unknown" }));
vi.mock("./ui/capabilities", () => ({ useCapabilities: () => capabilities }));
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
  capabilities.status = "ready";
  capabilities.acp = "unknown";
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
  expect(screen.getByText(/Reply with OK/)).toBeTruthy();
});

test("explains changing an existing Android provider in Russian", () => {
  android();
  initLocale("ru");
  render(<MobileProviderTransportNotice settings />);
  expect(screen.getByText(/HTTPS с\sдоверенным сертификатом/)).toBeTruthy();
  expect(screen.getByText(/измените адрес API и\sпрокси/)).toBeTruthy();
});

test("keeps remote guidance separate from the Android policy", () => {
  initLocale("en");
  env.mode = "remote";
  const ua = vi.spyOn(navigator, "userAgent", "get");
  ua.mockReturnValue("WebView CoddyAndroid/1");
  const { rerender } = render(<MobileProviderTransportNotice settings />);
  expect(screen.getByText(/selected server/)).toBeTruthy();
  expect(screen.queryByText(/on Android/)).toBeNull();
  capabilities.status = "legacy";
  rerender(<MobileProviderTransportNotice settings />);
  expect(screen.getByText(/capabilities are unknown/)).toBeTruthy();
  capabilities.status = "failed";
  rerender(<MobileProviderTransportNotice settings />);
  expect(screen.getByText(/could not check/i)).toBeTruthy();
  capabilities.status = "ready";
  capabilities.acp = "policy";
  initLocale("ru");
  rerender(<MobileProviderTransportNotice settings />);
  expect(screen.getByText(/запретил запуск/)).toBeTruthy();
  env.mode = "local";
  ua.mockReturnValue("iPhone");
  rerender(<MobileProviderTransportNotice settings />);
  expect(screen.queryByRole("complementary")).toBeNull();
});
