import { isApiError } from "@/api/errors";
import { z } from "zod";
import { detectLocale, SUPPORTED_LOCALES, type AppLocale } from "@/lib/i18n/locales";

export interface SetupFormValues {
  username: string;
  password: string;
  confirmPassword: string;
  email: string;
  siteTitle: string;
  serverUrl: string;
  locale: AppLocale;
  allowRegister: boolean;
}

/**
 * Mirrors `setting.NormalizeServerURL`: a bare host gains https, only http(s)
 * is accepted, and credentials, queries and fragments are rejected.
 */
export function normalizeServerUrl(raw: string): string {
  let value = raw.trim();
  if (value === "") throw new Error("server URL is empty");
  if (!value.includes("://")) value = `https://${value}`;

  let url: URL;
  try {
    url = new URL(value);
  } catch {
    throw new Error("server URL is not absolute");
  }

  const scheme = url.protocol.toLowerCase();
  if (scheme !== "http:" && scheme !== "https:") {
    throw new Error("server URL must use http or https");
  }
  if (url.username || url.password || url.search || url.hash) {
    throw new Error("server URL must not contain credentials, a query, or a fragment");
  }

  return `${url.origin}${url.pathname.replace(/\/+$/, "")}`;
}

export function isServerUrl(raw: string): boolean {
  try {
    normalizeServerUrl(raw);
    return true;
  } catch {
    return false;
  }
}

type SetupMessageKey =
  | "auth.validation.username"
  | "auth.validation.email"
  | "auth.validation.passwordMin"
  | "auth.validation.passwordMax"
  | "auth.validation.siteTitle"
  | "auth.validation.serverUrl"
  | "auth.setup.passwordMismatch";

/** The setup request's rules, including the client-only confirmation. */
export function createSetupSchema(t: (key: SetupMessageKey) => string) {
  return z
    .object({
      username: z
        .string()
        .trim()
        .regex(/^[A-Za-z0-9_.-]{1,32}$/, t("auth.validation.username")),
      password: z
        .string()
        .min(8, t("auth.validation.passwordMin"))
        .max(256, t("auth.validation.passwordMax")),
      confirmPassword: z.string(),
      email: z
        .string()
        .trim()
        .refine(
          (value) => value === "" || z.email().safeParse(value).success,
          t("auth.validation.email"),
        ),
      siteTitle: z.string().trim().min(1, t("auth.validation.siteTitle")),
      serverUrl: z
        .string()
        .trim()
        .min(1, t("auth.validation.serverUrl"))
        .refine(isServerUrl, t("auth.validation.serverUrl")),
      locale: z.enum(SUPPORTED_LOCALES),
      allowRegister: z.boolean(),
    })
    .refine((values) => values.password === values.confirmPassword, {
      error: t("auth.setup.passwordMismatch"),
      path: ["confirmPassword"],
    }) satisfies z.ZodType<SetupFormValues>;
}

export function setupDefaults(): SetupFormValues {
  return {
    username: "",
    password: "",
    confirmPassword: "",
    email: "",
    siteTitle: "Ech0",
    serverUrl: typeof window === "undefined" ? "" : window.location.origin,
    locale: detectLocale(),
    allowRegister: false,
  };
}

export type SetupFailure =
  | { kind: "completed" }
  | { kind: "conflict" }
  | { kind: "validation" }
  | { kind: "rateLimited"; retryAfter: number }
  | { kind: "generic" };

export function setupFailureOf(error: unknown): SetupFailure {
  if (!isApiError(error)) return { kind: "generic" };
  if (error.status === 412 || error.reason === "SETUP_COMPLETED") return { kind: "completed" };
  if (error.status === 409) return { kind: "conflict" };
  if (error.status === 400) return { kind: "validation" };
  if (error.status === 429) {
    return { kind: "rateLimited", retryAfter: Math.max(1, error.retryAfter ?? 1) };
  }
  return { kind: "generic" };
}
