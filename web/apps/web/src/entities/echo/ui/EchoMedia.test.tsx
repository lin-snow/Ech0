import { render } from "@testing-library/react";
import { describe, expect, it } from "vite-plus/test";
import type { EchoAttachmentPlan } from "../model/types";
import { EchoMedia } from "./EchoMedia";

const pairedVideo = {
  id: "video-1",
  src: "https://example.test/IMG_4074.MOV",
  name: "IMG_4074.MOV",
  mimeType: "video/quicktime",
  motionGroupId: "group-1",
};

function planWith(overrides: Partial<EchoAttachmentPlan>): EchoAttachmentPlan {
  return {
    images: [],
    audio: [],
    video: [],
    documents: [],
    hasMedia: true,
    ...overrides,
  };
}

describe("EchoMedia Live Photo pairing", () => {
  it("renders a paired still as a Live Photo and hides its movie half", () => {
    const { container, getByRole } = render(
      <EchoMedia
        plan={planWith({
          images: [
            {
              id: "still-1",
              src: "https://example.test/IMG_4074.HEIC",
              alt: "IMG_4074.HEIC",
              livePhoto: true,
              livePhotoGroupId: "group-1",
              videoSrc: pairedVideo.src,
            },
          ],
          video: [pairedVideo],
        })}
      />,
    );

    expect(getByRole("button", { name: "Open image: IMG_4074.HEIC" })).toBeTruthy();
    expect(container.querySelector("video[controls]")).toBeNull();
    expect(container.querySelector(".echo-live-photo video")?.getAttribute("src")).toBe(
      pairedVideo.src,
    );
  });

  it("renders an orphan paired movie in the custom video player", () => {
    const { container, getByRole, getByLabelText } = render(
      <EchoMedia
        plan={planWith({
          video: [{ ...pairedVideo, durationMs: 24_000, width: 1920, height: 1080 }],
        })}
      />,
    );

    const video = container.querySelector("video");
    expect(video?.getAttribute("src")).toBe(pairedVideo.src);
    expect(video?.hasAttribute("controls")).toBe(false);
    expect(getByLabelText(pairedVideo.name)).toBeTruthy();
    expect(getByRole("button", { name: "Play video" })).toBeTruthy();
    expect(getByRole("button", { name: "Mute video" })).toBeTruthy();
    expect(getByRole("slider", { name: "Seek video" })).toBeTruthy();
    expect(container.querySelector("figcaption")).toBeNull();
  });
});
