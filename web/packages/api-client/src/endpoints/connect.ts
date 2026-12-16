import type { Complete, RequestBody, Schema, SuccessBody } from "@ech0/api-contract";
import type { ApiContext } from "../http/types";
import type {
  ConnectFeedItem,
  ConnectPeer,
  ConnectPeerError,
  ConnectPeerRef,
  ConnectProfile,
} from "../types";
import { echoView } from "./echoes";
import type { PageResult } from "./echoes";

export type { ConnectFeedItem, ConnectPeer, ConnectPeerError, ConnectProfile };

const PROFILE = "/api/v1/connect/profile" as const;
const PEERS = "/api/v1/connect/peers" as const;
const PEER = "/api/v1/connect/peers/{id}" as const;
const PROBE = "/api/v1/connect/peers/{id}:probe" as const;
const FEED = "/api/v1/connect/feed" as const;

export interface ConnectFeedPage extends PageResult<ConnectFeedItem> {
  partial: boolean;
  errors: ConnectPeerError[];
}

export async function getConnectProfile(ctx: ApiContext): Promise<ConnectProfile> {
  return ctx.request<Complete<SuccessBody<typeof PROFILE, "get">>>({
    method: "get",
    path: PROFILE,
  });
}

export async function listConnectPeers(ctx: ApiContext): Promise<ConnectPeer[]> {
  const response = await ctx.request<Complete<SuccessBody<typeof PEERS, "get">>>({
    method: "get",
    path: PEERS,
  });
  return response.peers;
}

export async function addConnectPeer(ctx: ApiContext, url: string): Promise<ConnectPeer> {
  const body = { url } satisfies RequestBody<typeof PEERS, "post">;
  return ctx.request<Complete<SuccessBody<typeof PEERS, "post">>>({
    method: "post",
    path: PEERS,
    body,
  });
}

export function deleteConnectPeer(ctx: ApiContext, id: string): Promise<void> {
  return ctx.request<void>({
    method: "delete",
    path: PEER.replace("{id}", encodeURIComponent(id)),
  });
}

export function probeConnectPeer(ctx: ApiContext, id: string): Promise<ConnectPeer> {
  return ctx.request<Complete<SuccessBody<typeof PROBE, "post">>>({
    method: "post",
    path: PROBE.replace("{id}", encodeURIComponent(id)),
  });
}

export async function listConnectFeed(
  ctx: ApiContext,
  page: { pageSize?: number; pageToken?: string } = {},
): Promise<ConnectFeedPage> {
  const response = await ctx.request<Complete<SuccessBody<typeof FEED, "get">>>({
    method: "get",
    path: FEED,
    query: { pageSize: page.pageSize, pageToken: page.pageToken },
  });
  return {
    items: response.items.map(connectFeedItemView),
    nextPageToken: response.nextPageToken,
    partial: response.partial,
    errors: response.errors,
  };
}

function connectFeedItemView(raw: Schema<"ConnectFeedItem">): ConnectFeedItem {
  return {
    origin: raw.origin as ConnectPeerRef,
    echo: echoView(raw.echo as Schema<"Echo">),
    remoteUrl: raw.remoteUrl ?? "",
  };
}
