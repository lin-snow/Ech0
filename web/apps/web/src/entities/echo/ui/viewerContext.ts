import { createContext, useContext } from "react";
import type { EchoAttachmentPlan } from "../model/types";

/** Opens the shared viewer on one attachment plan. */
export interface EchoViewerController {
  open(plan: EchoAttachmentPlan, imageIndex?: number): void;
}

export const EchoViewerContext = createContext<EchoViewerController | null>(null);

/** The viewer controller when one is mounted; null in isolated renders. */
export function useEchoViewer(): EchoViewerController | null {
  return useContext(EchoViewerContext);
}
