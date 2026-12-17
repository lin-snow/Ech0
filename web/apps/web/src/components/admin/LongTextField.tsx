import { Button } from "@ech0/ui/button";
import {
  Dialog,
  DialogClose,
  DialogContent,
  DialogDescription,
  DialogTitle,
  DialogTrigger,
} from "@ech0/ui/dialog";
import { Textarea } from "@ech0/ui/textarea";
import { useState } from "react";
import { useTranslation } from "react-i18next";

interface LongTextFieldProps {
  label: string;
  description?: string;
  value: string;
  onChange: (value: string) => void;
  placeholder?: string;
  rows?: number;
  /** Monospace suit for CSS, JS and other code. */
  code?: boolean;
  emptyLabel: string;
  editLabel: string;
  /** Names the trigger for assistive technology; `editLabel` is only "Edit". */
  editAriaLabel?: string;
  doneLabel: string;
  clearLabel: string;
  /** Receives line and character counts for the compact summary. */
  summaryLabel: (lines: number, characters: number) => string;
}

/**
 * A long value stays out of the settings grid until it is edited. The row
 * carries a size hint; the dialog carries the full editor, so custom CSS, JS
 * and policy text no longer stretch the page and edits are committed as one
 * change instead of per keystroke.
 */
export function LongTextField({
  label,
  description,
  value,
  onChange,
  placeholder,
  rows = 14,
  code = false,
  emptyLabel,
  editLabel,
  editAriaLabel,
  doneLabel,
  clearLabel,
  summaryLabel,
}: LongTextFieldProps) {
  const { t } = useTranslation();
  const [open, setOpen] = useState(false);
  const [draft, setDraft] = useState(value);
  const lines = value === "" ? 0 : value.split(/\r?\n/).length;
  const characters = value.length;
  const draftLines = draft === "" ? 0 : draft.split(/\r?\n/).length;

  return (
    <div className="flex min-w-0 items-center gap-sm">
      <p className="min-w-0 flex-1 truncate text-xs text-muted" title={value || emptyLabel}>
        {value.trim() === "" ? emptyLabel : summaryLabel(lines, characters)}
      </p>
      <Dialog
        open={open}
        onOpenChange={(next) => {
          if (next) setDraft(value);
          setOpen(next);
        }}
      >
        <DialogTrigger
          render={
            <Button
              type="button"
              variant="outline"
              size="sm"
              aria-label={editAriaLabel ?? editLabel}
            />
          }
        >
          {editLabel}
        </DialogTrigger>
        <DialogContent className="max-w-[44rem]">
          <form
            className="flex flex-col gap-md"
            onSubmit={(event) => {
              event.preventDefault();
              onChange(draft);
              setOpen(false);
            }}
          >
            <header className="flex flex-col gap-2xs">
              <DialogTitle>{label}</DialogTitle>
              {description ? <DialogDescription>{description}</DialogDescription> : null}
            </header>

            <Textarea
              aria-label={label}
              value={draft}
              placeholder={placeholder}
              rows={rows}
              spellCheck={false}
              autoFocus
              className={code ? "min-h-64 font-mono text-xs" : "min-h-48"}
              onChange={(event) => setDraft(event.target.value)}
            />

            <footer className="flex flex-wrap items-center justify-between gap-sm">
              <p className="text-xs text-muted">{summaryLabel(draftLines, draft.length)}</p>
              <div className="flex items-center gap-sm">
                <Button
                  type="button"
                  variant="ghost"
                  size="sm"
                  disabled={draft === ""}
                  onClick={() => setDraft("")}
                >
                  {clearLabel}
                </Button>
                <DialogClose render={<Button type="button" variant="outline" size="sm" />}>
                  {t("common.cancel")}
                </DialogClose>
                <Button type="submit" size="sm">
                  {doneLabel}
                </Button>
              </div>
            </footer>
          </form>
        </DialogContent>
      </Dialog>
    </div>
  );
}
