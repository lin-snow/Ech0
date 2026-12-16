import { cleanup } from "@testing-library/react";
import i18next from "i18next";
import { initReactI18next } from "react-i18next";
import { afterEach, vi } from "vite-plus/test";
import { enUS } from "@/locales/en-US";

// The app boots i18n from IndexedDB-backed settings; tests only need the
// English catalogue so `t()` returns copy instead of keys.
void i18next.use(initReactI18next).init({
  lng: "en-US",
  fallbackLng: "en-US",
  resources: { "en-US": { translation: enUS } },
  interpolation: { escapeValue: false },
});

afterEach(cleanup);

class ResizeObserverMock implements ResizeObserver {
  observe(): void {}
  unobserve(): void {}
  disconnect(): void {}
}

vi.stubGlobal("ResizeObserver", ResizeObserverMock);

if (!window.matchMedia) {
  Object.defineProperty(window, "matchMedia", {
    writable: true,
    value: (query: string) => ({
      matches: false,
      media: query,
      onchange: null,
      addListener: () => {},
      removeListener: () => {},
      addEventListener: () => {},
      removeEventListener: () => {},
      dispatchEvent: () => false,
    }),
  });
}

Element.prototype.scrollIntoView = () => {};

// jsdom has no layout, so the router's scroll restoration is a no-op here.
window.scrollTo = () => {};
