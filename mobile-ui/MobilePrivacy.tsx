import { useEffect, useRef, useState, type ReactNode } from "react";
import { connectLocal, getEnv, localFetch } from "./ui/env/remoteEnv";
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
      "On Android, keep provider credentials for this session or protect saved keys and sign-ins with Android Keystore. On iOS, Coddy may save API keys in plain text. You can withdraw consent in Settings under Privacy policy. This does not erase data already sent.",
    policy: "Privacy policy",
    accept: "Allow and continue",
    decline: "Not now",
    revoke: "Withdraw consent",
    back: "Back",
    retry: "Retry",
    retryWithdrawal: "Retry withdrawal",
    savingWithdrawal: "Saving your withdrawal…",
    pending:
      "Coddy could not confirm your withdrawal. Provider requests may still be running. If the decision was not saved, your previous choice may return after restart. Retry withdrawal before closing the app.",
    disconnect: "Disconnect remote",
    unavailable: "Could not reconnect to the selected server",
    recovery: "Check the connection and approve the server again. To use the agent on this device instead, disconnect first.",
    reconnect: "Retry connection",
    remoteRemaining:
      "Withdrawing local consent does not disconnect the remote. This device may still check its status. Disconnect to stop those checks. A task already running on the server may continue, and its token stays valid until revoked on the server.",
    withdrawal:
      "Coddy blocks new local turns and closes active provider HTTP streams. Tools or provider helpers may keep running. Your provider may continue processing data it received.",
    stopped: "Local provider requests are off",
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
      'На Android можно оставить ключи и данные входа в памяти до завершения процесса или сохранить их с защитой Android Keystore. На iOS Coddy может записать API-ключи открытым текстом. Отозвать согласие можно в настройках в разделе "Политика конфиденциальности". Это не удалит уже отправленные данные.',
    policy: "Политика конфиденциальности (EN)",
    accept: "Разрешить и продолжить",
    decline: "Не сейчас",
    revoke: "Отозвать согласие",
    back: "Назад",
    retry: "Повторить",
    retryWithdrawal: "Повторить отзыв согласия",
    savingWithdrawal: "Сохраняем отзыв согласия…",
    pending:
      "Coddy не подтвердил отзыв согласия. Запросы к провайдеру могут продолжаться. Если сохранить отказ не удалось, после перезапуска может вернуться прежний выбор. Повторите отзыв согласия, прежде чем закрыть приложение.",
    disconnect: "Отключиться от сервера",
    unavailable: "Не удалось подключиться к выбранному серверу",
    recovery: "Проверьте соединение и подтвердите выбор сервера ещё раз. Чтобы работать с агентом на устройстве, сначала отключитесь от сервера.",
    reconnect: "Повторить подключение",
    remoteRemaining:
      "Отзыв согласия на устройстве не отключает удалённый сервер. Приложение может продолжать проверять состояние сервера. Чтобы остановить проверки, отключитесь от него. Запущенная на сервере задача может продолжиться. Токен действует, пока его не отзовут на сервере.",
    withdrawal:
      "Coddy блокирует новые локальные задачи и закрывает активные HTTP-потоки к провайдерам. Инструменты и вспомогательные процессы могут продолжить работу, а провайдер может обработать уже полученные данные.",
    stopped: "Локальные запросы к провайдеру отключены",
    paused:
      "Для работы с ИИ нужно разрешить передачу данных. Политика конфиденциальности доступна без согласия.",
    review: "Условия передачи данных",
    error:
      "Не удалось подтвердить выбор. Проверьте сохранённую настройку перед продолжением.",
  },
};

const consentVersion = 4;
const pendingWithdrawalKey = "coddy:mobile-withdrawal-pending";

// A WebView reload on this origin must not reopen an app after a lost PUT.
// The native journal, not this flag, determines the state on cold startup.
function rememberWithdrawal(pending?: boolean): boolean {
  try {
    if (pending === true) sessionStorage.setItem(pendingWithdrawalKey, "1");
    if (pending === false) sessionStorage.removeItem(pendingWithdrawalKey);
    return sessionStorage.getItem(pendingWithdrawalKey) === "1";
  } catch {
    return false;
  }
}
type ConsentState = "ask" | "off" | "on" | "demo" | "withdrawal-pending";

async function consentRequest(
  accepted?: boolean,
  signal?: AbortSignal,
): Promise<ConsentState> {
  const controller = new AbortController();
  const abort = () => controller.abort();
  if (signal?.aborted) abort();
  else signal?.addEventListener("abort", abort, { once: true });
  const deadline = window.setTimeout(abort, 10_000);
  try {
    const response = await localFetch("/coddy/mobile/consent", {
      redirect: "error",
      signal: controller.signal,
      ...(accepted === undefined
        ? {}
        : {
            method: "PUT",
            keepalive: !accepted,
            headers: { "Content-Type": "application/json" },
            body: JSON.stringify({ accepted, version: consentVersion }),
          }),
    });
    if (!response.ok) throw new Error("Consent request failed");
    const result = await response.json();
    if (result.version === consentVersion) {
      if (result.state === "accepted" && result.accepted === true) return "on";
      if (result.state === "demo" && result.accepted === true) return "demo";
      if (result.state === "refused" && result.accepted === false) return "off";
      if (result.state === "undecided" && result.accepted === false)
        return "ask";
      if (result.state === "withdrawal-pending" && result.accepted === false)
        return "withdrawal-pending";
    }
    throw new Error("Invalid consent receipt");
  } finally {
    window.clearTimeout(deadline);
    signal?.removeEventListener("abort", abort);
  }
}

export function MobilePrivacy({ children }: { children: ReactNode }) {
  const { locale } = useT();
  const text = copy[locale === "ru" ? "ru" : "en"];
  const [state, setState] = useState<ConsentState | "loading" | "error">(
    "loading",
  );
  const [busy, setBusy] = useState(false);
  const [open, setOpen] = useState(false);
  const dialog = useRef<HTMLDialogElement>(null);
  const enabled = state === "on" || state === "demo";
  const heading = useRef<HTMLHeadingElement>(null);
  const target = getEnv();
  const hasRemote = target.mode === "remote";
  const blocked = enabled && hasRemote && !("tokenRoute" in target && target.tokenRoute) &&
    /(?:^|\s)CoddyVault\/1(?:\s|$)/.test(navigator.userAgent);
  useEffect(() => {
    heading.current?.focus();
  }, [state, blocked]);

  async function decision(accepted?: boolean, signal?: AbortSignal) {
    if (accepted === false) {
      rememberWithdrawal(true);
      setState("withdrawal-pending");
    }
    const pending = accepted === false || rememberWithdrawal();
    setBusy(true);
    try {
      const saved = await consentRequest(accepted, signal);
      if (
        (accepted === false && saved !== "off") ||
        (accepted === true && saved !== "on")
      ) {
        throw new Error("Consent decision not confirmed");
      }
      if (!signal?.aborted) {
        if (saved === "off") rememberWithdrawal(false);
        setState(pending && saved !== "off" ? "withdrawal-pending" : saved);
      }
    } catch {
      if (accepted === false) {
        // A dropped PUT response does not imply the write failed. A stale acceptance
        // can never override an explicit withdrawal in this UI.
        try {
          if ((await consentRequest()) === "off") {
            rememberWithdrawal(false);
            setState("off");
          }
        } catch {
          /* Leave withdrawal pending and offer to retry the write. */
        }
      } else if (!signal?.aborted) {
        setState(pending ? "withdrawal-pending" : "error");
      }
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
      {enabled && !blocked ? (
        children
      ) : (
        <main className="mobile-consent" aria-labelledby={blocked || state === "ask" || state === "off" ? "mobile-heading" : undefined}>
          <div>
            <strong>Coddy Mobile</strong>
            {blocked && (
              <>
                <h1 id="mobile-heading" tabIndex={-1} ref={heading}>{text.unavailable}</h1>
                <p>{text.recovery}</p>
              </>
            )}
            {state === "ask" && (
              <>
                <h1 id="mobile-heading" tabIndex={-1} ref={heading}>{text.title}</h1>
                <p>{text.provider}</p>
                <p>{text.context}</p>
                <p>{text.remote}</p>
                <p>{text.settings}</p>
              </>
            )}
            {state === "off" && (
              <>
                <h1 id="mobile-heading" tabIndex={-1} ref={heading}>{text.stopped}</h1>
                <p>{text.paused}</p>
              </>
            )}
            {state === "error" && <p role="alert">{text.error}</p>}
            {state === "withdrawal-pending" && (
              <p role="alert">{busy ? text.savingWithdrawal : text.pending}</p>
            )}
            {hasRemote && !blocked && <p>{text.remoteRemaining}</p>}
            <button className="policy-link" onClick={() => setOpen(true)}>
              {text.policy}
            </button>
            <div className="privacy-actions">
              {blocked && (
                <button onClick={() => window.location.reload()}>{text.reconnect}</button>
              )}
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
              {state === "withdrawal-pending" && (
                <button disabled={busy} onClick={() => void decision(false)}>
                  {text.retryWithdrawal}
                </button>
              )}
              {hasRemote && (
                <button onClick={connectLocal}>{text.disconnect}</button>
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
          {state === "on" && <p>{text.withdrawal}</p>}
          {state === "on" && hasRemote && <p>{text.remoteRemaining}</p>}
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
