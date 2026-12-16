import { ToastProvider as BaseToastProvider } from "@ech0/ui/toast";
import { QueryClientProvider } from "@tanstack/react-query";
import type { ReactNode } from "react";
import { useTranslation } from "react-i18next";
import { MediaViewerProvider } from "@/features/mediaViewer/MediaViewerProvider";
import { StepUpProvider } from "@/features/stepUp/StepUpProvider";
import { toastManager } from "@/lib/toast";
import { AppErrorBoundary } from "./ErrorBoundary";
import { queryClient } from "./query";
import { ThemeProvider } from "./ThemeProvider";

/** The whole provider stack, in the order a failure should be caught. */
export function AppProviders({ children }: { children: ReactNode }) {
  return (
    <AppErrorBoundary>
      <ThemeProvider>
        <QueryClientProvider client={queryClient}>
          <AppToast>
            <StepUpProvider>
              <MediaViewerProvider>{children}</MediaViewerProvider>
            </StepUpProvider>
          </AppToast>
        </QueryClientProvider>
      </ThemeProvider>
    </AppErrorBoundary>
  );
}

/** The toast chrome from the kit, wired to the app's shared manager. */
function AppToast({ children }: { children: ReactNode }) {
  const { t } = useTranslation();
  return (
    <BaseToastProvider toastManager={toastManager} closeLabel={t("common.close")}>
      {children}
    </BaseToastProvider>
  );
}
