import { useIsFetching, useQuery, useQueryClient } from "@tanstack/react-query";
import { Link, useLocation, useMatchRoute, useNavigate } from "@tanstack/react-router";
import { Dialog, DialogContent, DialogTitle } from "@ech0/ui/dialog";
import { Plus, RefreshCw, ScanFace, type LucideIcon } from "lucide-react";
import { useEffect, useState, type AnimationEvent, type ReactNode } from "react";
import { useTranslation } from "react-i18next";
import type { Session } from "@ech0/api-client";
import { api } from "@/api/client";
import { useInstanceIdentity } from "@/api/queries";
import { sessionQuery } from "@/api/session";
import { BrandMark } from "@/components/ui/Brand";
import { connectFeedKey } from "@/entities/echo";
import { EchoComposer } from "@/features/composer";
import { unreadCountQuery } from "@/features/notifications/api";
import { isAdministrator } from "@/lib/auth";
import { Avatar } from "@/shared/ui/Avatar";
import { togglePanel } from "../panel-background";
import { NAV_ITEMS } from "../navigation";
import { CenterBarLeadContent } from "./CenterBarLeadContent";
import { ExploreCenter, ExploreRightRail, ExploreShell } from "./ExploreShell";
import { HomeRail } from "./home/HomeRail";
import { useCenterBarLead } from "./useCenterBarLead";
/**
 * Answers a tap with the glyph's one-shot swing. A tap while it still runs
 * rewinds it instead of letting two swings queue up; the marker is dropped on
 * animation end so the icon returns to its plain CSS state.
 */
function playTap(link: HTMLElement) {
  // A reader who asked for less motion keeps the color cue, not the swing.
  if (window.matchMedia("(prefers-reduced-motion: reduce)").matches) return;

  const glyph = link.querySelector<SVGElement>("[data-tap]");
  if (!glyph) return;

  glyph.dataset.tapActive = "";
  // `currentTime` restarts an animation the attribute change could not.
  for (const animation of glyph.getAnimations()) animation.currentTime = 0;
}

/**
 * The destination a nav tap asked for. Module scope on purpose: the shell
 * remounts whenever a section swaps, and the arrival, not the click, is what
 * owns the swing.
 */
let pendingDestination: string | null = null;

/** A nav glyph that carries the tap swing and clears it. */
function NavGlyph({
  icon: Icon,
  size,
  className,
}: {
  icon: LucideIcon;
  size: number;
  className?: string;
}) {
  return (
    <Icon
      size={size}
      strokeWidth={1.7}
      className={className}
      aria-hidden="true"
      data-tap=""
      onAnimationEnd={(event: AnimationEvent<SVGSVGElement>) => {
        event.currentTarget.removeAttribute("data-tap-active");
      }}
    />
  );
}

/**
 * The member workspace, matching the three-column home draft:
 *
 * - left: primary navigation, publish, and the account;
 * - centre: the instance brand header over one card that never disappears;
 * - right: the activity/search/tag/peer rail, which drops at 768px once
 *   the left column has already given up its labels at 1024px.
 *
 * Below 640px the left column becomes a bottom tab bar: the same primary
 * destinations, icon over label, above the phone's safe area.
 *
 * Signed-out public pages use `ExploreShell`, so the public reading surface
 * keeps one layout from the landing page into its detail and index routes.
 */
export function HomeShell({
  children,
  overlay = false,
}: {
  children: ReactNode;
  /** A side sheet owns the content; the rail behind it is unavailable. */
  overlay?: boolean;
}) {
  const { data: session = null } = useQuery(sessionQuery);
  const explore = useLocation({ select: (location) => location.pathname === "/explore" });
  const circle = useLocation({
    select: (location) =>
      location.pathname === "/" && new URLSearchParams(location.searchStr).get("tab") === "circle",
  });

  return session ? (
    <MemberShell session={session} overlay={overlay} explore={explore} circle={circle}>
      {children}
    </MemberShell>
  ) : (
    <ExploreShell titleAs="span" overlay={overlay}>
      {explore || overlay ? children : <div className="explore-body">{children}</div>}
    </ExploreShell>
  );
}

function MemberShell({
  session,
  overlay,
  explore,
  circle,
  children,
}: {
  session: Session;
  overlay: boolean;
  explore: boolean;
  circle: boolean;
  children: ReactNode;
}) {
  const { t } = useTranslation();
  const identity = useInstanceIdentity();
  const label = identity.label || t("brand.name");
  const { data: unreadCount = 0 } = useQuery(unreadCountQuery);
  const pathname = useLocation({ select: (location) => location.pathname });
  const studio = pathname === "/articles";
  const lead = useCenterBarLead();
  const [composerOpen, setComposerOpen] = useState(false);

  useEffect(() => {
    if (pendingDestination !== pathname) return;

    // The tapped link can be torn down before its animation is seen, so the
    // destination plays the swing itself, once its own bar is on screen.
    const link = [
      ...document.querySelectorAll<HTMLAnchorElement>(".app-nav__link, .app-tabbar__link"),
    ].find(
      (candidate) =>
        candidate.getAttribute("href") === pathname && candidate.getClientRects().length > 0,
    );
    if (!link) return;

    pendingDestination = null;
    playTap(link);
  }, [pathname]);

  return (
    <div className="app-page">
      {explore ? (
        <div className="app-frame app-frame--explore">
          <Sidebar unreadCount={unreadCount} />
          <ExploreCenter signedIn>{children}</ExploreCenter>
          <ExploreRightRail />
        </div>
      ) : (
        <div className={studio ? "app-frame app-frame--studio" : "app-frame"}>
          <Sidebar unreadCount={unreadCount} />

          <main className="app-center" id="main">
            <header className="app-center__head">
              {lead ? (
                <CenterBarLeadContent lead={lead} />
              ) : circle ? (
                <CircleBar />
              ) : (
                <Link to="/" className="app-center__brand" aria-label={label}>
                  <span className="app-center__logo">
                    {identity.logoUrl ? (
                      <img src={identity.logoUrl} alt="" />
                    ) : (
                      <BrandMark size={30} />
                    )}
                  </span>
                  <span className="app-center__title">{label}</span>
                </Link>
              )}
            </header>
            {/* No `x-scrollbar`: styling the webkit scrollbar switches the
              scroller to a classic one, which reserves a gutter and paints the
              thumb whenever the feed *can* scroll. The platform scrollbar shows
              up only while the reader scrolls. */}
            <div className="app-center__card">{children}</div>
          </main>

          <HomeRail
            identity={identity}
            administrator={isAdministrator(session)}
            inert={overlay || undefined}
            circle={circle}
          />
        </div>
      )}

      <button
        type="button"
        className="app-fab"
        aria-label={t("nav.compose")}
        title={t("nav.compose")}
        onClick={() => setComposerOpen(true)}
        inert={overlay || undefined}
      >
        <Plus size={20} strokeWidth={2} aria-hidden="true" />
      </button>

      {/* The phone bar stays live under a panel: it is how the panel is left. */}
      <TabBar session={session} unreadCount={unreadCount} />

      <Dialog open={composerOpen} onOpenChange={setComposerOpen}>
        <DialogContent className="max-w-[36rem]">
          <DialogTitle className="sr-only">{t("composer.title")}</DialogTitle>
          <EchoComposer surface="dialog" onPublished={() => setComposerOpen(false)} />
        </DialogContent>
      </Dialog>
    </div>
  );
}

/** The Circle's centre bar: its name, description, and refresh in the bar. */
function CircleBar() {
  const { t } = useTranslation();
  const queryClient = useQueryClient();
  const fetching = useIsFetching({ queryKey: connectFeedKey }) > 0;

  return (
    <div className="flex min-w-0 flex-1 items-center gap-3">
      <div className="min-w-0 flex-1">
        <h1 className="app-center__title">{t("home.circle")}</h1>
        <p className="app-center__subtitle">{t("hub.description")}</p>
      </div>
      <button
        type="button"
        onClick={() => void queryClient.invalidateQueries({ queryKey: connectFeedKey })}
        disabled={fetching}
        aria-label={t("hub.refresh")}
        title={t("hub.refresh")}
        className="grid size-8 shrink-0 place-items-center rounded-pill border border-transparent text-ink-2 transition-colors hover:border-line hover:bg-surface hover:text-ink focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-ink disabled:opacity-50"
      >
        <RefreshCw
          className={fetching ? "size-4 animate-spin motion-reduce:animate-none" : "size-4"}
          aria-hidden="true"
        />
      </button>
    </div>
  );
}

/** A member's phone navigation: the same destinations as the sidebar, icon over label. */
function TabBar({ session, unreadCount }: { session: Session; unreadCount: number }) {
  const { t } = useTranslation();
  const navigate = useNavigate();
  const matchRoute = useMatchRoute();

  const name = session.user.nickname || session.user.username;
  const initial = name.slice(0, 1).toUpperCase() || "?";
  const avatarUrl = session.user.avatarFileId
    ? api.files.contentURL(session.user.avatarFileId)
    : null;

  return (
    <nav className="app-tabbar" aria-label={t("nav.primary")}>
      {NAV_ITEMS.map(({ to, labelKey, icon: Icon, exact }) => {
        const active = Boolean(matchRoute({ to, fuzzy: !exact }));
        const unread = to === "/notifications" && unreadCount > 0;
        return (
          <Link
            key={to}
            to={to}
            className="app-tabbar__link"
            data-active={active || undefined}
            aria-current={active ? "page" : undefined}
            aria-label={
              unread ? t("notifications.unreadCount", { total: unreadCount }) : t(labelKey)
            }
            title={t(labelKey)}
            onClick={(event) => {
              // A move is answered by the arrival; staying put, right here.
              if (!active) {
                pendingDestination = to;
                return;
              }
              playTap(event.currentTarget);
              if (togglePanel(to)) event.preventDefault();
            }}
          >
            <span className="app-tabbar__glyph">
              <NavGlyph icon={Icon} size={22} />
              {unread ? <span className="app-tabbar__dot" aria-hidden="true" /> : null}
            </span>
            <span className="app-tabbar__label">{t(labelKey)}</span>
          </Link>
        );
      })}

      <button
        type="button"
        className="app-tabbar__link"
        aria-label={t("nav.settings")}
        title={name}
        onClick={() => {
          // Choosing the section that is already open retracts its panel.
          if (togglePanel("/settings")) return;
          void navigate({ to: "/settings" });
        }}
      >
        <span className="app-tabbar__glyph">
          <Avatar src={avatarUrl ?? ""} fallback={initial} aria-hidden="true" className="size-6" />
        </span>
        <span className="app-tabbar__label">{t("nav.settings")}</span>
      </button>
    </nav>
  );
}

interface SidebarProps {
  unreadCount: number;
}

function Sidebar({ unreadCount }: SidebarProps) {
  const { t } = useTranslation();
  const navigate = useNavigate();
  const matchRoute = useMatchRoute();
  const settingsActive = Boolean(matchRoute({ to: "/settings", fuzzy: true }));

  const openAccount = () => {
    // Choosing the section that is already open retracts its panel.
    if (togglePanel("/settings")) return;
    void navigate({ to: "/settings" });
  };

  return (
    <aside id="app-sidebar" className="app-nav" aria-label={t("nav.primary")}>
      <div className="app-nav__center">
        <nav className="app-nav__list" aria-label={t("nav.primary")}>
          {NAV_ITEMS.map(({ to, labelKey, icon: Icon, exact }) => {
            const active = Boolean(matchRoute({ to, fuzzy: !exact }));
            return (
              <Link
                key={to}
                to={to}
                className="app-nav__link"
                data-active={active || undefined}
                aria-current={active ? "page" : undefined}
                title={t(labelKey)}
                onClick={(event) => {
                  // A move is answered by the arrival; staying put, right here.
                  if (!active) {
                    pendingDestination = to;
                    return;
                  }
                  playTap(event.currentTarget);
                  if (togglePanel(to)) event.preventDefault();
                }}
              >
                <NavGlyph icon={Icon} size={18} className="app-nav__icon" />
                <span className="app-nav__label">{t(labelKey)}</span>
                {to === "/notifications" && unreadCount > 0 ? (
                  <>
                    <span className="app-nav__dot" aria-hidden="true" />
                    <span className="sr-only">
                      {t("notifications.unreadCount", { total: unreadCount })}
                    </span>
                  </>
                ) : null}
              </Link>
            );
          })}
        </nav>

        <button
          type="button"
          className="app-nav__account"
          data-active={settingsActive || undefined}
          aria-current={settingsActive ? "page" : undefined}
          title={t("nav.settings")}
          onClick={openAccount}
        >
          <NavGlyph icon={ScanFace} size={18} className="app-nav__icon" />
          <span className="app-nav__label">{t("nav.settings")}</span>
        </button>
      </div>
    </aside>
  );
}
