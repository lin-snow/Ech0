import type { ReactNode } from "react";
import { EchoViewerContext } from "./viewerContext";
import type { EchoViewerController } from "./viewerContext";

export interface EchoViewerProviderProps {
  controller: EchoViewerController;
  children: ReactNode;
}

/** Supplies the app-level viewer without Echo media importing the feature. */
export function EchoViewerProvider({ controller, children }: EchoViewerProviderProps) {
  return <EchoViewerContext.Provider value={controller}>{children}</EchoViewerContext.Provider>;
}
