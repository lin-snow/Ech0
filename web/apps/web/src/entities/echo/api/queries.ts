import { infiniteQueryOptions, queryOptions } from "@tanstack/react-query";
import type { EchoLikePage, EchoQuery } from "@ech0/api-client";
import { api } from "@/api/client";
import type { EchoView } from "../model/types";
import { echoKeys, normalizeAuthorUsername, type EchoListFilters } from "./keys";
import { presentEcho } from "./present";

const PAGE_SIZE = 20;

export interface EchoPageView {
  items: EchoView[];
  nextPageToken: string;
}

function toWireQuery(filters: EchoListFilters): EchoQuery {
  return {
    search: filters.search,
    tagIds: filters.tagIds,
    visibility: filters.visibility,
    mine: filters.mine,
    authorUsername: normalizeAuthorUsername(filters.authorUsername) || undefined,
    kind: filters.kind,
    status: filters.status,
  };
}

/**
 * One cursor stream per filter set. The cache stores presentation Echoes, so
 * every surface receives the same resolved shape.
 */
export function echoListQuery(filters: EchoListFilters = {}) {
  const wire = toWireQuery(filters);

  return infiniteQueryOptions({
    queryKey: echoKeys.list(filters),
    queryFn: async ({ pageParam }): Promise<EchoPageView> => {
      const page = await api.echoes.list({
        ...wire,
        pageSize: PAGE_SIZE,
        pageToken: pageParam || undefined,
      });
      return {
        items: page.items.map((echo) => presentEcho(echo)),
        nextPageToken: page.nextPageToken,
      };
    },
    initialPageParam: "",
    getNextPageParam: (last: EchoPageView) => last.nextPageToken || undefined,
  });
}

export function echoDetailQuery(id: string) {
  return queryOptions({
    queryKey: echoKeys.detail(id),
    queryFn: async (): Promise<EchoView> => presentEcho(await api.echoes.get(id)),
  });
}

/**
 * The raw Echo behind the editor. Attachments, tag ids, layout, extension, and
 * version are only on the wire model; the view is derived from it.
 */
export function echoEditorQuery(id: string) {
  return queryOptions({
    queryKey: echoKeys.editor(id),
    queryFn: () => api.echoes.get(id),
    // The dialog mounts a stateful composer from this snapshot. Never hand it
    // a cached copy from an earlier open.
    gcTime: 0,
  });
}

/** One page of member likes plus the constant Visitor remainder. */
export function echoLikesQuery(id: string) {
  return infiniteQueryOptions({
    queryKey: echoKeys.likes(id),
    queryFn: ({ pageParam }): Promise<EchoLikePage> =>
      api.echoes.listLikes(id, {
        pageSize: 30,
        pageToken: pageParam || undefined,
      }),
    initialPageParam: "",
    getNextPageParam: (last: EchoLikePage) => last.nextPageToken || undefined,
  });
}

/**
 * The instance-wide reaction catalog is compile-time data on the server, so it
 * is fetched once and never revalidated.
 */
export const reactionCatalogQuery = queryOptions({
  queryKey: echoKeys.reactionCatalog(),
  queryFn: () => api.echoes.reactionCatalog(),
  staleTime: Infinity,
});

/** The default public timeline; declared once so its options stay stable. */
export const timelineQuery = echoListQuery();

/**
 * Weeks of history the home heatmap renders, and therefore the window this
 * query reads. The grid must span exactly this range or old cells read as
 * quiet days.
 */
export const ACTIVITY_WEEKS = 11;

/** The wire caps a page at 100; a busy Space can hold more in the window. */
const ACTIVITY_PAGE_SIZE = 100;
const ACTIVITY_MAX_PAGES = 5;

/** Sunday of the oldest week in the window, so the server range matches the grid. */
function activityWindowStart(now: Date): Date {
  const start = new Date(now);
  start.setHours(0, 0, 0, 0);
  start.setDate(start.getDate() - start.getDay() - (ACTIVITY_WEEKS - 1) * 7);
  return start;
}

/**
 * The newest create times inside the heatmap window. The list filters by
 * publish date while cells count create dates, so a long-held draft may fall
 * outside a cell; that drift is bounded by the window and accepted here.
 */
export const activityQuery = queryOptions({
  queryKey: echoKeys.activity(),
  queryFn: async () => {
    const to = new Date();
    const from = activityWindowStart(to);
    const times: string[] = [];
    let pageToken = "";

    // Follow the cursor so an active Space does not silently lose its tail.
    for (let page = 0; page < ACTIVITY_MAX_PAGES; page += 1) {
      const result = await api.echoes.list({
        pageSize: ACTIVITY_PAGE_SIZE,
        dateFrom: from,
        dateTo: to,
        pageToken: pageToken || undefined,
      });
      for (const echo of result.items) times.push(echo.createTime);
      pageToken = result.nextPageToken;
      if (!pageToken) break;
    }

    return times;
  },
  staleTime: 60_000,
});

export interface ConnectFeedEntry {
  /** Unique per origin: two peers may use the same Echo id. */
  key: string;
  view: EchoView;
  origin: { id: string; name: string; url: string; logoUrl: string };
  remoteUrl: string;
}

export interface ConnectFeedPageView {
  items: ConnectFeedEntry[];
  nextPageToken: string;
  partial: boolean;
  errors: { peerId: string; url: string; message: string }[];
}

const CONNECT_PAGE_SIZE = 24;

/** Shared by the Circle feed and the centre bar's refresh control. */
export const connectFeedKey = ["connect", "feed"] as const;

/**
 * The merged peer stream. Each Echo is presented against its own origin, so
 * attachment ids resolve on the instance that owns them.
 */
export const connectFeedQuery = infiniteQueryOptions({
  queryKey: connectFeedKey,
  queryFn: async ({ pageParam }): Promise<ConnectFeedPageView> => {
    const page = await api.connect.feed({
      pageSize: CONNECT_PAGE_SIZE,
      pageToken: pageParam || undefined,
    });

    return {
      items: page.items.map((item) => ({
        key: `${item.origin.id}:${item.echo.id}`,
        view: presentEcho(item.echo, { origin: item.origin.url }),
        origin: {
          id: item.origin.id ?? "",
          name: item.origin.name ?? "",
          url: item.origin.url ?? "",
          logoUrl: item.origin.logoUrl ?? "",
        },
        remoteUrl: item.remoteUrl,
      })),
      nextPageToken: page.nextPageToken,
      partial: page.partial,
      errors: page.errors.map((error) => ({
        peerId: error.peerId ?? "",
        url: error.url ?? "",
        message: error.message ?? "",
      })),
    };
  },
  initialPageParam: "",
  getNextPageParam: (last: ConnectFeedPageView) => last.nextPageToken || undefined,
  staleTime: 60_000,
});
