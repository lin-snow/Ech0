import { Languages } from "lucide-react";
import { useTranslation } from "react-i18next";
import i18n from "../../lib/i18n";

/** The one language control, shared by the reading and explore shells. */
export function LanguageToggle() {
  const { t } = useTranslation();

  return (
    <button
      type="button"
      onClick={() => {
        void i18n.changeLanguage(i18n.language.startsWith("zh") ? "en-US" : "zh-CN");
      }}
      className="icon-btn"
      aria-label={t("nav.language")}
      title={t("nav.language")}
    >
      <Languages size={16} strokeWidth={1.6} />
    </button>
  );
}
