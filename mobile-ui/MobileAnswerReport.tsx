import { useMemo, useState } from "react";
import { ConfirmDialog } from "./ui/components/ConfirmDialog";
import { useT } from "./ui/i18n/I18nProvider";
import "./mobile-answer-report.scss";

// The list owns the dialog so it survives a row leaving the transcript window.
// Every answer gets the same button. No content or identifiers enter the report.
export function useMobileAnswerReport() {
  const { t, locale } = useT();
  const [open, setOpen] = useState(false);
  const title =
    locale === "ru" ? "Пожаловаться на ответ" : "Report this answer";
  const button = useMemo(() => {
    if (!navigator.userAgent.includes("CoddyAndroid/1")) return null;
    return (
      <button
        type="button"
        className="mobile-answer-report"
        aria-haspopup="dialog"
        onClick={(event) => {
          event.currentTarget.focus();
          setOpen(true);
        }}
      >
        {title}
      </button>
    );
  }, [title]);

  const hint =
    locale === "ru"
      ? "Опишите, чем опасен этот ответ. Не публикуйте переписку и файлы проекта."
      : "Describe what made this AI answer unsafe. Do not post the conversation or project files.";
  const dialog = open && (
    <ConfirmDialog
      open
      opaque
      title={title}
      ariaLabel={title}
      confirmLabel={t("bugReport.openGitHub")}
      confirmLink={{ href: "/coddy/mobile/open-report" }}
      onCancel={() => setOpen(false)}
    >
      <p className="confirm-dialog-message mobile-answer-report-hint">
        {hint} {t("bugReport.notice")}
      </p>
    </ConfirmDialog>
  );
  return { button, dialog };
}
