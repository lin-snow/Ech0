import { Tooltip as BaseTooltip } from "@base-ui/react/tooltip";
import type { ComponentProps, ReactNode } from "react";
import { mergeClassName } from "../lib/class-name";
import { cn } from "../lib/cn";

/** Delay grouping lives in one provider near the app root. */
export const TooltipProvider = BaseTooltip.Provider;
export const Tooltip = BaseTooltip.Root;

/** Unstyled: compose it with a `Button` through `render`. */
export const TooltipTrigger = BaseTooltip.Trigger;

const popupClassName = cn(
  "max-w-[20rem] origin-(--transform-origin) rounded-control bg-ink px-sm py-xs",
  "text-xs leading-relaxed text-page shadow-popover",
  "transition motion-reduce:transition-none data-[instant]:transition-none",
  "data-[starting-style]:scale-95 data-[starting-style]:opacity-0",
  "data-[ending-style]:scale-95 data-[ending-style]:opacity-0",
);

export interface TooltipContentProps extends Omit<
  ComponentProps<typeof BaseTooltip.Popup>,
  "children"
> {
  children: ReactNode;
  side?: ComponentProps<typeof BaseTooltip.Positioner>["side"];
  align?: ComponentProps<typeof BaseTooltip.Positioner>["align"];
  sideOffset?: number;
  /** Escape hatch for positioning details this wrapper does not model. */
  positionerProps?: Omit<ComponentProps<typeof BaseTooltip.Positioner>, "children">;
}

export function TooltipContent({
  children,
  className,
  side = "top",
  align = "center",
  sideOffset = 8,
  positionerProps,
  ...props
}: TooltipContentProps) {
  return (
    <BaseTooltip.Portal>
      <BaseTooltip.Positioner
        side={side}
        align={align}
        sideOffset={sideOffset}
        className="z-50 outline-hidden"
        {...positionerProps}
      >
        <BaseTooltip.Popup className={mergeClassName(popupClassName, className)} {...props}>
          {children}
        </BaseTooltip.Popup>
      </BaseTooltip.Positioner>
    </BaseTooltip.Portal>
  );
}
