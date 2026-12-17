import type { Present, ResponseBody, Schema } from "@ech0/api-contract";
import type { ApiContext } from "../http/types";
import type { StorageMount } from "../types";

const STORAGES = "/storages" as const;
const UPLOAD_STORAGES = "/files/storages" as const;

export interface UploadStorages {
  storages: StorageMount[];
  /** The instance default mount id; empty when the server reports none. */
  default: string;
}

/** The mount list the upload form accepts, plus the instance default for it. */
export async function listUploadStorages(ctx: ApiContext): Promise<UploadStorages> {
  const response = await ctx.request<ResponseBody<typeof UPLOAD_STORAGES, "get">>({
    method: "get",
    path: UPLOAD_STORAGES,
  });
  return {
    storages: (response.storages ?? []).map(storageView),
    default: response.default ?? "",
  };
}

export async function listStorages(ctx: ApiContext): Promise<StorageMount[]> {
  const response = await ctx.request<ResponseBody<typeof STORAGES, "get">>({
    method: "get",
    path: STORAGES,
  });
  return (response.storages ?? []).map(storageView);
}

function storageView(raw: Schema<"Storage">): StorageMount {
  const storage = raw as Present<Schema<"Storage">>;
  return {
    id: storage.id,
    type: storage.type,
    label: storage.label ?? "",
    enabled: storage.enabled,
    ready: storage.ready,
    maxObjectSize: storage.maxObjectSize ?? 0,
  };
}
