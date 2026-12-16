import { Toast } from "@base-ui/react/toast";
import type { ToastManager } from "@base-ui/react/toast";
import type { ReactNode } from "react";
import { cn } from "../lib/cn";

export type { ToastManager };

export interface ToastProviderProps {
  /** The manager the app's `toast` helpers add to. */
  toastManager: ToastManager;
  /** Accessible label for the dismiss control. */
  closeLabel: string;
  children: ReactNode;
}

/**
 * The single toast renderer. The app owns the manager so plain functions and
 * mutations can enqueue without React; the component owns the chrome.
 */
export function ToastProvider({ toastManager, closeLabel, children }: ToastProviderProps) {
  return (
    <Toast.Provider toastManager={toastManager}>
      {children}
      <Toast.Portal>
        <Toast.Viewport className="fixed inset-x-4 bottom-4 z-50 sm:inset-x-auto sm:right-6 sm:bottom-6 sm:w-[24rem]">
          <ToastList closeLabel={closeLabel} />
        </Toast.Viewport>
      </Toast.Portal>
    </Toast.Provider>
  );
}

/**
 * Stacked cards: only the frontmost toast is opaque; the rest peek out by
 * `--peek` and shrink by `--scale`. Hovering the viewport expands the stack
 * into a column. Every offset is a CSS variable Base UI keeps current, so the
 * whole list is one transform transition — no JavaScript animation.
 */
const toastRootClassName = cn(
  "absolute inset-x-0 bottom-0 h-(--height) origin-bottom select-none",
  "z-[calc(1000-var(--toast-index))]",
  "[--gap:var(--spacing-md)] [--peek:var(--spacing-md)]",
  "[--scale:calc(max(0,1_-_(var(--toast-index)*0.1)))]",
  "[--shrink:calc(1_-_var(--scale))]",
  "[--height:var(--toast-frontmost-height,var(--toast-height))]",
  "[--offset-y:calc(var(--toast-offset-y)*-1_-_(var(--toast-index)*var(--gap))_+_var(--toast-swipe-movement-y))]",
  "rounded-panel border border-line bg-surface p-lg text-sm text-ink shadow-popover",
  "data-[type=error]:border-danger/50",
  "transition-[transform,opacity,height] duration-500 ease-[cubic-bezier(0.22,1,0.36,1)] motion-reduce:transition-none",
  "[transform:translateX(var(--toast-swipe-movement-x))_translateY(calc(var(--toast-swipe-movement-y)_-_var(--toast-index)*var(--peek)_-_var(--shrink)*var(--height)))_scale(var(--scale))]",
  "data-expanded:h-(--toast-height)",
  "data-expanded:[transform:translateX(var(--toast-swipe-movement-x))_translateY(var(--offset-y))]",
  "data-[starting-style]:[transform:translateY(150%)]",
  "data-[ending-style]:opacity-0",
  "data-[ending-style]:[transform:translateY(150%)]",
  "data-[ending-style]:data-[swipe-direction=up]:[transform:translateY(calc(var(--toast-swipe-movement-y)_-_150%))]",
  "data-[ending-style]:data-[swipe-direction=left]:[transform:translateX(calc(var(--toast-swipe-movement-x)_-_150%))_translateY(var(--offset-y))]",
  "data-[ending-style]:data-[swipe-direction=right]:[transform:translateX(calc(var(--toast-swipe-movement-x)_+_150%))_translateY(var(--offset-y))]",
  "data-[ending-style]:data-[swipe-direction=down]:[transform:translateY(calc(var(--toast-swipe-movement-y)_+_150%))]",
  "data-[limited]:opacity-0",
  // Bridges the gap between stacked cards so moving between them keeps the
  // viewport hovered and the stack expanded.
  "after:absolute after:top-full after:left-0 after:h-[calc(var(--gap)+1px)] after:w-full after:content-['']",
  "focus-visible:outline-2 focus-visible:-outline-offset-1 focus-visible:outline-focus",
);

const toastContentClassName = cn(
  "flex items-start gap-sm",
  "transition-opacity duration-[250ms] ease-[cubic-bezier(0.22,1,0.36,1)] motion-reduce:transition-none",
  "data-[behind]:opacity-0 data-[expanded]:opacity-100",
);

function ToastList({ closeLabel }: { closeLabel: string }) {
  const { toasts } = Toast.useToastManager();

  return toasts.map((item) => (
    <Toast.Root key={item.id} toast={item} className={toastRootClassName}>
      <Toast.Content className={toastContentClassName}>
        <div className="min-w-0 flex-1">
          <Toast.Title className="font-medium" />
          <Toast.Description className="mt-2xs text-xs text-muted" />
        </div>
        <Toast.Close
          aria-label={closeLabel}
          className="rounded-control p-xs text-muted hover:bg-hover hover:text-ink"
        >
          ×
        </Toast.Close>
      </Toast.Content>
    </Toast.Root>
  ));
}
