import { Slider as BaseSlider } from "@base-ui/react/slider";
import { cn } from "../lib/cn";

export interface SliderProps {
  value: number;
  onValueChange: (value: number) => void;
  min?: number;
  max?: number;
  step?: number;
  disabled?: boolean;
  /** Renders a live numeric readout beside the track. */
  showValue?: boolean;
  /** Tick labels under the track; the caller supplies their text. */
  ticks?: readonly string[];
  className?: string;
  "aria-label"?: string;
  "aria-labelledby"?: string;
  "aria-describedby"?: string;
}

const rootClassName = cn("flex w-full items-center gap-sm select-none");

const controlClassName = cn(
  "relative flex h-8 w-full touch-none items-center",
  "data-[disabled]:cursor-not-allowed data-[disabled]:opacity-50",
);

const trackClassName = cn("h-px w-full bg-line");

const indicatorClassName = cn("h-px bg-ink");

const thumbClassName = cn(
  "size-4 rounded-none border border-ink bg-page",
  "transition-colors motion-reduce:transition-none",
  "data-[dragging]:bg-ink",
  "focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-ink",
);

/**
 * A single-value horizontal slider. Keyboard, pointer, and touch behavior come
 * from Base UI; only the monochrome geometry lives here.
 */
export function Slider({
  value,
  onValueChange,
  min = 0,
  max = 100,
  step = 1,
  disabled,
  showValue = false,
  ticks,
  className,
  "aria-label": ariaLabel,
  "aria-labelledby": ariaLabelledBy,
  "aria-describedby": ariaDescribedBy,
}: SliderProps) {
  return (
    <BaseSlider.Root
      value={value}
      onValueChange={(next) => {
        if (typeof next === "number") onValueChange(next);
      }}
      min={min}
      max={max}
      step={step}
      disabled={disabled}
      className={cn(rootClassName, className)}
    >
      <div className="flex min-w-0 flex-1 flex-col gap-1">
        <BaseSlider.Control className={controlClassName}>
          <BaseSlider.Track className={trackClassName}>
            <BaseSlider.Indicator className={indicatorClassName} />
          </BaseSlider.Track>
          <BaseSlider.Thumb
            className={thumbClassName}
            aria-label={ariaLabel}
            aria-labelledby={ariaLabelledBy}
            aria-describedby={ariaDescribedBy}
          />
        </BaseSlider.Control>
        {ticks?.length ? (
          <div className="flex justify-between px-2 font-mono text-[0.65rem] text-muted">
            {ticks.map((tick, index) => (
              <span key={index}>{tick}</span>
            ))}
          </div>
        ) : null}
      </div>
      {showValue ? (
        <BaseSlider.Value className="w-[3ch] shrink-0 text-right font-mono text-xs text-ink" />
      ) : null}
    </BaseSlider.Root>
  );
}
