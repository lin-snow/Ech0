import type { DateInput } from "../types";

export function toRFC3339(value: DateInput | undefined): string | undefined {
  if (value === undefined) return undefined;
  const date = value instanceof Date ? value : new Date(value);
  return Number.isNaN(date.getTime()) ? undefined : date.toISOString();
}

/** Protobuf JSON duration ("1.5s", "300ms") as milliseconds. */
export function durationMs(value: string | undefined): number {
  if (!value) return 0;
  const match = /^([0-9.]+)(ns|us|µs|ms|s)$/.exec(value.trim());
  if (!match) return 0;
  const amount = Number(match[1]);
  if (!Number.isFinite(amount)) return 0;
  switch (match[2]) {
    case "ns":
      return amount / 1e6;
    case "us":
    case "µs":
      return amount / 1e3;
    case "ms":
      return amount;
    default:
      return amount * 1000;
  }
}
