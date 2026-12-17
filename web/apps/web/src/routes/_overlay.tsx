import { useQuery } from "@tanstack/react-query";
import { Outlet, createFileRoute, useMatchRoute, useNavigate } from "@tanstack/react-router";
import { useCallback, useEffect, useRef, useState } from "react";
import { useTranslation } from "react-i18next";
import { sessionQuery } from "../api/session";
import { requireSession } from "../app/access";
import { HomeShell } from "../app/layouts/HomeShell";
import { SideSheet } from "../app/layouts/SideSheet";
import { SETTINGS_NAV } from "../app/navigation";
import {
  homeBackgroundSearch,
  isProfilePath,
  panelReturnHref,
  registerPanelClose,
} from "../app/panel-background";
import { ExplorePage } from "../pages/ExplorePage";
import { HomePage } from "../pages/HomePage";

/**
 * Surfaces that open as a panel over the timeline instead of replacing it.
 * The reading surface stays mounted behind the sheet, so closing returns to
 * exactly the feed the visitor left.
 */
export const Route = createFileRoute("/_overlay")({
  beforeLoad: async ({ context, location }) => {
    // Profiles are public reading surfaces; only account panels require a session.
    if (isProfilePath(location.pathname)) return;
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
  const { data: session = null } = useQuery(sessionQuery);

  const profileMatch = matchRoute({ to: "/u/$username", fuzzy: false });
  const isProfile = Boolean(profileMatch);
  const settingsItem = SETTINGS_NAV.flatMap((group) => group.items).find((item) =>
    Boolean(matchRoute({ to: item.to, fuzzy: !item.exact })),
  );
  const inSettings = Boolean(matchRoute({ to: "/settings", fuzzy: true }));
  const panelRoot =
    profileMatch && typeof profileMatch === "object"
      ? `/u/${profileMatch.username}`
      : inSettings
        ? "/settings"
        : "/notifications";
  const title =
    profileMatch && typeof profileMatch === "object"
      ? `@${profileMatch.username}`
      : inSettings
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
  useEffect(() => registerPanelClose(panelRoot, close), [close, panelRoot]);

  return (
    <HomeShell overlay>
      {session ? <HomePage search={homeBackgroundSearch()} background /> : <ExplorePage />}

      <SideSheet
        key={isProfile ? "profile" : "panel"}
        title={title}
        closing={closing}
        expandable={!isProfile}
        onClose={close}
      >
        <Outlet />
      </SideSheet>
    </HomeShell>
  );
}
