import { z } from "zod";
import type { SystemSettings } from "@ech0/api-client";

/** Only the two messages this schema owns; the page supplies translated text. */
type Translate = (
  key: "admin.general.errors.siteTitle" | "admin.general.errors.serverUrl",
) => string;

export function isHttpUrl(value: string): boolean {
  try {
    const url = new URL(value);
    return url.protocol === "http:" || url.protocol === "https:";
  } catch {
    return false;
  }
}

/**
 * Mirrors the instance's validation: the title and locale are required, the
 * server URL is optional but must be absolute when present. Every other field
 * is free-form and only trimmed by the backend.
 */
export function createSystemSettingsSchema(t: Translate) {
  return z.object({
    siteTitle: z.string().trim().min(1, t("admin.general.errors.siteTitle")),
    serverName: z.string(),
    serverUrl: z
      .string()
      .trim()
      .refine((value) => value === "" || isHttpUrl(value), t("admin.general.errors.serverUrl")),
    logoFileId: z.string(),
    allowRegister: z.boolean(),
    locale: z.string(),
    icp: z.string(),
    footer: z.string(),
    metingApi: z.string(),
    customCss: z.string(),
    customJs: z.string(),
    privacyPolicy: z.string(),
    showPrivacyFooter: z.boolean(),
  }) satisfies z.ZodType<SystemSettings>;
}

/**
 * Keep only dirty fields. Sending the whole form would overwrite redacted
 * secrets in other groups and fight a concurrent editor; a partial payload is
 * the backend's merge contract.
 */
export function changedFields<T extends object>(
  values: T,
  dirty: Partial<Record<keyof T, unknown>>,
): Partial<T> {
  const patch: Partial<T> = {};
  for (const key of Object.keys(dirty) as (keyof T)[]) {
    if (dirty[key]) patch[key] = values[key];
  }
  return patch;
}
