import { useRef, useState, type ClipboardEvent, type KeyboardEvent } from "react";
import { cn } from "../lib/cn";

export interface TagsInputProps {
  values: readonly string[];
  onValuesChange: (values: string[]) => void;
  suggestions?: readonly string[];
  /** Splits pasted or committed text; defaults to whitespace and commas. */
  separator?: RegExp;
  placeholder?: string;
  id?: string;
  disabled?: boolean;
  className?: string;
  /** Builds the accessible name for a chip's remove button. */
  removeLabel: (value: string) => string;
  "aria-label"?: string;
  "aria-describedby"?: string;
  "aria-invalid"?: boolean;
}

const rootClassName = cn(
  "tags-input flex min-h-8 w-full flex-wrap items-center gap-xs rounded-none border border-ink bg-transparent px-xs py-1",
  "transition-colors motion-reduce:transition-none",
  "focus-within:outline-2 focus-within:-outline-offset-1 focus-within:outline-ink",
  "aria-invalid:border-danger aria-invalid:outline-danger",
  "[&:has([aria-invalid])]:border-danger [&:has([aria-invalid])]:outline-danger",
  "data-[disabled]:cursor-not-allowed data-[disabled]:opacity-60",
);

const chipClassName =
  "inline-flex max-w-full items-center gap-1 rounded-none border border-line py-0.5 pr-0.5 pl-sm text-xs text-ink";

const chipRemoveClassName = cn(
  "flex size-4 shrink-0 items-center justify-center rounded-none text-muted outline-none",
  "hover:bg-line hover:text-ink focus-visible:ring-2 focus-visible:ring-focus",
);

const inputClassName =
  "h-6 min-w-20 flex-1 border-0 bg-transparent px-xs text-base text-ink tracking-ui outline-none sm:text-sm placeholder:text-muted";

const suggestionClassName = cn(
  "inline-flex items-center gap-1 rounded-none border border-dashed border-line px-sm py-0.5 text-xs text-muted",
  "hover:border-line-strong hover:text-ink",
  "focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-focus",
);

/**
 * A token input for open-ended lists such as scopes, origins or a no-proxy
 * list. Values commit on Enter, comma, blur or paste; suggestions are optional
 * shortcuts and never limit the values that can be entered.
 */
export function TagsInput({
  values,
  onValuesChange,
  suggestions = [],
  separator = /[\s,]+/,
  placeholder,
  id,
  disabled,
  className,
  removeLabel,
  "aria-label": ariaLabel,
  "aria-describedby": ariaDescribedBy,
  "aria-invalid": ariaInvalid,
}: TagsInputProps) {
  const input = useRef<HTMLInputElement>(null);
  const [draft, setDraft] = useState("");

  const commit = (raw: string) => {
    const additions = raw
      .split(separator)
      .map((value) => value.trim())
      .filter(Boolean);
    setDraft("");
    if (additions.length === 0) return;

    const next = [...values];
    for (const value of additions) {
      if (!next.includes(value)) next.push(value);
    }
    if (next.length !== values.length) onValuesChange(next);
  };

  const add = (value: string) => {
    if (values.includes(value)) return;
    onValuesChange([...values, value]);
    input.current?.focus();
  };

  const remove = (value: string) => {
    onValuesChange(values.filter((current) => current !== value));
  };

  const onKeyDown = (event: KeyboardEvent<HTMLInputElement>) => {
    if (event.key === "Enter" || event.key === ",") {
      event.preventDefault();
      commit(draft);
      return;
    }
    if (event.key === "Backspace" && draft === "" && values.length > 0) {
      event.preventDefault();
      remove(values[values.length - 1]!);
    }
  };

  const onPaste = (event: ClipboardEvent<HTMLInputElement>) => {
    const text = event.clipboardData.getData("text");
    if (!separator.test(text)) return;
    event.preventDefault();
    commit(`${draft}${draft ? " " : ""}${text}`);
  };

  const unusedSuggestions = suggestions.filter((value) => !values.includes(value));

  return (
    <div className="flex flex-col gap-xs">
      <div
        className={cn(rootClassName, className)}
        aria-invalid={ariaInvalid || undefined}
        data-disabled={disabled ? "" : undefined}
      >
        {values.map((value) => (
          <span key={value} className={chipClassName}>
            <span className="truncate">{value}</span>
            <button
              type="button"
              className={chipRemoveClassName}
              disabled={disabled}
              aria-label={removeLabel(value)}
              onMouseDown={(event) => event.preventDefault()}
              onClick={() => remove(value)}
            >
              <svg
                width="10"
                height="10"
                viewBox="0 0 16 16"
                fill="none"
                stroke="currentColor"
                strokeWidth="2"
                strokeLinecap="round"
                aria-hidden="true"
              >
                <path d="m4.5 4.5 7 7m0-7-7 7" />
              </svg>
            </button>
          </span>
        ))}
        <input
          ref={input}
          id={id}
          className={inputClassName}
          value={draft}
          placeholder={values.length === 0 ? placeholder : undefined}
          disabled={disabled}
          onChange={(event) => setDraft(event.target.value)}
          onKeyDown={onKeyDown}
          onBlur={() => commit(draft)}
          onPaste={onPaste}
          aria-label={ariaLabel}
          aria-describedby={ariaDescribedBy}
          aria-invalid={ariaInvalid || undefined}
        />
      </div>
      {!disabled && unusedSuggestions.length > 0 ? (
        <div className="flex flex-wrap items-center gap-xs">
          {unusedSuggestions.map((value) => (
            <button
              key={value}
              type="button"
              className={suggestionClassName}
              onMouseDown={(event) => event.preventDefault()}
              onClick={() => add(value)}
            >
              <svg
                width="10"
                height="10"
                viewBox="0 0 16 16"
                fill="none"
                stroke="currentColor"
                strokeWidth="2"
                strokeLinecap="round"
                aria-hidden="true"
              >
                <path d="M8 3.5v9M3.5 8h9" />
              </svg>
              {value}
            </button>
          ))}
        </div>
      ) : null}
    </div>
  );
}
