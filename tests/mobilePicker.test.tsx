import { cleanup, fireEvent, render, screen } from "@testing-library/react";
import { afterEach, expect, test, vi } from "vitest";
import { I18nProvider } from "../i18n/I18nProvider";
import { ProviderPickerDialog } from "./ProviderPickerDialog";

afterEach(() => {
  cleanup();
  vi.unstubAllGlobals();
});

test("mobile onboarding only accepts explicit keys for the four supported providers", () => {
  vi.stubGlobal(
    "fetch",
    vi.fn().mockImplementation(async () => Response.json({})),
  );
  render(
    <I18nProvider>
      <ProviderPickerDialog open onSaved={vi.fn()} onSkip={vi.fn()} />
    </I18nProvider>,
  );
  const providers = ["neuraldeep", "opencode", "openai", "anthropic"];
  expect(screen.getAllByTestId(/^provider-card-/)).toHaveLength(
    providers.length,
  );
  for (const id of providers) {
    fireEvent.click(screen.getByTestId(`provider-card-${id}`));
    expect(screen.queryByTestId("provider-sign-in")).toBeNull();
    expect(screen.queryByTestId("provider-advanced")).toBeNull();
    expect(screen.queryByTestId("provider-proxy")).toBeNull();
    const key = screen.getByTestId<HTMLInputElement>("provider-api-key");
    expect(key.value).toBe("");
    expect(key.placeholder).toBe("sk-...");
    const save = screen.getByTestId<HTMLButtonElement>("provider-save");
    fireEvent.change(key, { target: { value: " " } });
    expect(save.disabled).toBe(true);
    fireEvent.change(key, { target: { value: "test-key" } });
    expect(save.disabled).toBe(false);
  }
});
