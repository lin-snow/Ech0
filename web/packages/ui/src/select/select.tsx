import { Select as BaseSelect } from "@base-ui/react/select";
import { cn } from "../lib/cn";
import { inputClassName } from "../input/input-classes";

export interface SelectOption {
  value: string;
  label: string;
  disabled?: boolean;
}

export interface SelectProps {
  value: string | null;
  onValueChange: (value: string) => void;
  options: readonly SelectOption[];
  placeholder?: string;
  id?: string;
  name?: string;
  disabled?: boolean;
  className?: string;
  "aria-label"?: string;
  "aria-labelledby"?: string;
  "aria-describedby"?: string;
  "aria-invalid"?: boolean;
}

const triggerClassName = cn(
  inputClassName,
  "flex cursor-pointer items-center justify-between gap-sm pr-sm text-left",
  "data-[popup-open]:border-accent",
);

const popupClassName = cn(
  "z-50 max-h-[min(20rem,var(--available-height))] w-[var(--anchor-width)] overflow-y-auto",
  "rounded-panel border border-line bg-surface p-2xs text-ink shadow-popover",
  "transition motion-reduce:transition-none",
  "data-[starting-style]:scale-95 data-[starting-style]:opacity-0",
  "data-[ending-style]:scale-95 data-[ending-style]:opacity-0",
);

const itemClassName = cn(
  "flex cursor-default items-center justify-between gap-sm rounded-control px-sm py-xs text-sm tracking-ui outline-none select-none",
  "data-[highlighted]:bg-hover",
  "data-[selected]:font-medium",
  "data-[disabled]:cursor-not-allowed data-[disabled]:opacity-50",
);

/**
 * A single-choice select over a flat list. The value is a string, `null` means
 * nothing is selected, and an empty selection never escapes as a change.
 */
export function Select({
  value,
  onValueChange,
  options,
  placeholder,
  id,
  name,
  disabled,
  className,
  "aria-label": ariaLabel,
  "aria-labelledby": ariaLabelledBy,
  "aria-describedby": ariaDescribedBy,
  "aria-invalid": ariaInvalid,
}: SelectProps) {
  return (
    <BaseSelect.Root
      value={value}
      onValueChange={(next) => {
        if (next !== null) onValueChange(next);
      }}
      items={options}
      name={name}
      disabled={disabled}
    >
      <BaseSelect.Trigger
        id={id}
        className={cn(triggerClassName, className)}
        aria-label={ariaLabel}
        aria-labelledby={ariaLabelledBy}
        aria-describedby={ariaDescribedBy}
        aria-invalid={ariaInvalid || undefined}
      >
        <BaseSelect.Value placeholder={placeholder} className="truncate" />
        <BaseSelect.Icon className="flex shrink-0 text-muted">
          <svg
            width="14"
            height="14"
            viewBox="0 0 16 16"
            fill="none"
            stroke="currentColor"
            strokeWidth="1.75"
            strokeLinecap="round"
            strokeLinejoin="round"
            aria-hidden="true"
          >
            <path d="m4 6 4 4 4-4" />
          </svg>
        </BaseSelect.Icon>
      </BaseSelect.Trigger>
      <BaseSelect.Portal>
        <BaseSelect.Positioner sideOffset={4} className="z-50">
          <BaseSelect.Popup className={popupClassName}>
            <BaseSelect.List>
              {options.map((option) => (
                <BaseSelect.Item
                  key={option.value}
                  value={option.value}
                  disabled={option.disabled}
                  className={itemClassName}
                >
                  <BaseSelect.ItemText>{option.label}</BaseSelect.ItemText>
                  <BaseSelect.ItemIndicator className="flex shrink-0 text-accent">
                    <svg
                      width="14"
                      height="14"
                      viewBox="0 0 16 16"
                      fill="none"
                      stroke="currentColor"
                      strokeWidth="1.75"
                      strokeLinecap="round"
                      strokeLinejoin="round"
                      aria-hidden="true"
                    >
                      <path d="m3.5 8.5 3 3 6-7" />
                    </svg>
                  </BaseSelect.ItemIndicator>
                </BaseSelect.Item>
              ))}
            </BaseSelect.List>
          </BaseSelect.Popup>
        </BaseSelect.Positioner>
      </BaseSelect.Portal>
    </BaseSelect.Root>
  );
}
