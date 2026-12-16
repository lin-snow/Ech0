import { NumberField as BaseNumberField } from "@base-ui/react/number-field";
import { cn } from "../lib/cn";

export interface NumberFieldProps {
  /** The current value. `NaN` renders as an empty input. */
  value: number;
  onValueChange: (value: number | null) => void;
  min?: number;
  max?: number;
  step?: number;
  /** A unit shown after the input, such as "s" or "days". */
  suffix?: string;
  id?: string;
  name?: string;
  disabled?: boolean;
  className?: string;
  onBlur?: () => void;
  /** Accessible names for the stepper buttons. */
  decrementLabel?: string;
  incrementLabel?: string;
  "aria-label"?: string;
  "aria-labelledby"?: string;
  "aria-describedby"?: string;
  "aria-invalid"?: boolean;
}

const groupClassName = cn(
  "flex h-8 w-full items-stretch overflow-hidden rounded-none border border-ink bg-transparent",
  "transition-colors motion-reduce:transition-none",
  "has-[:focus-visible]:outline-2 has-[:focus-visible]:-outline-offset-1 has-[:focus-visible]:outline-ink",
  "aria-invalid:border-danger aria-invalid:outline-danger",
  "[&:has([aria-invalid])]:border-danger [&:has([aria-invalid])]:outline-danger",
  "data-[disabled]:cursor-not-allowed data-[disabled]:opacity-50",
);

const stepClassName = cn(
  "flex w-8 shrink-0 items-center justify-center border-ink text-muted outline-none",
  "transition-colors motion-reduce:transition-none",
  "hover:bg-ink/5 hover:text-ink",
  "focus-visible:bg-ink/5 focus-visible:text-ink focus-visible:outline-2 focus-visible:-outline-offset-1 focus-visible:outline-ink",
  "disabled:pointer-events-none disabled:opacity-40",
);

const inputClassName = cn(
  "w-[5ch] shrink-0 border-0 bg-transparent px-0 text-center text-base text-ink tracking-ui outline-none sm:text-sm",
  "[appearance:textfield]",
  "[&::-webkit-inner-spin-button]:appearance-none [&::-webkit-outer-spin-button]:appearance-none",
  "placeholder:text-muted disabled:cursor-not-allowed",
);

const valueClassName = "flex min-w-0 flex-1 items-center justify-center gap-1";

const suffixClassName = "shrink-0 text-xs text-muted";

/**
 * A bounded number input with stepper buttons. The field accepts a null value
 * while typing so the form can surface its own validation message.
 */
export function NumberField({
  value,
  onValueChange,
  min,
  max,
  step = 1,
  suffix,
  id,
  name,
  disabled,
  className,
  onBlur,
  decrementLabel,
  incrementLabel,
  "aria-label": ariaLabel,
  "aria-labelledby": ariaLabelledBy,
  "aria-describedby": ariaDescribedBy,
  "aria-invalid": ariaInvalid,
}: NumberFieldProps) {
  return (
    <BaseNumberField.Root
      value={Number.isNaN(value) ? null : value}
      onValueChange={onValueChange}
      min={min}
      max={max}
      step={step}
      name={name}
      disabled={disabled}
    >
      <BaseNumberField.Group
        className={cn(groupClassName, className)}
        aria-invalid={ariaInvalid || undefined}
      >
        <BaseNumberField.Decrement
          className={cn(stepClassName, "border-r")}
          aria-label={decrementLabel ?? "Decrease"}
        >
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
            <path d="M3.5 8h9" />
          </svg>
        </BaseNumberField.Decrement>
        <span className={valueClassName}>
          <BaseNumberField.Input
            id={id}
            className={inputClassName}
            onBlur={onBlur}
            aria-label={ariaLabel}
            aria-labelledby={ariaLabelledBy}
            aria-describedby={ariaDescribedBy}
            aria-invalid={ariaInvalid || undefined}
          />
          {suffix ? (
            <span aria-hidden="true" className={suffixClassName}>
              {suffix}
            </span>
          ) : null}
        </span>
        <BaseNumberField.Increment
          className={cn(stepClassName, "border-l")}
          aria-label={incrementLabel ?? "Increase"}
        >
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
            <path d="M8 3.5v9M3.5 8h9" />
          </svg>
        </BaseNumberField.Increment>
      </BaseNumberField.Group>
    </BaseNumberField.Root>
  );
}
