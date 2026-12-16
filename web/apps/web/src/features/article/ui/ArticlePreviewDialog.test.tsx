import { fireEvent, render, screen, waitFor } from "@testing-library/react";
import { describe, expect, it, vi } from "vite-plus/test";
import { MediaViewerProvider } from "@/features/mediaViewer/MediaViewerProvider";
import type { ArticleState } from "../model";
import { ArticlePreviewDialog } from "./ArticlePreviewDialog";

vi.mock("@/api/client", () => ({
  api: {
    files: {
      contentURL: (id: string, version?: string) =>
        version ? `/files/${id}/content?v=${version}` : `/files/${id}/content`,
    },
  },
}));

function previewState(): ArticleState {
  return {
    title: "Notes",
    content: "Intro\n\n![First](ech0://file/inline-1)\n\n![Second](ech0://file/inline-2)",
    visibility: "public",
    tags: [],
    attachments: [
      {
        fileId: "cover-1",
        position: 0,
        isCover: true,
        isImage: true,
        url: "/files/cover-1/content",
        name: "cover.png",
      },
      {
        fileId: "inline-1",
        position: 1,
        isCover: false,
        isImage: true,
        url: "/files/inline-1/content",
        name: "first.png",
      },
      {
        fileId: "inline-2",
        position: 2,
        isCover: false,
        isImage: true,
        url: "/files/inline-2/content",
        name: "second.png",
      },
    ],
  };
}

describe("ArticlePreviewDialog images", () => {
  it("opens Markdown images as a gallery and the cover as a single image", async () => {
    render(
      <MediaViewerProvider>
        <ArticlePreviewDialog
          open
          onOpenChange={() => {}}
          state={previewState()}
          author={{ name: "Ada", username: "ada" }}
        />
      </MediaViewerProvider>,
    );

    fireEvent.click(await screen.findByRole("button", { name: "Open image: Second" }));

    const viewer = await screen.findByRole("dialog", { name: "Image viewer" });
    expect(screen.getByText("Image 2 of 2")).toBeTruthy();
    expect(viewer.querySelector('[data-active="true"] img')?.getAttribute("alt")).toBe("Second");

    fireEvent.click(screen.getByRole("button", { name: "Previous image" }));
    expect(screen.getByText("Image 1 of 2")).toBeTruthy();

    fireEvent.click(screen.getByRole("button", { name: "Close image" }));
    await waitFor(() => expect(screen.queryByRole("dialog", { name: "Image viewer" })).toBeNull());

    fireEvent.click(screen.getByRole("button", { name: "Open image" }));

    const coverViewer = await screen.findByRole("dialog", { name: "Image viewer" });
    expect(screen.queryByText(/Image \d+ of \d+/)).toBeNull();
    expect(coverViewer.querySelector("img")?.getAttribute("src")).toBe("/files/cover-1/content");
  });
});
