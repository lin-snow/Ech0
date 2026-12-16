import type { ParseKeys } from "i18next";
import {
  Bell,
  Compass,
  FileText,
  Fingerprint,
  Globe,
  HardDrive,
  Home,
  Info,
  KeyRound,
  MessageSquare,
  Palette,
  Settings,
  SlidersHorizontal,
  User,
  Users,
  Zap,
  type LucideIcon,
} from "lucide-react";
import type { FileRouteTypes } from "@/routeTree.gen";

/** Every navigation target is a registered route path. */
export type RouteTo = FileRouteTypes["to"];
/** Translation keys stay literal so a missing nav label is a type error. */
export type NavLabelKey = ParseKeys;

export interface NavItem {
  to: "/" | "/explore" | "/notifications" | "/articles";
  labelKey: "nav.timeline" | "nav.explore" | "nav.notifications" | "nav.articles";
  icon: LucideIcon;
  exact?: boolean;
}

/**
 * One nav table for the desktop sidebar and the phone tab bar. Tags are not a
 * destination of their own: the home rail carries the cloud and every chip
 * opens its feed.
 */
export const NAV_ITEMS: readonly NavItem[] = [
  { to: "/", labelKey: "nav.timeline", icon: Home, exact: true },
  { to: "/explore", labelKey: "nav.explore", icon: Compass },
  { to: "/notifications", labelKey: "nav.notifications", icon: Bell },
  { to: "/articles", labelKey: "nav.articles", icon: FileText },
];

export interface SectionNavItem {
  to: RouteTo;
  labelKey: NavLabelKey;
  icon: LucideIcon;
  /** Exact match for section landing pages such as `/admin`. */
  exact?: boolean;
}

export interface SectionNavGroup {
  /** Optional heading; flat sections omit it. */
  labelKey?: NavLabelKey;
  items: readonly SectionNavItem[];
}

/** Personal account preferences. Every signed-in member sees this list. */
export const SETTINGS_NAV: readonly SectionNavGroup[] = [
  {
    items: [
      { to: "/settings/profile", labelKey: "settings.sections.profile", icon: User },
      { to: "/settings/security", labelKey: "settings.sections.security", icon: Fingerprint },
      { to: "/settings/appearance", labelKey: "settings.sections.appearance", icon: Palette },
      {
        to: "/settings/notifications",
        labelKey: "settings.sections.notifications",
        icon: Bell,
      },
      { to: "/settings/about", labelKey: "settings.sections.about", icon: Info },
    ],
  },
];

/**
 * Instance administration: Instance, Users, Content, Integrations, System, from
 * what the instance holds to how it talks to the outside world. Groups exist
 * only in this table; every destination keeps a flat URL so deep links stay
 * predictable.
 *
 * Only sections the API actually backs earn a slot. Mail and policy still share
 * `/admin/notifications`, and outbound network, snapshots, and bot challenges
 * share `/admin/advanced`, so those stay one destination each until they earn
 * their own page.
 */
export const ADMIN_NAV: readonly SectionNavGroup[] = [
  {
    labelKey: "admin.groups.instance",
    items: [
      {
        to: "/admin/general",
        labelKey: "admin.sections.general",
        icon: Settings,
      },
      {
        to: "/admin/storage",
        labelKey: "admin.sections.storage",
        icon: HardDrive,
      },
    ],
  },
  {
    labelKey: "admin.groups.users",
    items: [
      {
        to: "/admin/users",
        labelKey: "admin.sections.users",
        icon: Users,
      },
    ],
  },
  {
    labelKey: "admin.groups.content",
    items: [
      {
        to: "/admin/comments",
        labelKey: "admin.sections.comments",
        icon: MessageSquare,
      },
    ],
  },
  {
    labelKey: "admin.groups.integrations",
    items: [
      {
        to: "/admin/connect",
        labelKey: "admin.sections.connect",
        icon: Globe,
      },
      {
        to: "/admin/webhooks",
        labelKey: "admin.sections.webhooks",
        icon: Zap,
      },
      {
        to: "/admin/authentication",
        labelKey: "admin.sections.authentication",
        icon: Fingerprint,
      },
    ],
  },
  {
    labelKey: "admin.groups.system",
    items: [
      {
        to: "/admin/notifications",
        labelKey: "admin.sections.notifications",
        icon: Bell,
      },
      {
        to: "/admin/access-tokens",
        labelKey: "admin.sections.accessTokens",
        icon: KeyRound,
      },
      {
        to: "/admin/advanced",
        labelKey: "admin.sections.advanced",
        icon: SlidersHorizontal,
      },
    ],
  },
];
