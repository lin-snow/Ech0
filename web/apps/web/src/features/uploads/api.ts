import { queryOptions } from "@tanstack/react-query";
import { api } from "@/api/client";
import type { StorageMount } from "@ech0/api-client";

/**
 * The mounts the server accepts for a new upload, plus the instance default
 * the upload form names explicitly.
 */
export const uploadStoragesQuery = queryOptions({
  queryKey: ["uploads", "storages"],
  queryFn: () => api.storages.listUpload(),
  staleTime: 60_000,
});

/**
 * Prefer BlobFS for instance-bound assets, otherwise the first writable mount.
 * The server returns the list in registration order, so the fallback is stable.
 */
export function pickUploadStorage(
  mounts: readonly StorageMount[],
  preferredType = "blob",
): StorageMount | null {
  return mounts.find((mount) => mount.type === preferredType) ?? mounts[0] ?? null;
}

export function exceedsStorageLimit(mount: StorageMount, size: number): boolean {
  return mount.maxObjectSize > 0 && size > mount.maxObjectSize;
}

export const STORAGE_KIND_LABELS = {
  local: "uploads.storageLocal",
  blob: "uploads.storageBlob",
  s3: "uploads.storageS3",
  mem: "uploads.storageMem",
} as const;

export type StorageKindLabel = (typeof STORAGE_KIND_LABELS)[keyof typeof STORAGE_KIND_LABELS];

export function storageKindLabel(type: string): StorageKindLabel | "uploads.storageOther" {
  return STORAGE_KIND_LABELS[type as keyof typeof STORAGE_KIND_LABELS] ?? "uploads.storageOther";
}
