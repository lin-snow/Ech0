import { Checkbox as BaseCheckbox } from "@base-ui/react/checkbox";
import { cn } from "../lib/cn";

export interface CheckboxProps {
  checked: boolean;
  onCheckedChange: (checked: boolean) => void;
  disabled?: boolean;
  className?: string;
  id?: string;
  name?: string;
  "aria-label"?: string;
  "aria-labelledby"?: string;
  "aria-describedby"?: string;
}

const rootClassName = cn(
  "inline-flex size-4 shrink-0 items-center justify-center rounded-none border border-ink bg-transparent",
  "transition-colors motion-reduce:transition-none",
  "data-[checked]:bg-ink",
  "focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-ink",
  "data-[disabled]:cursor-not-allowed data-[disabled]:opacity-50",
);

const indicatorClassName = cn("flex text-page");

/**
 * A square monochrome checkbox. Label text belongs to the caller's `<label>`,
 * which keeps the target area large without wrapping semantics in the kit.
 */
export function Checkbox({
  checked,
  onCheckedChange,
  disabled,
  className,
  id,
  name,
  "aria-label": ariaLabel,
  "aria-labelledby": ariaLabelledBy,
  "aria-describedby": ariaDescribedBy,
}: CheckboxProps) {
  return (
    <BaseCheckbox.Root
      checked={checked}
      onCheckedChange={onCheckedChange}
      disabled={disabled}
      id={id}
      name={name}
      className={cn(rootClassName, className)}
      aria-label={ariaLabel}
      aria-labelledby={ariaLabelledBy}
      aria-describedby={ariaDescribedBy}
    >
      <BaseCheckbox.Indicator className={indicatorClassName}>
        <svg
          width="10"
          height="10"
          viewBox="0 0 16 16"
          fill="none"
          stroke="currentColor"
          strokeWidth="2"
          strokeLinecap="square"
          aria-hidden="true"
        >
          <path d="m3.5 8.5 3 3 6-7" />
        </svg>
      </BaseCheckbox.Indicator>
    </BaseCheckbox.Root>
  );
}
