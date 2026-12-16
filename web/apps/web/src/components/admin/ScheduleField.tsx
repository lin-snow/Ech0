import { Button } from "@ech0/ui/button";
import { Input } from "@ech0/ui/input";
import { NumberField } from "@ech0/ui/number-field";
import {
  Dialog,
  DialogClose,
  DialogContent,
  DialogDescription,
  DialogTitle,
  DialogTrigger,
} from "@ech0/ui/dialog";
import { Field, FieldDescription, FieldLabel } from "@ech0/ui/field";
import { SegmentedControl } from "@ech0/ui/segmented-control";
import { Select } from "@ech0/ui/select";
import { useState } from "react";
import { useTranslation } from "react-i18next";

type ScheduleMode = "daily" | "weekly" | "monthly" | "custom";

interface ParsedSchedule {
  mode: Exclude<ScheduleMode, "custom"> | "custom";
  minute: number;
  hour: number;
  weekday: number | null;
  day: number | null;
}

const DEFAULT_MINUTE = 0;
const DEFAULT_HOUR = 3;

/** Reads the cron shapes this editor produces; anything else is "custom". */
function parseSchedule(value: string): ParsedSchedule {
  const fields = value.trim().split(/\s+/);
  if (fields.length !== 5) {
    return { mode: "custom", minute: DEFAULT_MINUTE, hour: DEFAULT_HOUR, weekday: null, day: null };
  }

  const [minute, hour, dayOfMonth, month, dayOfWeek] = fields as [
    string,
    string,
    string,
    string,
    string,
  ];
  if (!/^\d{1,2}$/.test(minute) || !/^\d{1,2}$/.test(hour)) {
    return { mode: "custom", minute: DEFAULT_MINUTE, hour: DEFAULT_HOUR, weekday: null, day: null };
  }

  const parsedMinute = Number(minute);
  const parsedHour = Number(hour);
  if (parsedMinute > 59 || parsedHour > 23 || month !== "*") {
    return {
      mode: "custom",
      minute: parsedMinute,
      hour: parsedHour,
      weekday: null,
      day: null,
    };
  }

  if (dayOfMonth === "*" && dayOfWeek === "*") {
    return {
      mode: "daily",
      minute: parsedMinute,
      hour: parsedHour,
      weekday: null,
      day: null,
    };
  }
  if (dayOfMonth === "*" && /^[0-6]$/.test(dayOfWeek)) {
    return {
      mode: "weekly",
      minute: parsedMinute,
      hour: parsedHour,
      weekday: Number(dayOfWeek),
      day: null,
    };
  }
  if (dayOfWeek === "*" && /^\d{1,2}$/.test(dayOfMonth) && Number(dayOfMonth) >= 1) {
    return {
      mode: "monthly",
      minute: parsedMinute,
      hour: parsedHour,
      weekday: null,
      day: Number(dayOfMonth),
    };
  }

  return {
    mode: "custom",
    minute: parsedMinute,
    hour: parsedHour,
    weekday: null,
    day: null,
  };
}

function cronOf(
  mode: Exclude<ScheduleMode, "custom">,
  minute: number,
  hour: number,
  weekday: number,
  day: number,
): string {
  switch (mode) {
    case "daily":
      return `${minute} ${hour} * * *`;
    case "weekly":
      return `${minute} ${hour} * * ${weekday}`;
    case "monthly":
      return `${minute} ${hour} ${day} * *`;
  }
}

function clockOf(hour: number, minute: number): string {
  return `${String(hour).padStart(2, "0")}:${String(minute).padStart(2, "0")}`;
}

interface ScheduleFieldProps {
  id: string;
  value: string;
  onChange: (cron: string) => void;
  disabled?: boolean;
  "aria-describedby"?: string;
  "aria-invalid"?: boolean;
}

/**
 * Snapshots do not need a raw cron field by default. The row shows a readable
 * summary; the popover offers daily, weekly and monthly schedules, with the
 * raw expression as an explicit escape hatch.
 */
export function ScheduleField({
  id,
  value,
  onChange,
  disabled,
  "aria-describedby": ariaDescribedBy,
  "aria-invalid": ariaInvalid,
}: ScheduleFieldProps) {
  const { t, i18n } = useTranslation();
  const [open, setOpen] = useState(false);
  const [draft, setDraft] = useState(value);
  const parsed = parseSchedule(value);

  const time = new Intl.DateTimeFormat(i18n.language, {
    hour: "2-digit",
    minute: "2-digit",
  }).format(new Date(2000, 0, 1, parsed.hour, parsed.minute));

  const weekday = (day: number) =>
    new Intl.DateTimeFormat(i18n.language, { weekday: "long" }).format(new Date(2024, 0, 7 + day));

  const summary =
    value.trim() === ""
      ? t("admin.advanced.snapshot.schedule.summary.empty")
      : parsed.mode === "daily"
        ? t("admin.advanced.snapshot.schedule.summary.daily", { time })
        : parsed.mode === "weekly" && parsed.weekday !== null
          ? t("admin.advanced.snapshot.schedule.summary.weekly", {
              weekday: weekday(parsed.weekday),
              time,
            })
          : parsed.mode === "monthly" && parsed.day !== null
            ? t("admin.advanced.snapshot.schedule.summary.monthly", {
                day: parsed.day,
                time,
              })
            : t("admin.advanced.snapshot.schedule.summary.custom", { cron: value });

  return (
    <div className="flex min-w-0 items-center gap-sm">
      <p className="min-w-0 flex-1 truncate text-xs text-muted" title={summary}>
        {summary}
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
              id={id}
              variant="outline"
              size="sm"
              disabled={disabled}
              aria-describedby={ariaDescribedBy}
              aria-invalid={ariaInvalid || undefined}
            />
          }
        >
          {t("admin.advanced.snapshot.schedule.edit")}
        </DialogTrigger>
        <DialogContent className="max-w-[26rem]">
          <form
            className="flex flex-col gap-md"
            onSubmit={(event) => {
              event.preventDefault();
              onChange(draft);
              setOpen(false);
            }}
          >
            <ScheduleEditor value={draft} onChange={setDraft} />
            <div className="flex justify-end gap-sm">
              <DialogClose render={<Button type="button" variant="outline" size="sm" />}>
                {t("common.cancel")}
              </DialogClose>
              <Button type="submit" size="sm">
                {t("common.saveChanges")}
              </Button>
            </div>
          </form>
        </DialogContent>
      </Dialog>
    </div>
  );
}

function ScheduleEditor({ value, onChange }: { value: string; onChange: (cron: string) => void }) {
  const { t, i18n } = useTranslation();
  const parsed = parseSchedule(value);
  const [mode, setMode] = useState<ScheduleMode>(parsed.mode);

  const minute = parsed.minute;
  const hour = parsed.hour;
  const weekday = parsed.weekday ?? 0;
  const day = parsed.day ?? 1;

  const selectMode = (next: string) => {
    const nextMode = next as Exclude<ScheduleMode, "custom">;
    setMode(next as ScheduleMode);
    if (next === "custom") return;

    if (nextMode === "daily") onChange(cronOf("daily", minute, hour, weekday, day));
    if (nextMode === "weekly") onChange(cronOf("weekly", minute, hour, weekday, day));
    if (nextMode === "monthly") onChange(cronOf("monthly", minute, hour, weekday, day));
  };

  const setTime = (next: string) => {
    const [nextHour, nextMinute] = next.split(":").map(Number) as [number, number];
    if (!Number.isFinite(nextHour) || !Number.isFinite(nextMinute)) return;
    if (mode === "custom") return;
    onChange(cronOf(mode, nextMinute, nextHour, weekday, day));
  };

  return (
    <div className="flex flex-col gap-md">
      <header className="flex flex-col gap-2xs">
        <DialogTitle>{t("admin.advanced.snapshot.schedule.title")}</DialogTitle>
        <DialogDescription>{t("admin.advanced.snapshot.schedule.description")}</DialogDescription>
      </header>

      <div className="flex flex-col gap-xs">
        <span className="text-sm font-medium text-ink">
          {t("admin.advanced.snapshot.schedule.mode.label")}
        </span>
        <SegmentedControl
          value={mode}
          onValueChange={selectMode}
          options={[
            { value: "daily", label: t("admin.advanced.snapshot.schedule.mode.daily") },
            { value: "weekly", label: t("admin.advanced.snapshot.schedule.mode.weekly") },
            { value: "monthly", label: t("admin.advanced.snapshot.schedule.mode.monthly") },
            { value: "custom", label: t("admin.advanced.snapshot.schedule.mode.custom") },
          ]}
          aria-label={t("admin.advanced.snapshot.schedule.mode.label")}
        />
      </div>

      {mode !== "custom" ? (
        <div className="grid gap-sm sm:grid-cols-2">
          <Field>
            <FieldLabel>{t("admin.advanced.snapshot.schedule.time")}</FieldLabel>
            <Input
              type="time"
              value={clockOf(hour, minute)}
              onChange={(event) => setTime(event.target.value)}
            />
          </Field>

          {mode === "weekly" ? (
            <Field>
              <FieldLabel>{t("admin.advanced.snapshot.schedule.weekday")}</FieldLabel>
              <Select
                value={String(weekday)}
                onValueChange={(next) =>
                  onChange(cronOf("weekly", minute, hour, Number(next), day))
                }
                options={Array.from({ length: 7 }, (_, index) => ({
                  value: String(index),
                  label: new Intl.DateTimeFormat(i18n.language, { weekday: "long" }).format(
                    new Date(2024, 0, 7 + index),
                  ),
                }))}
              />
            </Field>
          ) : null}

          {mode === "monthly" ? (
            <Field>
              <FieldLabel>{t("admin.advanced.snapshot.schedule.day")}</FieldLabel>
              <NumberField
                value={day}
                min={1}
                max={31}
                onValueChange={(next) => {
                  if (next === null) return;
                  onChange(cronOf("monthly", minute, hour, weekday, next));
                }}
                decrementLabel={t("admin.settings.number.decrease")}
                incrementLabel={t("admin.settings.number.increase")}
              />
            </Field>
          ) : null}
        </div>
      ) : (
        <Field>
          <FieldLabel>{t("admin.advanced.snapshot.schedule.cron")}</FieldLabel>
          <Input
            autoComplete="off"
            spellCheck={false}
            className="font-mono text-xs"
            value={value}
            onChange={(event) => onChange(event.target.value)}
          />
          <FieldDescription>{t("admin.advanced.snapshot.schedule.cronHint")}</FieldDescription>
        </Field>
      )}
    </div>
  );
}
