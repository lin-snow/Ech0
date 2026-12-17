import { fireEvent, render, screen, waitFor, within } from "@testing-library/react";
import { describe, expect, it } from "vite-plus/test";
import type { EchoAttachmentPlan } from "@/entities/echo";
import { EchoMedia } from "@/entities/echo/ui/EchoMedia";
import { MediaViewerProvider } from "./MediaViewerProvider";

function planWithImages(count: number): EchoAttachmentPlan {
  return {
    images: Array.from({ length: count }, (_, index) => ({
      id: `image-${index + 1}`,
      src: `https://example.test/image-${index + 1}.png`,
      alt: `Photo ${index + 1}`,
      width: 1200,
      height: 800,
      livePhoto: false,
    })),
    audio: [],
    video: [],
    documents: [],
    hasMedia: true,
  };
}

function renderPlan(plan: EchoAttachmentPlan) {
  return render(
    <MediaViewerProvider>
      <EchoMedia plan={plan} />
    </MediaViewerProvider>,
  );
}

describe("EchoMedia image viewer", () => {
  it("opens a gallery, moves between images, and closes", async () => {
    renderPlan(planWithImages(3));

    fireEvent.click(screen.getByRole("button", { name: "Open image: Photo 2" }));

    const dialog = await screen.findByRole("dialog", { name: "Image viewer" });
    expect(screen.getByText("Image 2 of 3")).toBeTruthy();
    expect(
      (screen.getByRole("button", { name: "Previous image" }) as HTMLButtonElement).disabled,
    ).toBe(false);
    expect(
      (screen.getByRole("button", { name: "Next image" }) as HTMLButtonElement).disabled,
    ).toBe(false);

    fireEvent.click(screen.getByRole("button", { name: "Next image" }));
    expect(screen.getByText("Image 3 of 3")).toBeTruthy();
    expect(
      (screen.getByRole("button", { name: "Next image" }) as HTMLButtonElement).disabled,
    ).toBe(true);

    fireEvent.keyDown(window, { key: "ArrowLeft" });
    expect(screen.getByText("Image 2 of 3")).toBeTruthy();

    // Base UI's dialog swallows bubbling keydowns; the viewer listens in capture.
    const swallow = (event: KeyboardEvent) => event.stopPropagation();
    dialog.addEventListener("keydown", swallow);
    fireEvent.keyDown(dialog, { key: "ArrowLeft" });
    expect(screen.getByText("Image 1 of 3")).toBeTruthy();
    dialog.removeEventListener("keydown", swallow);

    fireEvent.click(screen.getByRole("button", { name: "Close image" }));
    await waitFor(() => expect(screen.queryByRole("dialog")).toBeNull());
  });

  it("shows no carousel controls for a single image", async () => {
    renderPlan(planWithImages(1));

    fireEvent.click(screen.getByRole("button", { name: "Open image: Photo 1" }));

    await screen.findByRole("dialog", { name: "Image viewer" });
    expect(screen.queryByText(/Image \d+ of \d+/)).toBeNull();
    expect(screen.queryByRole("button", { name: "Previous image" })).toBeNull();
    expect(screen.queryByRole("button", { name: "Next image" })).toBeNull();
  });

  it("opens a standalone video in the viewer and closes it", async () => {
    renderPlan({
      images: [],
      audio: [],
      video: [
        {
          id: "video-1",
          src: "https://example.test/clip.mp4",
          name: "clip.mp4",
          mimeType: "video/mp4",
          durationMs: 24_000,
          width: 1920,
          height: 1080,
        },
      ],
      documents: [],
      hasMedia: true,
    });

    fireEvent.click(screen.getByRole("button", { name: "Open video in viewer" }));

    const dialog = await screen.findByRole("dialog", { name: "Video viewer" });
    const seek = within(dialog).getByRole("slider", { name: "Seek video" }) as HTMLInputElement;
    expect(seek.max).toBe("24");
    expect(within(dialog).queryByRole("button", { name: "Open video in viewer" })).toBeNull();

    fireEvent.click(within(dialog).getByRole("button", { name: "Close video" }));
    await waitFor(() => expect(screen.queryByRole("dialog")).toBeNull());
  });
});
