import { cn } from "@ech0/ui/cn";
import { Moon, Sun } from "lucide-react";
import { useTranslation } from "react-i18next";
import { useTheme } from "../providers/theme";

/** The one theme control, shared by every shell. */
export function ThemeToggle({ className }: { className?: string }) {
  const { t } = useTranslation();
  const { mode, toggle } = useTheme();
  const Icon = mode === "dark" ? Moon : Sun;
  const next = mode === "dark" ? "light" : "dark";

  return (
    <button
      type="button"
      onClick={toggle}
      className={cn("icon-btn", className)}
      aria-label={t("appearance.theme")}
      title={t(`appearance.${next}`)}
    >
      <Icon size={16} strokeWidth={1.6} />
    </button>
  );
}
