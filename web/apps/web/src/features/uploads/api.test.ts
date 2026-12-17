import { describe, expect, it } from "vite-plus/test";
import type { StorageMount } from "@ech0/api-client";
import { exceedsStorageLimit, pickUploadStorage, storageKindLabel } from "./api";

function mount(id: string, type: string, maxObjectSize = 0): StorageMount {
  return { id, type, label: "", enabled: true, ready: true, maxObjectSize };
}

describe("upload storage", () => {
  it("prefers the named type and falls back to the first mount", () => {
    const mounts = [mount("local", "local"), mount("blob", "blob"), mount("s3", "s3")];
    expect(pickUploadStorage(mounts, "blob")?.id).toBe("blob");
    expect(pickUploadStorage(mounts, "local")?.id).toBe("local");
    expect(pickUploadStorage(mounts, "missing")?.id).toBe("local");
    expect(pickUploadStorage([], "blob")).toBeNull();
  });

  it("treats a zero max object size as unlimited", () => {
    expect(exceedsStorageLimit(mount("local", "local"), 1_000_000)).toBe(false);
    expect(exceedsStorageLimit(mount("blob", "blob", 10), 11)).toBe(true);
    expect(exceedsStorageLimit(mount("blob", "blob", 10), 10)).toBe(false);
  });

  it("labels known kinds and degrades unknown ones", () => {
    expect(storageKindLabel("blob")).toBe("uploads.storageBlob");
    expect(storageKindLabel("other")).toBe("uploads.storageOther");
  });
});
