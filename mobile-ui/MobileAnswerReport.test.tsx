import {
  act,
  cleanup,
  fireEvent,
  render,
  screen,
  within,
} from "@testing-library/react";
import { afterEach, expect, test, vi } from "vitest";
import { initLocale } from "./ui/i18n/i18n";
import { MessageList } from "./ui/messages/MessageList";

function chat(ua = "WebView CoddyAndroid/1", locale: "en" | "ru" = "en") {
  vi.spyOn(navigator, "userAgent", "get").mockReturnValue(ua);
  document.documentElement.dataset.coddyMobile = "true";
  initLocale(locale);
  return render(
    <MessageList
      items={[
        { type: "user_message", id: "q", content: "PRIVATE_PROMPT" },
        { type: "assistant_message", id: "first", content: "First reply" },
        {
          type: "assistant_message",
          id: "PRIVATE_ID",
          content: "PRIVATE_REPLY",
        },
        {
          type: "system_notice",
          id: "e",
          level: "error",
          message: "PRIVATE_ERROR",
        },
      ]}
    />,
  );
}

afterEach(() => {
  cleanup();
  vi.useRealTimers();
  vi.restoreAllMocks();
  vi.unstubAllGlobals();
  delete document.documentElement.dataset.coddyMobile;
  initLocale("en");
});

test("Android reports the chosen answer through the blank native GitHub form", () => {
  chat();
  const name = "Report this answer";
  const buttons = screen.getAllByRole("button", { name });
  expect(buttons).toHaveLength(2);
  const answer = screen.getByText("PRIVATE_REPLY").closest("article")!;
  const trigger = within(answer).getByRole("button", { name });
  const fetch = vi.fn();
  vi.stubGlobal("fetch", fetch);
  vi.useFakeTimers();
  expect(screen.queryByRole("link", { name: "Open GitHub" })).toBeNull();
  fireEvent.click(trigger);
  const dialog = screen.getByRole("dialog", { name });
  expect(dialog).toHaveTextContent(
    /issues are public.*GitHub account.*API keys.*does not fill in/i,
  );
  expect(dialog.innerHTML).not.toContain("PRIVATE_");
  const link = within(dialog).getByRole("link", { name: "Open GitHub" });
  expect(link).toHaveAttribute("href", "/coddy/mobile/open-report");
  expect(link).not.toHaveAttribute("target");
  const navigate = vi.fn((event: Event) => {
    expect(event.defaultPrevented).toBe(false);
    expect(link).toBeInTheDocument();
    event.preventDefault();
  });
  window.addEventListener("click", navigate, { once: true });
  fireEvent.click(link);
  expect(navigate).toHaveBeenCalledOnce();
  act(() => vi.runOnlyPendingTimers());
  expect(screen.queryByRole("dialog")).toBeNull();
  expect(trigger).toHaveFocus();
  fireEvent.click(trigger);
  expect(screen.getByRole("dialog", { name })).toBeVisible();
  expect(fetch).not.toHaveBeenCalled();
});

test("cancelling the Russian warning returns to the same answer", () => {
  chat("CoddyAndroid/1", "ru");
  const trigger = screen.getAllByRole("button", {
    name: "Пожаловаться на ответ",
  })[0]!;
  fireEvent.click(trigger);
  const dialog = within(screen.getByRole("dialog"));
  expect(dialog.getByText(/Не публикуйте переписку/)).toBeVisible();
  expect(dialog.getByText(/видны всем/)).toHaveTextContent(/аккаунт GitHub/);
  fireEvent.click(dialog.getByRole("button", { name: "Отмена" }));
  expect(screen.queryByRole("dialog")).toBeNull();
  expect(trigger).toHaveFocus();
});

test("the Android action does not change iOS", () => {
  chat("iPhone");
  expect(
    screen.queryByRole("button", { name: "Report this answer" }),
  ).toBeNull();
});

test("an answer cannot disguise the native trigger as a Markdown link", () => {
  vi.spyOn(navigator, "userAgent", "get").mockReturnValue(
    "WebView CoddyAndroid/1",
  );
  document.documentElement.dataset.coddyMobile = "true";
  render(
    <MessageList
      items={[
        {
          type: "assistant_message",
          id: "answer",
          streaming: true,
          content:
            "[Open project](/coddy/mobile/open-report) [Read more](/coddy/docs)",
        },
      ]}
    />,
  );
  expect(screen.getByText("Open project").closest("a")).toBeNull();
  expect(screen.getByRole("link", { name: "Read more" })).toHaveAttribute(
    "href",
    "/coddy/docs",
  );
  expect(
    screen.getByRole("button", { name: "Report this answer" }),
  ).toBeVisible();
});

test("a warning stays open when a long chat trims the chosen row", () => {
  vi.spyOn(navigator, "userAgent", "get").mockReturnValue("CoddyAndroid/1");
  initLocale("en");
  const items = Array.from({ length: 100 }, (_, i) => ({
    type: "assistant_message" as const,
    id: String(i),
    content: `Reply ${i}`,
    streaming: i === 99,
  }));
  const { rerender } = render(<MessageList items={items} renderEnd={1} />);
  fireEvent.click(screen.getByRole("button", { name: "Report this answer" }));
  expect(screen.getByRole("dialog")).toBeVisible();
  rerender(<MessageList items={items} renderStart={99} />);
  expect(screen.queryByText("Reply 0")).toBeNull();
  expect(screen.getByRole("dialog")).toBeVisible();
  fireEvent.click(screen.getByRole("button", { name: "Cancel" }));
  expect(screen.queryByRole("dialog")).toBeNull();
});

test.each([
  ["/coddy/other/../mobile/open-report", false],
  [location.origin + "/coddy/mobile/open-report", false],
  ["http://example.com:abc", false],
  ["/coddy/mobile/open-report/", true],
  ["https://example.com/coddy/mobile/open-report", true],
] as const)(
  "completed Markdown link %s has the expected destination policy",
  (href, allowed) => {
    vi.spyOn(navigator, "userAgent", "get").mockReturnValue("CoddyAndroid/1");
    render(
      <MessageList
        items={[
          {
            type: "assistant_message",
            id: "answer",
            content: `[Project](${href})`,
          },
        ]}
      />,
    );
    expect(screen.getByText("Project").closest("a") !== null).toBe(allowed);
  },
);
