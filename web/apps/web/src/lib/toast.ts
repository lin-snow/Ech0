import { Toast } from "@base-ui/react/toast";
import type { ReactNode } from "react";

/**
 * One global manager so mutations, guards, and plain functions share the same
 * renderer. The provider imports this instance; callers only need `toast`.
 */
export const toastManager = Toast.createToastManager();

export const toast = {
  success(title: ReactNode, description?: ReactNode): void {
    toastManager.add({ type: "success", title, description });
  },
  error(title: ReactNode, description?: ReactNode): void {
    toastManager.add({ type: "error", title, description, priority: "high" });
  },
  info(title: ReactNode, description?: ReactNode): void {
    toastManager.add({ type: "info", title, description });
  },
};
