import { Dialog as BaseDialog } from "@base-ui/react/dialog";
import type { ComponentProps } from "react";
import { mergeClassName } from "../lib/class-name";
import { cn } from "../lib/cn";

/** Behaviour-only parts: compose them freely. They carry no visual contract. */
export const Dialog = BaseDialog.Root;
export const DialogTrigger = BaseDialog.Trigger;
export const DialogPortal = BaseDialog.Portal;
export const DialogViewport = BaseDialog.Viewport;
export const DialogClose = BaseDialog.Close;

const backdropClassName = cn(
  "fixed inset-0 z-40 min-h-dvh bg-overlay",
  "transition-opacity motion-reduce:transition-none",
  "data-[starting-style]:opacity-0 data-[ending-style]:opacity-0",
);

export interface DialogBackdropProps extends ComponentProps<typeof BaseDialog.Backdrop> {}

export function DialogBackdrop({ className, ...props }: DialogBackdropProps) {
  return (
    <BaseDialog.Backdrop className={mergeClassName(backdropClassName, className)} {...props} />
  );
}

const popupClassName = cn(
  "fixed top-1/2 left-1/2 z-50 flex max-h-dvh w-11/12 max-w-[32rem] -translate-x-1/2 -translate-y-1/2 flex-col gap-md overflow-y-auto",
  "rounded-panel border border-line bg-surface p-lg text-ink shadow-popover",
  "transition motion-reduce:transition-none",
  "data-[starting-style]:scale-95 data-[starting-style]:opacity-0",
  "data-[ending-style]:scale-95 data-[ending-style]:opacity-0",
);

export interface DialogPopupProps extends ComponentProps<typeof BaseDialog.Popup> {}

export function DialogPopup({ className, ...props }: DialogPopupProps) {
  return <BaseDialog.Popup className={mergeClassName(popupClassName, className)} {...props} />;
}

const titleClassName = "font-sans text-base font-semibold tracking-title text-ink";

export interface DialogTitleProps extends ComponentProps<typeof BaseDialog.Title> {}

export function DialogTitle({ className, ...props }: DialogTitleProps) {
  return <BaseDialog.Title className={mergeClassName(titleClassName, className)} {...props} />;
}

const descriptionClassName = "text-sm leading-relaxed text-muted";

export interface DialogDescriptionProps extends ComponentProps<typeof BaseDialog.Description> {}

export function DialogDescription({ className, ...props }: DialogDescriptionProps) {
  return (
    <BaseDialog.Description
      className={mergeClassName(descriptionClassName, className)}
      {...props}
    />
  );
}

export interface DialogContentProps extends ComponentProps<typeof BaseDialog.Popup> {}

/**
 * The common modal composition: portal, backdrop, centred surface.
 * Advanced layouts can assemble Portal/Backdrop/Viewport/Popup directly.
 */
export function DialogContent({ className, children, ...props }: DialogContentProps) {
  return (
    <BaseDialog.Portal>
      <DialogBackdrop />
      <DialogPopup className={className} {...props}>
        {children}
      </DialogPopup>
    </BaseDialog.Portal>
  );
}
