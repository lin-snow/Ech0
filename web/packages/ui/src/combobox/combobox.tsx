import { Combobox as BaseCombobox } from "@base-ui/react/combobox";
import { cn } from "../lib/cn";

export interface ComboboxProps {
  /** The free-text value. Suggestions never restrict what can be entered. */
  value: string;
  onValueChange: (value: string) => void;
  options: readonly string[];
  placeholder?: string;
  emptyLabel?: string;
  clearLabel?: string;
  id?: string;
  name?: string;
  disabled?: boolean;
  className?: string;
  onBlur?: () => void;
  "aria-label"?: string;
  "aria-labelledby"?: string;
  "aria-describedby"?: string;
  "aria-invalid"?: boolean;
}

const groupClassName = cn(
  "flex h-8 w-full items-center overflow-hidden rounded-none border border-ink bg-transparent",
  "transition-colors motion-reduce:transition-none",
  "has-[:focus-visible]:outline-2 has-[:focus-visible]:-outline-offset-1 has-[:focus-visible]:outline-ink",
  "aria-invalid:border-danger aria-invalid:outline-danger",
  "[&:has([aria-invalid])]:border-danger [&:has([aria-invalid])]:outline-danger",
  "data-[disabled]:cursor-not-allowed data-[disabled]:opacity-50",
);

const inputClassName = cn(
  "min-w-0 flex-1 border-0 bg-transparent px-md text-base text-ink tracking-ui outline-none sm:text-sm",
  "placeholder:text-muted disabled:cursor-not-allowed",
);

const actionClassName = cn(
  "flex h-full w-8 shrink-0 items-center justify-center text-muted outline-none",
  "transition-colors motion-reduce:transition-none",
  "hover:text-ink focus-visible:bg-soft focus-visible:text-ink",
  "disabled:pointer-events-none disabled:opacity-40",
);

const popupClassName = cn(
  "z-50 max-h-[min(18rem,var(--available-height))] w-[var(--anchor-width)] overflow-y-auto",
  "rounded-panel border border-line bg-surface p-2xs text-ink shadow-popover",
  "transition motion-reduce:transition-none",
  "data-[starting-style]:scale-95 data-[starting-style]:opacity-0",
  "data-[ending-style]:scale-95 data-[ending-style]:opacity-0",
);

const itemClassName = cn(
  "flex cursor-default items-center justify-between gap-sm rounded-control px-sm py-xs text-sm tracking-ui outline-none select-none",
  "data-[highlighted]:bg-hover",
  "data-[selected]:font-medium",
);

/**
 * A text input with optional suggestions. Unlike `Select`, the typed text is
 * the value: providers, regions and other open vocabularies stay free-form.
 */
export function Combobox({
  value,
  onValueChange,
  options,
  placeholder,
  emptyLabel,
  clearLabel,
  id,
  name,
  disabled,
  className,
  onBlur,
  "aria-label": ariaLabel,
  "aria-labelledby": ariaLabelledBy,
  "aria-describedby": ariaDescribedBy,
  "aria-invalid": ariaInvalid,
}: ComboboxProps) {
  return (
    <BaseCombobox.Root
      value={value || null}
      onValueChange={(next) => {
        if (typeof next === "string") onValueChange(next);
      }}
      inputValue={value}
      onInputValueChange={(next) => onValueChange(next)}
      items={options}
      filter={null}
      name={name}
      disabled={disabled}
    >
      <BaseCombobox.InputGroup
        className={cn(groupClassName, className)}
        aria-invalid={ariaInvalid || undefined}
      >
        <BaseCombobox.Input
          id={id}
          className={inputClassName}
          placeholder={placeholder}
          onBlur={onBlur}
          aria-label={ariaLabel}
          aria-labelledby={ariaLabelledBy}
          aria-describedby={ariaDescribedBy}
          aria-invalid={ariaInvalid || undefined}
        />
        <BaseCombobox.Clear className={actionClassName} aria-label={clearLabel}>
          <svg
            width="12"
            height="12"
            viewBox="0 0 16 16"
            fill="none"
            stroke="currentColor"
            strokeWidth="1.75"
            strokeLinecap="round"
            aria-hidden="true"
          >
            <path d="m4.5 4.5 7 7m0-7-7 7" />
          </svg>
        </BaseCombobox.Clear>
        <BaseCombobox.Trigger className={actionClassName}>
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
        </BaseCombobox.Trigger>
      </BaseCombobox.InputGroup>
      <BaseCombobox.Portal>
        <BaseCombobox.Positioner sideOffset={4} className="z-50">
          <BaseCombobox.Popup className={popupClassName}>
            <BaseCombobox.Empty className="px-sm py-sm text-xs text-muted">
              {emptyLabel}
            </BaseCombobox.Empty>
            <BaseCombobox.List>
              {(option: string) => (
                <BaseCombobox.Item key={option} value={option} className={itemClassName}>
                  <span className="truncate">{option}</span>
                  <BaseCombobox.ItemIndicator className="flex shrink-0 text-accent">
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
                  </BaseCombobox.ItemIndicator>
                </BaseCombobox.Item>
              )}
            </BaseCombobox.List>
          </BaseCombobox.Popup>
        </BaseCombobox.Positioner>
      </BaseCombobox.Portal>
    </BaseCombobox.Root>
  );
}
