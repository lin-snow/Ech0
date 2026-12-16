import type { ResponseBody } from "@ech0/api-contract";
import type { ApiContext } from "../http/types";
import type { ProxyPolicy } from "../types";

const POLICY = "/api/v1/proxy-policy" as const;

export async function getProxyPolicy(ctx: ApiContext): Promise<ProxyPolicy> {
  return (await ctx.request<ResponseBody<typeof POLICY, "get">>({
    method: "get",
    path: POLICY,
  })) as ProxyPolicy;
}
