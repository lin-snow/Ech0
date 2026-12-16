import { Menu as BaseMenu } from "@base-ui/react/menu";
import type { ComponentProps } from "react";
import { mergeClassName } from "../lib/class-name";
import { cn } from "../lib/cn";

/** Behaviour-only parts: compose them freely. They carry no visual contract. */
export const Menu = BaseMenu.Root;
export const MenuTrigger = BaseMenu.Trigger;
export const MenuGroup = BaseMenu.Group;
export const MenuGroupLabel = BaseMenu.GroupLabel;
export const MenuRadioGroup = BaseMenu.RadioGroup;
export const MenuRadioItem = BaseMenu.RadioItem;
export const MenuCheckboxItem = BaseMenu.CheckboxItem;
export const MenuSubmenuRoot = BaseMenu.SubmenuRoot;
export const MenuSubmenuTrigger = BaseMenu.SubmenuTrigger;

const popupClassName = cn(
  "z-50 min-w-[10rem] origin-(--transform-origin) rounded-panel border border-line bg-surface p-1 text-ink shadow-popover",
  "transition motion-reduce:transition-none",
  "data-[starting-style]:scale-95 data-[starting-style]:opacity-0",
  "data-[ending-style]:scale-95 data-[ending-style]:opacity-0",
);

export interface MenuContentProps extends ComponentProps<typeof BaseMenu.Popup> {
  side?: ComponentProps<typeof BaseMenu.Positioner>["side"];
  align?: ComponentProps<typeof BaseMenu.Positioner>["align"];
  sideOffset?: number;
  /** Escape hatch for positioning details this wrapper does not model. */
  positionerProps?: Omit<ComponentProps<typeof BaseMenu.Positioner>, "children">;
}

/** Portal, positioner, and the shared surface for every menu. */
export function MenuContent({
  children,
  className,
  side = "bottom",
  align = "end",
  sideOffset = 6,
  positionerProps,
  ...props
}: MenuContentProps) {
  return (
    <BaseMenu.Portal>
      <BaseMenu.Positioner
        side={side}
        align={align}
        sideOffset={sideOffset}
        className="z-50 outline-hidden"
        {...positionerProps}
      >
        <BaseMenu.Popup className={mergeClassName(popupClassName, className)} {...props}>
          {children}
        </BaseMenu.Popup>
      </BaseMenu.Positioner>
    </BaseMenu.Portal>
  );
}

const itemClassName = cn(
  "flex w-full cursor-default select-none items-center gap-2 rounded-control px-2.5 py-1.5 text-[13px] whitespace-nowrap outline-hidden",
  "data-[highlighted]:bg-soft",
  "data-[disabled]:pointer-events-none data-[disabled]:opacity-45",
);

export interface MenuItemProps extends ComponentProps<typeof BaseMenu.Item> {
  /** Destructive actions read in the danger colour. */
  tone?: "danger";
}

export function MenuItem({ className, tone, ...props }: MenuItemProps) {
  return (
    <BaseMenu.Item
      className={mergeClassName(cn(itemClassName, tone === "danger" && "text-danger"), className)}
      {...props}
    />
  );
}

const separatorClassName = "mx-1 my-1 h-px bg-line";

export interface MenuSeparatorProps extends ComponentProps<typeof BaseMenu.Separator> {}

export function MenuSeparator({ className, ...props }: MenuSeparatorProps) {
  return (
    <BaseMenu.Separator className={mergeClassName(separatorClassName, className)} {...props} />
  );
}
