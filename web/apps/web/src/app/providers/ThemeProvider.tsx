import { useEffect, type ReactNode } from "react";
import { applyTheme, syncThemeFromStorage } from "./theme";

/**
 * Applies the stored theme after mount and follows changes made in another
 * tab. The inline script in `index.html` covers the first paint, so this
 * provider never causes a flash.
 */
export function ThemeProvider({ children }: { children: ReactNode }) {
  useEffect(() => {
    applyTheme();

    window.addEventListener("storage", syncThemeFromStorage);
    return () => window.removeEventListener("storage", syncThemeFromStorage);
  }, []);

  return children;
}
