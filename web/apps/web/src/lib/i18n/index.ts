import i18n from "i18next";
import { initReactI18next } from "react-i18next";
import type { Messages } from "@/locales/en-US";
import { enUS } from "@/locales/en-US";
import { zhCN } from "@/locales/zh-CN";
import { detectLocale, FALLBACK_LOCALE, persistLocale } from "./locales";

const initialLocale = detectLocale();

void i18n.use(initReactI18next).init({
  resources: {
    "en-US": { translation: enUS },
    "zh-CN": { translation: zhCN },
  },
  lng: initialLocale,
  fallbackLng: FALLBACK_LOCALE,
  interpolation: { escapeValue: false },
  returnNull: false,
});

function applyDocumentLocale(locale: string): void {
  if (typeof document !== "undefined") document.documentElement.lang = locale;
}

applyDocumentLocale(initialLocale);

i18n.on("languageChanged", (locale) => {
  persistLocale(locale);
  applyDocumentLocale(locale);
});

declare module "i18next" {
  interface CustomTypeOptions {
    defaultNS: "translation";
    resources: { translation: Messages };
  }
}

export default i18n;
