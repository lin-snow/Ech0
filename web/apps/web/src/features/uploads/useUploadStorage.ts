import { useQuery } from "@tanstack/react-query";
import type { StorageMount } from "@ech0/api-client";
import { uploadStoragesQuery } from "./api";

export interface UploadStorage {
  mounts: StorageMount[];
  /** The instance default; a server that names none falls back to local, then the first mount. */
  storage: StorageMount | null;
  loading: boolean;
  error: unknown;
}

/**
 * The storage destination for new uploads: the instance default, resolved
 * against the mounts the server accepts.
 */
export function useUploadStorage(): UploadStorage {
  const query = useQuery(uploadStoragesQuery);

  const mounts = query.data?.storages ?? [];
  const defaultId = query.data?.default ?? "";
  const storage =
    mounts.find((mount) => mount.id === defaultId) ??
    mounts.find((mount) => mount.id === "local") ??
    mounts[0] ??
    null;

  return {
    mounts,
    storage,
    loading: query.isPending,
    error: query.error,
  };
}
