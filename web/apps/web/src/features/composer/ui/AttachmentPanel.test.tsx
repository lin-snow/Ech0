import { fireEvent, render, screen, waitFor, within } from "@testing-library/react";
import { beforeEach, describe, expect, it, vi } from "vite-plus/test";
import { useAttachments } from "../useAttachments";
import { AttachmentPanel } from "./AttachmentPanel";
import type { MediaKind } from "../model/draft";

const { uploadMock, removeMock } = vi.hoisted(() => ({
  uploadMock: vi.fn(),
  removeMock: vi.fn(),
}));

vi.mock("@/api/client", () => ({
  api: {
    files: {
      upload: uploadMock,
      remove: removeMock,
      contentURL: (id: string) => `/api/v1/files/${id}/content`,
    },
  },
}));

vi.mock("@/features/uploads/useUploadStorage", () => ({
  useUploadStorage: () => ({ storage: { id: "local" } }),
}));

function Harness({ kind, file }: { kind: MediaKind; file: File }) {
  const drafts = useAttachments();
  return (
    <>
      <button type="button" onClick={() => drafts.add(kind, [file])}>
        add
      </button>
      <AttachmentPanel drafts={drafts} onBack={() => {}} />
    </>
  );
}

describe("AttachmentPanel preview", () => {
  beforeEach(() => {
    uploadMock.mockReset();
    removeMock.mockReset();
    removeMock.mockResolvedValue(undefined);
    uploadMock.mockImplementation(async ([file]: [File]) => [
      { id: `id-${file.name}`, name: file.name, size: file.size },
    ]);
  });

  it("shows an audio player after a mock audio upload", async () => {
    const audio = new File(["mock-audio"], "memo.mp3", { type: "audio/mpeg" });
    const { container, getByRole } = render(<Harness kind="audio" file={audio} />);

    fireEvent.click(getByRole("button", { name: "add" }));

    await waitFor(() => {
      expect(container.querySelector("audio")).not.toBeNull();
    });
    const player = container.querySelector("audio");
    expect(player?.getAttribute("src")).toBe("/api/v1/files/id-memo.mp3/content");
    expect(player?.controls).toBe(true);
    expect(container.querySelector("img")).toBeNull();
  });

  it("shows a muted video preview instead of a broken image", async () => {
    const video = new File(["mock-video"], "clip.mp4", { type: "video/mp4" });
    const { container, getByRole } = render(<Harness kind="video" file={video} />);

    fireEvent.click(getByRole("button", { name: "add" }));

    await waitFor(() => {
      expect(container.querySelector("video")).not.toBeNull();
    });
    const preview = container.querySelector("video");
    expect(preview?.getAttribute("src")).toBe("/api/v1/files/id-clip.mp4/content");
    expect(preview?.muted).toBe(true);
    expect(preview?.autoplay).toBe(true);
    expect(preview?.loop).toBe(true);
    expect(preview?.playsInline).toBe(true);
    expect(container.querySelector("img")).toBeNull();
  });

  it("asks before removing an attachment", async () => {
    const audio = new File(["mock-audio"], "memo.mp3", { type: "audio/mpeg" });
    const { container, getByRole } = render(<Harness kind="audio" file={audio} />);

    fireEvent.click(getByRole("button", { name: "add" }));
    await waitFor(() => {
      expect(container.querySelector("audio")).not.toBeNull();
    });

    fireEvent.click(screen.getByRole("button", { name: "Remove memo.mp3" }));

    const dialog = await screen.findByRole("dialog", { name: "Remove this attachment?" });
    expect(container.querySelector("audio")).not.toBeNull();
    expect(removeMock).not.toHaveBeenCalled();

    fireEvent.click(within(dialog).getByRole("button", { name: "Remove" }));

    await waitFor(() => {
      expect(container.querySelector("audio")).toBeNull();
    });
    expect(removeMock).toHaveBeenCalledWith("id-memo.mp3");
  });

  it("asks before clearing every attachment and keeps them on cancel", async () => {
    const audio = new File(["mock-audio"], "memo.mp3", { type: "audio/mpeg" });
    const { container, getByRole } = render(<Harness kind="audio" file={audio} />);

    fireEvent.click(getByRole("button", { name: "add" }));
    await waitFor(() => {
      expect(container.querySelector("audio")).not.toBeNull();
    });

    fireEvent.click(getByRole("button", { name: "Clear" }));

    const dialog = await screen.findByRole("dialog", { name: "Clear all attachments?" });
    fireEvent.click(within(dialog).getByRole("button", { name: "Cancel" }));

    await waitFor(() => {
      expect(screen.queryByRole("dialog")).toBeNull();
    });
    expect(container.querySelector("audio")).not.toBeNull();
    expect(removeMock).not.toHaveBeenCalled();

    fireEvent.click(getByRole("button", { name: "Clear" }));
    const again = await screen.findByRole("dialog", { name: "Clear all attachments?" });
    fireEvent.click(within(again).getByRole("button", { name: "Clear" }));

    await waitFor(() => {
      expect(container.querySelector("audio")).toBeNull();
    });
    expect(removeMock).toHaveBeenCalledWith("id-memo.mp3");
  });
});
