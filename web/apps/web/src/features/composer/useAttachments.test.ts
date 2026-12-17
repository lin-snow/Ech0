import { act, renderHook, waitFor } from "@testing-library/react";
import { beforeEach, describe, expect, it, vi } from "vite-plus/test";
import { useAttachments } from "./useAttachments";

const { uploadMock, removeMock } = vi.hoisted(() => ({
  uploadMock: vi.fn(),
  removeMock: vi.fn(),
}));

vi.mock("@/api/client", () => ({
  api: {
    files: {
      upload: uploadMock,
      remove: removeMock,
    },
  },
}));

vi.mock("@/features/uploads/useUploadStorage", () => ({
  useUploadStorage: () => ({ storage: { id: "local" } }),
}));

function image(name: string): File {
  return new File(["image"], name, { type: "image/jpeg" });
}

describe("useAttachments", () => {
  beforeEach(() => {
    uploadMock.mockReset();
    removeMock.mockReset();
    uploadMock.mockImplementation(async ([file]: [File]) => [
      { id: `id-${file.name}`, name: file.name, size: file.size },
    ]);
  });

  it("uploads every image from a multi-select as its own attachment", async () => {
    const { result } = renderHook(() => useAttachments());

    act(() => {
      result.current.add("image", [image("one.jpg"), image("two.jpg"), image("three.jpg")]);
    });

    expect(result.current.attachments).toHaveLength(3);
    await waitFor(() => {
      expect(result.current.attachments.every((row) => row.status === "ready")).toBe(true);
    });
    expect(uploadMock).toHaveBeenCalledTimes(3);
    expect(result.current.attachments.map((row) => row.parts[0]?.fileId)).toEqual([
      "id-one.jpg",
      "id-two.jpg",
      "id-three.jpg",
    ]);
  });
});
