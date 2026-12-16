import { Popover as BasePopover } from "@base-ui/react/popover";
import type { ComponentProps } from "react";
import { mergeClassName } from "../lib/class-name";
import { cn } from "../lib/cn";

/** Behaviour-only parts: compose them freely. They carry no visual contract. */
export const Popover = BasePopover.Root;
export const PopoverTrigger = BasePopover.Trigger;
export const PopoverClose = BasePopover.Close;
export const PopoverTitle = BasePopover.Title;
export const PopoverDescription = BasePopover.Description;
export const PopoverArrow = BasePopover.Arrow;

const popupClassName = cn(
  "z-50 origin-(--transform-origin) rounded-panel border border-line bg-surface p-sm text-ink shadow-popover",
  "transition motion-reduce:transition-none",
  "data-[starting-style]:scale-95 data-[starting-style]:opacity-0",
  "data-[ending-style]:scale-95 data-[ending-style]:opacity-0",
);

export interface PopoverContentProps extends ComponentProps<typeof BasePopover.Popup> {
  side?: ComponentProps<typeof BasePopover.Positioner>["side"];
  align?: ComponentProps<typeof BasePopover.Positioner>["align"];
  sideOffset?: number;
  /** Escape hatch for positioning details this wrapper does not model. */
  positionerProps?: Omit<ComponentProps<typeof BasePopover.Positioner>, "children">;
}

/** Portal, positioner, and the shared surface for every popover. */
export function PopoverContent({
  children,
  className,
  side = "bottom",
  align = "end",
  sideOffset = 8,
  positionerProps,
  ...props
}: PopoverContentProps) {
  return (
    <BasePopover.Portal>
      <BasePopover.Positioner
        side={side}
        align={align}
        sideOffset={sideOffset}
        className="z-50 outline-hidden"
        {...positionerProps}
      >
        <BasePopover.Popup className={mergeClassName(popupClassName, className)} {...props}>
          {children}
        </BasePopover.Popup>
      </BasePopover.Positioner>
    </BasePopover.Portal>
  );
}
