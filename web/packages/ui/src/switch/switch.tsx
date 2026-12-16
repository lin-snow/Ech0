import { Switch as BaseSwitch } from "@base-ui/react/switch";
import { mergeClassName } from "../lib/class-name";

export interface SwitchProps {
  checked: boolean;
  onCheckedChange: (checked: boolean) => void;
  id?: string;
  name?: string;
  disabled?: boolean;
  className?: string;
  "aria-label"?: string;
  "aria-labelledby"?: string;
  "aria-describedby"?: string;
}

const rootClassName =
  "relative inline-flex h-5 w-9 shrink-0 cursor-pointer items-center rounded-none border border-ink bg-transparent " +
  "transition-colors motion-reduce:transition-none " +
  "data-[checked]:border-ink data-[checked]:bg-ink " +
  "focus-visible:outline-2 focus-visible:-outline-offset-1 focus-visible:outline-ink " +
  "disabled:cursor-not-allowed disabled:opacity-50";

const thumbClassName =
  "pointer-events-none ml-0.5 block size-3.5 rounded-none bg-ink " +
  "transition-transform motion-reduce:transition-none data-[checked]:translate-x-4 data-[checked]:bg-page";

/** A two-state control. The label lives outside; wire it with `aria-labelledby`. */
export function Switch({ className, ...props }: SwitchProps) {
  return (
    <BaseSwitch.Root className={mergeClassName(rootClassName, className)} {...props}>
      <BaseSwitch.Thumb className={thumbClassName} />
    </BaseSwitch.Root>
  );
}
