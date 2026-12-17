import { Tooltip, TooltipContent, TooltipProvider, TooltipTrigger } from "@ech0/ui/tooltip";
import { useQuery } from "@tanstack/react-query";
import { Link, useNavigate } from "@tanstack/react-router";
import { Activity, ArrowUpRight, Radio, Search, Tags, X, type LucideIcon } from "lucide-react";
import { useMemo, useRef, useState, type FormEvent } from "react";
import { useTranslation } from "react-i18next";
import { ACTIVITY_WEEKS, activityQuery } from "@/entities/echo";
import { tagListQuery } from "@/features/tags";
import { useSearchShortcut } from "@/hooks/use-search-shortcut";
import { connectPeersQuery } from "@/features/adminConnect/api";
import { TagLink } from "@/shared/ui/TagLink";
import type { InstanceIdentity } from "@/api/queries";

interface HeatmapCell {
  key: string;
  count: number;
  level: number;
}

/** One week column: the Sunday it starts on, then seven day cells. */
interface HeatmapColumn {
  start: Date;
  cells: (HeatmapCell | null)[];
}

/**
 * The right rail of the member home. Statistics, tags and peers are ambient
 * information: one column of sections divided by hairlines, each opened by its
 * own icon and label, the way Rote stacks its sidebar.
 */
export function HomeRail({
  identity,
  administrator,
  inert,
  circle = false,
}: {
  identity: InstanceIdentity;
  administrator: boolean;
  inert?: boolean;
  /** The Circle page carries only the peer wall; stats belong to the timeline. */
  circle?: boolean;
}) {
  const { t } = useTranslation();

  if (circle) {
    return (
      <aside className="app-rail" aria-label={identity.label} inert={inert}>
        <header className="rail-side__head">
          <Radio size={16} strokeWidth={1.8} aria-hidden="true" />
          <h2>{t("home.rail.connect")}</h2>
        </header>
        {administrator ? <PeersCard showOpenLink={false} heading={false} /> : null}
      </aside>
    );
  }

  return (
    <aside className="app-rail" aria-label={identity.label} inert={inert}>
      <header className="rail-side__head">
        <Activity size={16} strokeWidth={1.8} aria-hidden="true" />
        <h2>{t("home.rail.stats")}</h2>
      </header>
      <SearchField />
      <StatsCard />
      <TagsCard />
      {administrator ? <PeersCard /> : null}
    </aside>
  );
}

/** A section's opening line: an icon, the label, and an optional readout. */
function RailHeading({
  icon: Icon,
  title,
  meta,
  metaTitle,
}: {
  icon: LucideIcon;
  title: string;
  meta?: string;
  metaTitle?: string;
}) {
  return (
    <div className="rail-card__head">
      <Icon className="rail-card__icon" size={15} strokeWidth={1.8} aria-hidden="true" />
      <h2 className="rail-card__title">{title}</h2>
      {meta ? (
        <span className="rail-card__meta" title={metaTitle}>
          {meta}
        </span>
      ) : null}
    </div>
  );
}

/** The activity grid section, opened below the rail's divider-lined search row. */
function StatsCard() {
  const { t, i18n } = useTranslation();
  const { data: times = [], isPending } = useQuery(activityQuery);
  const [now] = useState(() => new Date());
  const number = useMemo(() => new Intl.NumberFormat(i18n.language), [i18n.language]);
  const weekdayLabels = useMemo(() => {
    const weekday = new Intl.DateTimeFormat(i18n.language, { weekday: "short" });
    return Array.from({ length: 7 }, (_, index) => weekday.format(new Date(2024, 0, 7 + index)));
  }, [i18n.language]);
  const { columns, total } = useMemo(() => buildHeatmap(times, now, ACTIVITY_WEEKS), [times, now]);
  const months = useMemo(() => {
    const month = new Intl.DateTimeFormat(i18n.language, { month: "short" });
    return monthMarks(columns, (date) => month.format(date));
  }, [columns, i18n.language]);
  const today = dayKey(now);
  const template = `repeat(${ACTIVITY_WEEKS}, minmax(0, 1fr))`;
  const readout = isPending ? "" : t("home.rail.heatmapTotal", { total: number.format(total) });

  return (
    <section className="rail-card">
      <div
        className="heatmap"
        role="group"
        aria-label={t("home.rail.heatmapSummary", { weeks: ACTIVITY_WEEKS })}
        aria-busy={isPending || undefined}
        data-pending={isPending || undefined}
      >
        <div className="heatmap__plot">
          <div className="heatmap__axis" style={{ gridTemplateColumns: template }} aria-hidden="true">
            {months.map((mark) => (
              <span
                key={mark.index}
                style={{
                  gridColumn: mark.index + 1,
                  justifySelf: mark.index >= ACTIVITY_WEEKS - 2 ? "end" : undefined,
                }}
              >
                {mark.label}
              </span>
            ))}
          </div>
          <div className="heatmap__days" aria-hidden="true">
            {weekdayLabels.map((label) => (
              <span key={label}>{label}</span>
            ))}
          </div>
          <TooltipProvider delay={0} closeDelay={100}>
            <div className="heatmap__grid" style={{ gridTemplateColumns: template }}>
              {columns.map((column) => (
                <div className="heatmap__column" key={column.start.getTime()}>
                  {column.cells.map((cell, index) =>
                    cell ? (
                      <Tooltip key={cell.key}>
                        <TooltipTrigger
                          className="heatmap__cell"
                          data-level={cell.level}
                          data-today={cell.key === today || undefined}
                          render={<span />}
                        />
                        <TooltipContent sideOffset={6}>
                          <div className="heatmap__tooltip">
                            <div>{cell.key.replaceAll("-", "/")}</div>
                            <div className="heatmap__tooltipCount">
                              {t("home.rail.heatmapCount", { count: cell.count })}
                            </div>
                          </div>
                        </TooltipContent>
                      </Tooltip>
                    ) : (
                      <span key={`empty-${index}`} className="heatmap__empty" />
                    ),
                  )}
                </div>
              ))}
            </div>
          </TooltipProvider>
        </div>
        <div className="heatmap__foot">
          <p className="heatmap__readout">{readout}</p>
          <span className="heatmap__legend" aria-hidden="true">
            {t("home.rail.heatmapLess")}
            <span className="heatmap__scale">
              {[1, 2, 3, 4, 5].map((level) => (
                <i key={level} data-level={level} />
              ))}
            </span>
            {t("home.rail.heatmapMore")}
          </span>
        </div>
      </div>
    </section>
  );
}

function SearchField() {
  const { t } = useTranslation();
  const navigate = useNavigate();
  const inputRef = useRef<HTMLInputElement>(null);
  const [term, setTerm] = useState("");
  useSearchShortcut(inputRef);
  const shortcutLabel = /Mac|iP(hone|ad|od)/.test(navigator.platform) ? "⌘K" : "Ctrl K";

  const submit = (event: FormEvent<HTMLFormElement>) => {
    event.preventDefault();
    const q = term.trim();
    // An empty Enter keeps the user here rather than opening an idle page.
    if (q.length === 0) {
      inputRef.current?.focus();
      return;
    }
    void navigate({ to: "/search", search: { q } });
  };

  return (
    <form className="rail-search" role="search" onSubmit={submit}>
      <input
        ref={inputRef}
        type="search"
        value={term}
        autoComplete="off"
        spellCheck={false}
        enterKeyHint="search"
        placeholder={t("search.placeholder")}
        aria-label={t("search.title")}
        aria-keyshortcuts="Meta+K Control+K"
        onChange={(event) => setTerm(event.target.value)}
        onKeyDown={(event) => {
          if (event.key !== "Escape") return;
          setTerm("");
          event.currentTarget.blur();
        }}
      />
      {term.length > 0 ? (
        <button
          type="button"
          className="rail-search__clear"
          aria-label={t("search.clear")}
          title={t("search.clear")}
          onClick={() => {
            setTerm("");
            inputRef.current?.focus();
          }}
        >
          <X size={12} strokeWidth={2.2} aria-hidden="true" />
        </button>
      ) : (
        <kbd className="rail-search__kbd" aria-hidden="true">
          {shortcutLabel}
        </kbd>
      )}
      <Search className="rail-search__icon" size={15} strokeWidth={1.8} aria-hidden="true" />
    </form>
  );
}

/** How many tags the rail shows before the cloud asks for a tap. */
const RAIL_TAG_LIMIT = 16;

/**
 * The tag cloud, most-used first. It starts collapsed at Rote's sixteen-chip
 * ceiling; one chip toggles the tail in place without a link out.
 */
function TagsCard() {
  const { t } = useTranslation();
  const { data: tags = [], isPending, isError } = useQuery(tagListQuery);
  const [collapsed, setCollapsed] = useState(true);
  const visible = collapsed ? tags.slice(0, RAIL_TAG_LIMIT) : tags;

  // An empty section would draw a heading over nothing; the rail omits it.
  if (isPending || isError || tags.length === 0) return null;

  return (
    <section className="rail-card">
      <RailHeading icon={Tags} title={t("home.rail.tags")} />
      <ul className="rail-tags" aria-label={t("home.rail.tags")}>
        {visible.map((tag) => (
          <li key={tag.id}>
            <TagLink
              tag={tag}
              variant="chip"
              count={tag.usageCount}
              countStyle="bare"
              className="rail-tag"
            />
          </li>
        ))}
        {tags.length > RAIL_TAG_LIMIT ? (
          <li>
            <button
              type="button"
              className="rail-tag rail-tag--toggle"
              aria-expanded={!collapsed}
              onClick={() => setCollapsed((current) => !current)}
            >
              {t(collapsed ? "home.rail.tagsMore" : "home.rail.tagsLess")}
            </button>
          </li>
        ) : null}
      </ul>
    </section>
  );
}

/** The server's probe outcome; the rail carries the same words as the admin list. */
const PEER_STATUS_KEYS = {
  ok: "admin.connect.peer.status.ok",
  stale: "admin.connect.peer.status.stale",
  error: "admin.connect.peer.status.error",
  identity_changed: "admin.connect.peer.status.identity_changed",
  unknown: "admin.connect.peer.status.unknown",
} as const;

/** The rail shows two rows of peer logos; the count readout carries the rest. */
const RAIL_PEER_LIMIT = 8;

function PeersCard({
  showOpenLink = true,
  heading = true,
}: {
  showOpenLink?: boolean;
  heading?: boolean;
}) {
  const { t } = useTranslation();
  const { data: peers = [], isPending, isError } = useQuery(connectPeersQuery);
  const visible = peers.slice(0, RAIL_PEER_LIMIT);
  // The list is capped here, so a longer set reads as shown/total.
  const meta =
    peers.length > visible.length
      ? `${visible.length}/${peers.length}`
      : peers.length > 0
        ? String(peers.length)
        : undefined;

  return (
    <section className="rail-card">
      {heading ? (
        <RailHeading icon={Radio} title={t("home.rail.peers")} meta={meta} />
      ) : null}
      {isPending || isError ? null : visible.length === 0 ? (
        <p className="rail-card__empty">{t("home.rail.peersEmpty")}</p>
      ) : (
        <ul className="rail-peers">
          {visible.map((peer) => {
            const host = domainOf(peer.url);
            const name = peer.name?.trim() || host;
            const logo = peer.logoUrl?.trim();
            const status = t(
              PEER_STATUS_KEYS[peer.status as keyof typeof PEER_STATUS_KEYS] ??
                "admin.connect.peer.status.unknown",
            );
            const label = `${name} — ${status}`;
            return (
              <li key={peer.id}>
                <a
                  className="rail-peer"
                  href={peer.url}
                  target="_blank"
                  rel="noopener noreferrer"
                  data-status={peer.status}
                  title={label}
                  aria-label={label}
                >
                  {logo ? (
                    <img
                      className="rail-peer__logo"
                      src={logo}
                      alt=""
                      loading="lazy"
                      referrerPolicy="no-referrer"
                    />
                  ) : (
                    <span className="rail-peer__fallback" aria-hidden="true">
                      {(name.slice(0, 1) || "?").toUpperCase()}
                    </span>
                  )}
                  <span className="rail-peer__dot" data-status={peer.status} aria-hidden="true" />
                </a>
              </li>
            );
          })}
        </ul>
      )}
      {showOpenLink ? (
        <Link to="/" search={{ tab: "circle" }} className="rail-card__link">
          {t("home.rail.peersOpen")}
          <ArrowUpRight size={12} strokeWidth={2} aria-hidden="true" />
        </Link>
      ) : null}
    </section>
  );
}

/**
 * Build Sunday-first week columns, the current week last. Days after today
 * stay empty so every column holds seven cells and the grid keeps its width.
 */
function buildHeatmap(
  times: readonly string[],
  now: Date,
  weeks: number,
): { columns: HeatmapColumn[]; total: number } {
  const counts = new Map<string, number>();
  for (const value of times) {
    const key = dayKey(new Date(value));
    if (key) counts.set(key, (counts.get(key) ?? 0) + 1);
  }

  const today = startOfDay(now);
  const cursor = new Date(today);
  cursor.setDate(cursor.getDate() - cursor.getDay());
  cursor.setDate(cursor.getDate() - (weeks - 1) * 7);

  const columns: HeatmapColumn[] = [];
  let total = 0;
  for (let column = 0; column < weeks; column += 1) {
    const start = new Date(cursor);
    const cells: (HeatmapCell | null)[] = [];
    for (let index = 0; index < 7; index += 1) {
      const key = dayKey(cursor);
      if (!key || cursor > today) {
        cells.push(null);
      } else {
        const count = counts.get(key) ?? 0;
        total += count;
        cells.push({ key, count, level: levelOf(count) });
      }
      cursor.setDate(cursor.getDate() + 1);
    }
    columns.push({ start, cells });
  }

  return { columns, total };
}

/**
 * One label per month, pinned to the week its month starts. A month landing
 * in the very next column is dropped: at 12px, two labels a column apart
 * collide, while one column of clearance still reads.
 */
function monthMarks(
  columns: readonly HeatmapColumn[],
  format: (date: Date) => string,
): { index: number; label: string }[] {
  const marks: { index: number; label: string }[] = [];
  let seen = -1;
  for (const [index, column] of columns.entries()) {
    const month = column.start.getMonth();
    if (month === seen) continue;
    seen = month;
    const last = marks[marks.length - 1];
    if (last && index - last.index < 2) continue;
    marks.push({ index, label: format(column.start) });
  }
  return marks;
}

/** Rote's five-step ramp: each echo climbs one step, capped at full green. */
function levelOf(count: number): number {
  if (count <= 0) return 0;
  return Math.min(count, 5);
}

function startOfDay(value: Date): Date {
  const date = new Date(value);
  date.setHours(0, 0, 0, 0);
  return date;
}

function dayKey(value: Date): string {
  if (Number.isNaN(value.getTime())) return "";
  const year = value.getFullYear();
  const month = String(value.getMonth() + 1).padStart(2, "0");
  const day = String(value.getDate()).padStart(2, "0");
  return `${year}-${month}-${day}`;
}

function domainOf(url: string): string {
  try {
    return new URL(url).hostname.replace(/^www\./, "");
  } catch {
    return url.replace(/^https?:\/\//, "").replace(/\/$/, "");
  }
}
