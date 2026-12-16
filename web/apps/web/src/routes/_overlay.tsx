import { Outlet, createFileRoute, useMatchRoute, useNavigate } from "@tanstack/react-router";
import { useCallback, useEffect, useRef, useState } from "react";
import { useTranslation } from "react-i18next";
import { requireSession } from "../app/access";
import { HomeShell } from "../app/layouts/HomeShell";
import { SideSheet } from "../app/layouts/SideSheet";
import { SETTINGS_NAV } from "../app/navigation";
import { homeBackgroundSearch, panelReturnHref, registerPanelClose } from "../app/panel-background";
import { HomePage } from "../pages/HomePage";

/**
 * Surfaces that open as a panel over the timeline instead of replacing it.
 * The reading surface stays mounted behind the sheet, so closing returns to
 * exactly the feed the visitor left.
 */
export const Route = createFileRoute("/_overlay")({
  beforeLoad: async ({ context, location }) => {
    await requireSession(context, location.href);
  },
  component: OverlayLayout,
});

function OverlayLayout() {
  const { t } = useTranslation();
  const navigate = useNavigate();
  const matchRoute = useMatchRoute();
  const [closing, setClosing] = useState(false);
  const closingRef = useRef(false);
  const timerRef = useRef<number | null>(null);

  const settingsItem = SETTINGS_NAV.flatMap((group) => group.items).find((item) =>
    Boolean(matchRoute({ to: item.to, fuzzy: !item.exact })),
  );
  const inSettings = Boolean(matchRoute({ to: "/settings", fuzzy: true }));
  const title = inSettings
    ? t(settingsItem?.labelKey ?? "settings.title")
    : t("notifications.title");

  const close = useCallback(() => {
    if (closingRef.current) return;
    closingRef.current = true;
    setClosing(true);

    // Phones show the panel in place, so there is no exit to wait for.
    const still = window.matchMedia("(prefers-reduced-motion: reduce), (width < 640px)").matches;
    timerRef.current = window.setTimeout(
      () => {
        void navigate({ href: panelReturnHref(), replace: true });
      },
      still ? 0 : 240,
    );
  }, [navigate]);

  useEffect(() => {
    return () => {
      if (timerRef.current !== null) window.clearTimeout(timerRef.current);
    };
  }, []);

  // The destination that opened the sheet retracts it on a second click.
  useEffect(
    () => registerPanelClose(inSettings ? "/settings" : "/notifications", close),
    [close, inSettings],
  );

  return (
    <HomeShell overlay>
      <HomePage search={homeBackgroundSearch()} background />

      <SideSheet title={title} closing={closing} onClose={close}>
        <Outlet />
      </SideSheet>
    </HomeShell>
  );
}
