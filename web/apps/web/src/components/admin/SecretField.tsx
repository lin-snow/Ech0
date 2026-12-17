import { Button } from "@ech0/ui/button";
import { Input } from "@ech0/ui/input";
import { useState } from "react";

interface SecretFieldProps {
  id: string;
  value: string;
  onChange: (value: string) => void;
  /** Whether the server holds a value the form never received. */
  stored: boolean;
  clearing: boolean;
  onClearingChange: (clearing: boolean) => void;
  placeholder?: string;
  storedLabel: string;
  clearLabel: string;
  keepLabel: string;
  clearedLabel: string;
  showLabel: string;
  hideLabel: string;
  disabled?: boolean;
  "aria-invalid"?: boolean;
  "aria-describedby"?: string;
}

/**
 * The secret input shared by SMTP, S3, OAuth and egress. A stored value is
 * never rendered; typing replaces it, and clearing is an explicit action.
 */
export function SecretField({
  id,
  value,
  onChange,
  stored,
  clearing,
  onClearingChange,
  placeholder,
  storedLabel,
  clearLabel,
  keepLabel,
  clearedLabel,
  showLabel,
  hideLabel,
  disabled,
  "aria-invalid": ariaInvalid,
  "aria-describedby": ariaDescribedBy,
}: SecretFieldProps) {
  const [revealed, setRevealed] = useState(false);

  return (
    <div className="flex flex-col gap-xs">
      <div className="relative">
        <Input
          id={id}
          type={revealed ? "text" : "password"}
          autoComplete="new-password"
          spellCheck={false}
          className="pr-10"
          value={value}
          placeholder={stored && !clearing ? placeholder : undefined}
          disabled={disabled}
          aria-invalid={ariaInvalid || undefined}
          aria-describedby={ariaDescribedBy}
          onChange={(event) => {
            onClearingChange(false);
            onChange(event.target.value);
          }}
        />
        <button
          type="button"
          className="absolute inset-y-0 right-0 flex w-9 items-center justify-center text-muted outline-none hover:text-ink focus-visible:outline-2 focus-visible:-outline-offset-1 focus-visible:outline-ink"
          aria-label={revealed ? hideLabel : showLabel}
          aria-pressed={revealed}
          disabled={disabled}
          onClick={() => setRevealed((current) => !current)}
        >
          {revealed ? (
            <svg
              width="16"
              height="16"
              viewBox="0 0 16 16"
              fill="none"
              stroke="currentColor"
              strokeWidth="1.5"
              strokeLinecap="round"
              aria-hidden="true"
            >
              <path d="M2 8s2.2-4 6-4 6 4 6 4-2.2 4-6 4-6-4-6-4Z" />
              <circle cx="8" cy="8" r="1.75" />
              <path d="m3 13 10-10" />
            </svg>
          ) : (
            <svg
              width="16"
              height="16"
              viewBox="0 0 16 16"
              fill="none"
              stroke="currentColor"
              strokeWidth="1.5"
              strokeLinecap="round"
              aria-hidden="true"
            >
              <path d="M2 8s2.2-4 6-4 6 4 6 4-2.2 4-6 4-6-4-6-4Z" />
              <circle cx="8" cy="8" r="1.75" />
            </svg>
          )}
        </button>
      </div>

      {stored && !clearing ? (
        <div className="flex flex-wrap items-center gap-sm">
          <span className="text-xs text-muted">{storedLabel}</span>
          <Button type="button" variant="ghost" size="sm" onClick={() => onClearingChange(true)}>
            {clearLabel}
          </Button>
        </div>
      ) : null}
      {clearing ? (
        <div className="flex flex-wrap items-start gap-sm">
          <p className="text-xs leading-relaxed text-muted">{clearedLabel}</p>
          <Button type="button" variant="ghost" size="sm" onClick={() => onClearingChange(false)}>
            {keepLabel}
          </Button>
        </div>
      ) : null}
    </div>
  );
}
