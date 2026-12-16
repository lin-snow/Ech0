import { Tooltip, TooltipContent, TooltipProvider, TooltipTrigger } from "@ech0/ui/tooltip";
import { useQuery } from "@tanstack/react-query";
import { Link, useNavigate } from "@tanstack/react-router";
import { Activity, ArrowUpRight, Radio, Search, Server, Tags, X, type LucideIcon } from "lucide-react";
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
  label: string;
}

/** One week column: the Monday it starts on, then seven day cells. */
interface HeatmapColumn {
  start: Date;
  cells: (HeatmapCell | null)[];
}

/**
 * The right rail of the member home. Statistics, peers and instance facts are
 * ambient information: one column of sections divided by hairlines, each
 * opened by its own icon and label, the way Rote stacks its sidebar.
 */
export function HomeRail({
  identity,
  administrator,
  inert,
}: {
  identity: InstanceIdentity;
  administrator: boolean;
  inert?: boolean;
}) {
  const { t } = useTranslation();

  return (
    <aside className="app-rail" aria-label={identity.label} inert={inert}>
      <header className="rail-side__head">
        <Activity size={16} strokeWidth={1.8} aria-hidden="true" />
        <h2>{t("home.rail.stats")}</h2>
      </header>
      <StatsCard />
      <TagsCard />
      {administrator ? <PeersCard /> : null}
      <InstanceCard identity={identity} />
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

/** Search and the activity grid share one section, as in Rote's statistics. */
function StatsCard() {
  const { t, i18n } = useTranslation();
  const { data: times = [], isPending } = useQuery(activityQuery);
  const [now] = useState(() => new Date());
  const number = useMemo(() => new Intl.NumberFormat(i18n.language), [i18n.language]);
  const { columns, total } = useMemo(() => {
    const day = new Intl.DateTimeFormat(i18n.language, { month: "short", day: "numeric" });
    return buildHeatmap(times, now, ACTIVITY_WEEKS, (date, count) =>
      t("home.rail.heatmapDay", { date: day.format(date), count }),
    );
  }, [times, now, i18n.language, t]);
  const months = useMemo(() => {
    const month = new Intl.DateTimeFormat(i18n.language, { month: "short" });
    return monthMarks(columns, (date) => month.format(date));
  }, [columns, i18n.language]);
  const today = dayKey(now);
  const template = `repeat(${ACTIVITY_WEEKS}, minmax(0, 1fr))`;
  const readout = isPending ? "" : t("home.rail.heatmapTotal", { total: number.format(total) });

  return (
    <section className="rail-card">
      <SearchField />
      <div
        className="heatmap"
        role="group"
        aria-label={t("home.rail.heatmapSummary", { weeks: ACTIVITY_WEEKS })}
        aria-busy={isPending || undefined}
        data-pending={isPending || undefined}
      >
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
                      <TooltipContent sideOffset={6}>{cell.label}</TooltipContent>
                    </Tooltip>
                  ) : (
                    <span key={`empty-${index}`} className="heatmap__empty" />
                  ),
                )}
              </div>
            ))}
          </div>
        </TooltipProvider>
        <div className="heatmap__foot">
          <p className="heatmap__readout">{readout}</p>
          <span className="heatmap__legend" aria-hidden="true">
            {t("home.rail.heatmapLess")}
            <span className="heatmap__scale">
              {[1, 2, 3, 4].map((level) => (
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
      <Search size={14} strokeWidth={1.8} aria-hidden="true" />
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
    </form>
  );
}

/** How many tags the rail shows before the cloud asks for a tap. */
const RAIL_TAG_LIMIT = 12;

/**
 * The tag cloud, most-used first. The rail keeps the head of the list and one
 * toggle for the tail; every chip is the tag index's chip, opened to its feed.
 */
function TagsCard() {
  const { t } = useTranslation();
  const { data: tags = [], isPending, isError } = useQuery(tagListQuery);
  const [expanded, setExpanded] = useState(false);
  const visible = expanded ? tags : tags.slice(0, RAIL_TAG_LIMIT);

  // An empty section would draw a heading over nothing; the rail omits it.
  if (isPending || isError || tags.length === 0) return null;

  return (
    <section className="rail-card">
      <RailHeading icon={Tags} title={t("home.rail.tags")} meta={String(tags.length)} />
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
              aria-expanded={expanded}
              onClick={() => setExpanded((current) => !current)}
            >
              {t(expanded ? "home.rail.tagsLess" : "home.rail.tagsMore")}
            </button>
          </li>
        ) : null}
      </ul>
      <Link to="/tags" className="rail-card__link">
        {t("tags.all")}
        <ArrowUpRight size={12} strokeWidth={2} aria-hidden="true" />
      </Link>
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

function PeersCard() {
  const { t } = useTranslation();
  const { data: peers = [], isPending, isError } = useQuery(connectPeersQuery);
  const visible = peers.slice(0, 4);
  // The list is capped here, so a longer set reads as shown/total.
  const meta =
    peers.length > visible.length
      ? `${visible.length}/${peers.length}`
      : peers.length > 0
        ? String(peers.length)
        : undefined;

  return (
    <section className="rail-card">
      <RailHeading icon={Radio} title={t("home.rail.peers")} meta={meta} />
      {isPending || isError ? null : visible.length === 0 ? (
        <p className="rail-card__empty">{t("home.rail.peersEmpty")}</p>
      ) : (
        <ul className="rail-peers">
          {visible.map((peer) => {
            const host = domainOf(peer.url);
            const name = peer.name?.trim() || host;
            const status = t(
              PEER_STATUS_KEYS[peer.status as keyof typeof PEER_STATUS_KEYS] ??
                "admin.connect.peer.status.unknown",
            );
            return (
              <li key={peer.id}>
                <a
                  className="rail-peer"
                  href={peer.url}
                  target="_blank"
                  rel="noopener noreferrer"
                  data-status={peer.status}
                  title={status}
                >
                  <span className="rail-peer__body">
                    <span className="rail-peer__name">{name}</span>
                    {host === name ? null : <span className="rail-peer__host">{host}</span>}
                  </span>
                  <span className="rail-peer__dot" data-status={peer.status} aria-hidden="true" />
                  <span className="sr-only">{status}</span>
                </a>
              </li>
            );
          })}
        </ul>
      )}
      <Link to="/" search={{ tab: "circle" }} className="rail-card__link">
        {t("home.rail.peersOpen")}
        <ArrowUpRight size={12} strokeWidth={2} aria-hidden="true" />
      </Link>
    </section>
  );
}

/** Where this space lives and what it runs; the version rides the heading. */
function InstanceCard({ identity }: { identity: InstanceIdentity }) {
  const { t } = useTranslation();
  const host = hostOf(identity.serverUrl);
  const address = (
    <>
      <span className="rail-instance__hostName">{host}</span>
      {identity.serverUrl ? <ArrowUpRight size={12} strokeWidth={2} aria-hidden="true" /> : null}
    </>
  );

  return (
    <section className="rail-card">
      <RailHeading
        icon={Server}
        title={t("home.rail.instance")}
        meta={identity.version}
        metaTitle={identity.version}
      />
      {identity.serverUrl ? (
        <a
          className="rail-instance__host"
          href={identity.serverUrl}
          target="_blank"
          rel="noreferrer"
          title={identity.serverUrl}
        >
          {address}
        </a>
      ) : (
        <span className="rail-instance__host" title={host}>
          {address}
        </span>
      )}
      <Link to="/about" className="rail-card__link">
        {t("about.title")}
        <ArrowUpRight size={12} strokeWidth={2} aria-hidden="true" />
      </Link>
    </section>
  );
}

/**
 * Build Monday-first week columns, the current week last. Days after today
 * stay empty so every column holds seven cells and the grid keeps its width.
 */
function buildHeatmap(
  times: readonly string[],
  now: Date,
  weeks: number,
  label: (date: Date, count: number) => string,
): { columns: HeatmapColumn[]; total: number } {
  const counts = new Map<string, number>();
  for (const value of times) {
    const key = dayKey(new Date(value));
    if (key) counts.set(key, (counts.get(key) ?? 0) + 1);
  }

  const today = startOfDay(now);
  const cursor = new Date(today);
  cursor.setDate(cursor.getDate() - ((cursor.getDay() + 6) % 7));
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
        cells.push({ key, count, level: levelOf(count), label: label(cursor, count) });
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

/** A fixed five-step ramp, so a quiet day never reads as a busy one. */
function levelOf(count: number): number {
  if (count <= 0) return 0;
  if (count === 1) return 1;
  if (count <= 3) return 2;
  if (count <= 7) return 3;
  return 4;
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

function hostOf(url: string): string {
  if (!url) return typeof window === "undefined" ? "" : window.location.host;
  try {
    return new URL(url).host;
  } catch {
    return url;
  }
}
