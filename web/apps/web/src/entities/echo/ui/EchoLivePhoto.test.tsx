import { act, cleanup, fireEvent, render, screen, waitFor } from "@testing-library/react";
import { afterEach, describe, expect, it, vi } from "vite-plus/test";
import type { EchoImage } from "../model/types";
import { EchoLivePhoto } from "./EchoLivePhoto";

const image: EchoImage = {
  id: "still",
  src: "/files/still/content",
  alt: "Duck",
  width: 1200,
  height: 800,
  livePhoto: true,
  livePhotoGroupId: "g1",
  videoSrc: "/files/clip/content",
};

const cleanupMedia: Array<() => void> = [];

afterEach(() => {
  cleanup();
  for (const restore of cleanupMedia.splice(0)) restore();
  vi.restoreAllMocks();
});

function mockMedia(playImpl: () => Promise<void> = () => Promise.resolve()) {
  const play = vi.fn(playImpl);
  const pause = vi.fn();
  const originalPlay = Object.getOwnPropertyDescriptor(HTMLMediaElement.prototype, "play");
  const originalPause = Object.getOwnPropertyDescriptor(HTMLMediaElement.prototype, "pause");
  Object.defineProperty(HTMLMediaElement.prototype, "play", {
    configurable: true,
    writable: true,
    value: play,
  });
  Object.defineProperty(HTMLMediaElement.prototype, "pause", {
    configurable: true,
    writable: true,
    value: pause,
  });
  cleanupMedia.push(() => {
    if (originalPlay) Object.defineProperty(HTMLMediaElement.prototype, "play", originalPlay);
    else Reflect.deleteProperty(HTMLMediaElement.prototype, "play");
    if (originalPause) Object.defineProperty(HTMLMediaElement.prototype, "pause", originalPause);
    else Reflect.deleteProperty(HTMLMediaElement.prototype, "pause");
  });
  return { play, pause };
}

function mockMatchMedia(matches: (query: string) => boolean) {
  const original = window.matchMedia;
  window.matchMedia = ((query: string) => ({
    matches: matches(query),
    media: query,
    onchange: null,
    addListener: () => {},
    removeListener: () => {},
    addEventListener: () => {},
    removeEventListener: () => {},
    dispatchEvent: () => false,
  })) as typeof window.matchMedia;
  cleanupMedia.push(() => {
    window.matchMedia = original;
  });
}

describe("EchoLivePhoto", () => {
  it("plays with sound from the badge and stops back to the still", async () => {
    const { play, pause } = mockMedia();
    const { container } = render(
      <EchoLivePhoto image={image} videoSrc={image.videoSrc!} variant="single" />,
    );
    const video = container.querySelector("video")!;
    const badge = screen.getByRole("button", { name: "Play live photo" });

    expect(video.preload).toBe("none");
    expect(video.muted).toBe(true);
    expect(badge.getAttribute("aria-pressed")).toBe("false");

    fireEvent.click(badge);
    await waitFor(() => expect(badge.getAttribute("aria-pressed")).toBe("true"));
    expect(play).toHaveBeenCalledTimes(1);
    expect(video.muted).toBe(false);

    fireEvent.click(badge);
    await waitFor(() => expect(badge.getAttribute("aria-pressed")).toBe("false"));
    expect(pause).toHaveBeenCalled();
    expect(video.muted).toBe(true);
  });

  it("previews muted on fine-pointer hover and stops on leave", async () => {
    mockMatchMedia((query) => query.includes("hover"));
    const { play, pause } = mockMedia();
    const { container } = render(
      <EchoLivePhoto image={image} videoSrc={image.videoSrc!} variant="strip" />,
    );
    const frame = container.querySelector(".echo-live-photo-frame")!;
    const video = container.querySelector("video")!;

    fireEvent.pointerEnter(frame, { pointerType: "mouse" });
    await waitFor(() => expect(play).toHaveBeenCalledTimes(1));
    expect(video.muted).toBe(true);

    fireEvent.pointerLeave(frame, { pointerType: "mouse" });
    expect(pause).toHaveBeenCalled();
    expect(video.muted).toBe(true);
  });

  it("plays with sound on touch hold and suppresses the release click", async () => {
    vi.useFakeTimers();
    try {
      const { play, pause } = mockMedia();
      const onOpen = vi.fn();
      render(
        <EchoLivePhoto
          image={image}
          videoSrc={image.videoSrc!}
          variant="single"
          onOpen={onOpen}
        />,
      );
      const trigger = screen.getByRole("button", { name: "Open image: Duck" });
      const video = document.querySelector("video")!;

      fireEvent.pointerDown(trigger, {
        pointerType: "touch",
        pointerId: 1,
        isPrimary: true,
        clientX: 10,
        clientY: 10,
      });
      expect(play).not.toHaveBeenCalled();

      await act(async () => {
        await vi.advanceTimersByTimeAsync(300);
      });
      expect(play).toHaveBeenCalledTimes(1);
      expect(video.muted).toBe(false);

      fireEvent.pointerUp(trigger, {
        pointerType: "touch",
        pointerId: 1,
        isPrimary: true,
        clientX: 10,
        clientY: 10,
      });
      expect(pause).toHaveBeenCalled();
      expect(video.muted).toBe(true);

      fireEvent.click(trigger);
      expect(onOpen).not.toHaveBeenCalled();

      fireEvent.click(trigger);
      expect(onOpen).toHaveBeenCalledTimes(1);
    } finally {
      vi.useRealTimers();
    }
  });

  it("falls back to muted playback when sound is blocked", async () => {
    const { play } = mockMedia(() => Promise.reject(new DOMException("blocked", "NotAllowedError")));
    render(<EchoLivePhoto image={image} videoSrc={image.videoSrc!} variant="single" />);
    const video = document.querySelector("video")!;

    fireEvent.click(screen.getByRole("button", { name: "Play live photo" }));
    await waitFor(() => expect(play).toHaveBeenCalledTimes(2));
    expect(video.muted).toBe(true);
  });
});
