import { Toggle } from "@base-ui/react/toggle";
import { ToggleGroup } from "@base-ui/react/toggle-group";
import type { ReactNode } from "react";
import { cn } from "../lib/cn";

export interface SegmentedOption {
  value: string;
  label: string;
  icon?: ReactNode;
  disabled?: boolean;
}

export interface SegmentedControlProps {
  value: string | null;
  onValueChange: (value: string) => void;
  options: readonly SegmentedOption[];
  disabled?: boolean;
  className?: string;
  "aria-label"?: string;
  "aria-labelledby"?: string;
  "aria-describedby"?: string;
  "aria-invalid"?: boolean;
}

const rootClassName = cn(
  "segmented-control inline-flex w-full max-w-full items-stretch overflow-x-auto rounded-none border border-ink bg-transparent",
);

const optionClassName = cn(
  "flex h-8 min-w-0 flex-1 cursor-pointer items-center justify-center gap-xs rounded-none border-l border-ink px-sm whitespace-nowrap first:border-l-0",
  "text-xs font-medium text-ink-2",
  "transition-colors motion-reduce:transition-none",
  "hover:bg-ink/5 hover:text-ink",
  "focus-visible:outline-2 focus-visible:-outline-offset-1 focus-visible:outline-ink",
  "aria-pressed:bg-ink aria-pressed:text-page",
  "disabled:cursor-not-allowed disabled:opacity-50",
);

/**
 * A compact single-choice switch for two to five short options. Use `Select`
 * when the list is long or the labels need descriptions.
 */
export function SegmentedControl({
  value,
  onValueChange,
  options,
  disabled,
  className,
  "aria-label": ariaLabel,
  "aria-labelledby": ariaLabelledBy,
  "aria-describedby": ariaDescribedBy,
  "aria-invalid": ariaInvalid,
}: SegmentedControlProps) {
  return (
    <ToggleGroup
      value={value === null ? [] : [value]}
      onValueChange={(next) => {
        const selected = next[0];
        if (selected !== undefined) onValueChange(selected);
      }}
      disabled={disabled}
      className={cn(rootClassName, className)}
      aria-label={ariaLabel}
      aria-labelledby={ariaLabelledBy}
      aria-describedby={ariaDescribedBy}
      aria-invalid={ariaInvalid || undefined}
    >
      {options.map((option) => (
        <Toggle
          key={option.value}
          value={option.value}
          disabled={option.disabled}
          className={optionClassName}
        >
          {option.icon}
          {option.label}
        </Toggle>
      ))}
    </ToggleGroup>
  );
}
