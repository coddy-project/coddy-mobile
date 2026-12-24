import { useEffect, useRef, useState, type ReactNode } from "react";
import { localFetch } from "./ui/env/remoteEnv";
import { useT } from "./ui/i18n/I18nProvider";
import policy from "./mobile-policy.txt?raw";
import "./mobile-privacy.scss";

const copy = {
  en: {
    title: "Share data with your AI provider?",
    provider:
      "Coddy connects to the provider you choose. Signing in or listing models can send credentials before your first message. Check the provider address before connecting.",
    context:
      "To answer your requests, the provider receives your messages, chat history and tool results. These can include source code, images and entire files from imported projects. The provider can see your IP address and may retain requests under its own policy.",
    remote:
      "On Android, a remote agent can receive your server token, messages, attachments and other data you send or access there. Its operator and provider handle that data under their own policies.",
    settings:
      "Coddy may save API keys in plain text in its private directory. Use a test key with a spending limit. You can withdraw consent in Settings under Privacy policy. This does not erase data already sent.",
    policy: "Privacy policy",
    accept: "Allow and continue",
    decline: "Not now",
    revoke: "Withdraw consent",
    back: "Back",
    retry: "Retry",
    stopped: "Provider requests are off",
    paused:
      "The assistant needs permission to send requests. You can still read the privacy policy.",
    review: "Review data sharing",
    error:
      "Could not confirm your choice. Check the saved setting before continuing.",
  },
  ru: {
    title: "Разрешить передачу данных ИИ-провайдеру?",
    provider:
      "При входе или загрузке списка моделей Coddy может отправить ключ или токен выбранному провайдеру ещё до первого сообщения. Проверьте адрес провайдера перед подключением.",
    context:
      "Для ответа провайдер получает Ваши сообщения, историю чата и результаты работы инструментов. В них могут быть исходный код, изображения и целые файлы из импортированных проектов. Провайдер видит Ваш IP-адрес и может хранить запросы по своим правилам.",
    remote:
      "На Android удалённый агент может получить токен сервера, сообщения, вложения и другие данные, которые Вы отправляете или открываете на нём. Оператор сервера и провайдер обрабатывают их по своим правилам.",
    settings:
      'Coddy может сохранить API-ключ открытым текстом в закрытом каталоге приложения. Используйте тестовый ключ с лимитом расходов. Отозвать согласие можно в настройках в разделе "Политика конфиденциальности". Это не удалит уже отправленные данные.',
    policy: "Политика конфиденциальности (EN)",
    accept: "Разрешить и продолжить",
    decline: "Не сейчас",
    revoke: "Отозвать согласие",
    back: "Назад",
    retry: "Повторить",
    stopped: "Запросы к провайдеру отключены",
    paused:
      "Для работы с ИИ нужно разрешить передачу данных. Политика конфиденциальности доступна без согласия.",
    review: "Условия передачи данных",
    error:
      "Не удалось подтвердить выбор. Проверьте сохранённую настройку перед продолжением.",
  },
};

export function MobilePrivacy({ children }: { children: ReactNode }) {
  const { locale } = useT();
  const text = copy[locale === "ru" ? "ru" : "en"];
  const [state, setState] = useState<
    "loading" | "ask" | "off" | "on" | "demo" | "error"
  >("loading");
  const [busy, setBusy] = useState(false);
  const [open, setOpen] = useState(false);
  const dialog = useRef<HTMLDialogElement>(null);
  const enabled = state === "on" || state === "demo";
  async function decision(accepted?: boolean, signal?: AbortSignal) {
    setBusy(true);
    try {
      const response = await localFetch("/coddy/mobile/consent", {
        ...(signal ? { signal } : {}),
        ...(accepted === undefined
          ? {}
          : {
              method: "PUT",
              headers: { "Content-Type": "application/json" },
              body: JSON.stringify({ accepted, version: 4 }),
            }),
      });
      if (!response.ok) throw new Error("Consent request failed");
      const result = await response.json();
      if (
        result.version !== 4 ||
        typeof result.accepted !== "boolean" ||
        (accepted !== undefined && accepted !== result.accepted)
      )
        throw new Error("Invalid consent receipt");
      if (!signal?.aborted)
        setState(
          result.accepted
            ? result.demo
              ? "demo"
              : "on"
            : accepted === false
              ? "off"
              : "ask",
        );
    } catch {
      if (!signal?.aborted) setState("error");
    } finally {
      if (!signal?.aborted) setBusy(false);
    }
  }
  useEffect(() => {
    const controller = new AbortController();
    void decision(undefined, controller.signal);
    const show = () => setOpen(true);
    window.addEventListener("coddy:mobile-privacy", show);
    return () => {
      controller.abort();
      window.removeEventListener("coddy:mobile-privacy", show);
    };
  }, []);
  useEffect(() => {
    const element = dialog.current;
    if (!open || !element || element.open) return;
    if (typeof element.showModal === "function") element.showModal();
    else element.setAttribute("open", "");
  }, [open]);
  return (
    <>
      {enabled ? (
        children
      ) : (
        <main className="mobile-consent">
          <div>
            <strong>Coddy Mobile</strong>
            {state === "ask" && (
              <>
                <h1>{text.title}</h1>
                <p>{text.provider}</p>
                <p>{text.context}</p>
                <p>{text.remote}</p>
                <p>{text.settings}</p>
              </>
            )}
            {state === "off" && (
              <>
                <h1>{text.stopped}</h1>
                <p>{text.paused}</p>
              </>
            )}
            {state === "error" && <p role="alert">{text.error}</p>}
            <button className="policy-link" onClick={() => setOpen(true)}>
              {text.policy}
            </button>
            <div className="privacy-actions">
              {state === "ask" && (
                <>
                  <button disabled={busy} onClick={() => setState("off")}>
                    {text.decline}
                  </button>
                  <button
                    className="allow"
                    disabled={busy}
                    onClick={() => void decision(true)}
                  >
                    {text.accept}
                  </button>
                </>
              )}
              {state === "off" && (
                <button onClick={() => setState("ask")}>{text.review}</button>
              )}
              {state === "error" && (
                <button disabled={busy} onClick={() => void decision()}>
                  {text.retry}
                </button>
              )}
            </div>
          </div>
        </main>
      )}
      {open && (
        <dialog
          className="mobile-policy"
          ref={dialog}
          onCancel={() => setOpen(false)}
          aria-labelledby="policy-title"
        >
          <div className="privacy-actions">
            <button onClick={() => setOpen(false)}>{text.back}</button>
            {state === "on" && (
              <button
                disabled={busy}
                onClick={() => {
                  setOpen(false);
                  void decision(false);
                }}
              >
                {text.revoke}
              </button>
            )}
          </div>
          <article lang="en">
            <h1 id="policy-title">Privacy policy for Coddy Mobile</h1>
            <p>https://coddy.dev/privacy/mobile/</p>
            {policy
              .trim()
              .split("\n\n")
              .map((p, i) =>
                p.startsWith("## ") ? (
                  <h2 key={i}>{p.slice(3)}</h2>
                ) : (
                  <p key={i}>{p}</p>
                ),
              )}
          </article>
        </dialog>
      )}
    </>
  );
}
