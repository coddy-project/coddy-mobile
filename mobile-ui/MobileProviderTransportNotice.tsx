import { useSyncExternalStore } from "react";
import { getEnv, subscribeEnv } from "./ui/env/remoteEnv";
import { useT } from "./ui/i18n/I18nProvider";
import { useCapabilities } from "./ui/capabilities";
import "./mobile-provider-transport.scss";

const messages = {
  en: {
    remote: "The selected server runs the agent. Check its provider and model before sending a message.",
    legacy: "Server capabilities are unknown. Ask the operator before choosing a command-line provider.",
    failed: "Coddy could not check this server. Check your connection and retry on the same server.",
    policy: "The server operator has blocked external ACP commands. Choose an HTTP provider.",
    title: "Secure provider connections on Android",
    first: 'Choose a provider, sign in or enter a key, then select a model. In a new chat, send "Reply with OK" to check the connection.',
    summary: "Use HTTPS with a trusted certificate for providers and proxies outside this device.",
    details: "Loopback and proxy rules",
    endpoints: "For HTTP to a service or SSH tunnel on this device, use a numeric loopback address such as 127.0.0.1 or [::1] without a proxy. LAN addresses and localhost cannot use HTTP. A proxy on this device can still forward HTTPS provider requests.",
    cli: "Providers that run external commands, including ACP and Pi CLI, are unavailable on Android.",
    settings: "Before saving, edit the API base URL and proxy for each affected provider or remove its entry.",
  },
  ru: {
    remote: "Агент работает на выбранном сервере. Перед отправкой сообщения проверьте провайдера и модель.",
    legacy: "Возможности сервера неизвестны. Прежде чем выбрать провайдера, который запускает внешнюю команду, уточните у администратора, доступна ли она.",
    failed: "Не удалось проверить сервер. Проверьте соединение и повторите попытку на том же сервере.",
    policy: "Администратор сервера запретил запуск команд ACP. Выберите HTTP-провайдера.",
    title: "Защищённое подключение к провайдерам на Android",
    first: 'Выберите провайдера, войдите в аккаунт или введите ключ. Выберите модель и отправьте в новом чате сообщение "Ответь OK", чтобы проверить подключение.',
    summary: "Для провайдеров и прокси вне устройства используйте HTTPS с доверенным сертификатом.",
    details: "Локальные адреса и прокси",
    endpoints: "Для доступа по HTTP к локальной службе или SSH-туннелю укажите IP-адрес loopback, например 127.0.0.1 или [::1], и отключите прокси. Адреса локальной сети и имя localhost для HTTP не подходят. Через локальный прокси можно подключаться по HTTPS.",
    cli: "На Android недоступны провайдеры, которые запускают внешние команды, в том числе ACP и Pi CLI.",
    settings: "Перед сохранением измените адрес API и прокси у каждого такого провайдера или удалите его из списка.",
  },
};

export function MobileProviderTransportNotice({ settings = false }: { settings?: boolean }) {
  const { locale } = useT();
  const mode = useSyncExternalStore(subscribeEnv, () => getEnv().mode);
  const { status, acp } = useCapabilities();
  if (!navigator.userAgent.includes("CoddyAndroid/1")) return null;

  const text = messages[locale === "ru" ? "ru" : "en"];
  if (mode === "remote") {
    if (status === "loading") return null;
    const message = status === "failed" ? text.failed
      : status !== "ready" ? text.legacy
      : acp === "policy" ? text.policy : text.remote;
    return <p className="mobile-provider-transport" role="status">{message}</p>;
  }
  return (
    <aside className="mobile-provider-transport" aria-label={text.title}>
      <strong>{text.title}</strong>
      <p>{text.summary}</p>
      {!settings && <p>{text.first}</p>}
      {settings ? <p>{text.settings}</p> : null}
      <details>
        <summary>{text.details}</summary>
        <p>{text.endpoints}</p>
        <p>{text.cli}</p>
      </details>
    </aside>
  );
}
