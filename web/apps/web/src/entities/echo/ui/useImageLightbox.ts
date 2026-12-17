import { useCallback } from "react";
import type { EchoAttachmentPlan } from "../model/types";
import { useEchoViewer } from "./viewerContext";

/** An image the lightbox can show without an attachment record. */
export interface LightboxImage {
  src: string;
  alt?: string;
  width?: number;
  height?: number;
}

/** Opens the app-wide image viewer for rendered images, such as Markdown content. */
export function useImageLightbox(): (images: readonly LightboxImage[], index?: number) => void {
  const viewer = useEchoViewer();

  return useCallback(
    (images: readonly LightboxImage[], index = 0) => {
      if (!viewer || images.length === 0) return;

      const plan: EchoAttachmentPlan = {
        images: images.map((image, position) => ({
          id: `lightbox-${position}`,
          src: image.src,
          alt: image.alt ?? "",
          width: image.width,
          height: image.height,
          livePhoto: false,
        })),
        audio: [],
        video: [],
        documents: [],
        hasMedia: true,
      };

      viewer.open(plan, index);
    },
    [viewer],
  );
}
