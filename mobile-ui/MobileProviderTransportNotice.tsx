import { useSyncExternalStore } from "react";
import { getEnv, subscribeEnv } from "./ui/env/remoteEnv";
import { useT } from "./ui/i18n/I18nProvider";
import "./mobile-provider-transport.scss";

const messages = {
  en: {
    title: "Secure provider connections on Android",
    summary: "Use HTTPS with a trusted certificate for providers and proxies outside this device.",
    details: "Loopback and proxy rules",
    endpoints: "For HTTP to a service or SSH tunnel on this device, use a numeric loopback address such as 127.0.0.1 or [::1] without a proxy. LAN addresses and localhost cannot use HTTP. A proxy on this device can still forward HTTPS provider requests.",
    cli: "Providers that run external commands, including ACP and Pi CLI, are unavailable on Android.",
    settings: "Before saving, edit the API base URL and proxy for each affected provider or remove its entry.",
  },
  ru: {
    title: "Защищённое подключение к провайдерам на Android",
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
  if (!navigator.userAgent.includes("CoddyAndroid/1") || mode !== "local") return null;

  const text = messages[locale === "ru" ? "ru" : "en"];
  return (
    <aside className="mobile-provider-transport" aria-label={text.title}>
      <strong>{text.title}</strong>
      <p>{text.summary}</p>
      {settings ? <p>{text.settings}</p> : null}
      <details>
        <summary>{text.details}</summary>
        <p>{text.endpoints}</p>
        <p>{text.cli}</p>
      </details>
    </aside>
  );
}
