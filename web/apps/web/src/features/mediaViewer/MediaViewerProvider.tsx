import { useCallback, useMemo, useRef, useState } from "react";
import type { ReactNode } from "react";
import { EchoViewerProvider } from "@/entities/echo";
import type { EchoAttachmentPlan, EchoViewerController } from "@/entities/echo";
import { stopAllLivePhotos } from "@/lib/mediaFocus";
import { MediaViewer } from "./MediaViewer";
import type { ViewerSession } from "./MediaViewer";

/** Owns the single app-level media viewer session. */
export function MediaViewerProvider({ children }: { children: ReactNode }) {
  const [session, setSession] = useState<ViewerSession | null>(null);
  const [open, setOpen] = useState(false);
  const nextKey = useRef(0);

  const controller = useMemo<EchoViewerController>(
    () => ({
      open(plan: EchoAttachmentPlan, imageIndex = 0) {
        if (plan.images.length === 0) return;
        stopAllLivePhotos();
        const raw = Number.isFinite(imageIndex) ? Math.trunc(imageIndex) : 0;
        const index = Math.min(Math.max(raw, 0), plan.images.length - 1);
        nextKey.current += 1;
        setSession({ key: nextKey.current, kind: "gallery", plan, index });
        setOpen(true);
      },
      openVideo(file, playback) {
        stopAllLivePhotos();
        nextKey.current += 1;
        setSession({ key: nextKey.current, kind: "video", file, playback });
        setOpen(true);
      },
    }),
    [],
  );

  const handleOpenChange = useCallback((next: boolean) => {
    setOpen(next);
  }, []);

  const handleOpenChangeComplete = useCallback((next: boolean) => {
    if (!next) setSession(null);
  }, []);

  return (
    <EchoViewerProvider controller={controller}>
      {children}
      <MediaViewer
        open={open}
        session={session}
        onOpenChange={handleOpenChange}
        onOpenChangeComplete={handleOpenChangeComplete}
      />
    </EchoViewerProvider>
  );
}
