import { isApiError } from "@/api/errors";
import { z } from "zod";

export interface LoginValues {
  username: string;
  password: string;
}

export interface RegisterValues {
  username: string;
  password: string;
  /** Optional on the wire; an empty string means no email. */
  email: string;
}

type LoginMessageKey = "auth.validation.usernameRequired" | "auth.validation.passwordRequired";

type RegisterMessageKey =
  | "auth.validation.username"
  | "auth.validation.email"
  | "auth.validation.passwordMin"
  | "auth.validation.passwordMax";

/** Only the messages this schema owns; the form supplies translated text. */
export function createLoginSchema(t: (key: LoginMessageKey) => string) {
  return z.object({
    username: z.string().trim().min(1, t("auth.validation.usernameRequired")),
    password: z.string().min(1, t("auth.validation.passwordRequired")),
  }) satisfies z.ZodType<LoginValues>;
}

/** Mirrors `entity.ValidUsername`, `ValidEmail` and the password rule. */
export function createRegisterSchema(t: (key: RegisterMessageKey) => string) {
  return z.object({
    username: z
      .string()
      .trim()
      .regex(/^[A-Za-z0-9_.-]{1,32}$/, t("auth.validation.username")),
    email: z
      .string()
      .trim()
      .refine(
        (value) => value === "" || z.email().safeParse(value).success,
        t("auth.validation.email"),
      ),
    password: z
      .string()
      .min(8, t("auth.validation.passwordMin"))
      .max(256, t("auth.validation.passwordMax")),
  }) satisfies z.ZodType<RegisterValues>;
}

export type LoginFailure =
  | { kind: "invalid" }
  | { kind: "disabled" }
  | { kind: "rateLimited"; retryAfter: number }
  | { kind: "generic" };

/** The credential failure categories the page renders; never the wire text. */
export function loginFailureOf(error: unknown): LoginFailure {
  if (!isApiError(error)) return { kind: "generic" };
  if (error.status === 401) return { kind: "invalid" };
  if (error.status === 403) return { kind: "disabled" };
  if (error.status === 429) {
    return { kind: "rateLimited", retryAfter: Math.max(1, error.retryAfter ?? 1) };
  }
  return { kind: "generic" };
}

export type RegisterFailure =
  | { kind: "closed" }
  | { kind: "quota" }
  | { kind: "conflict" }
  | { kind: "rateLimited"; retryAfter: number }
  | { kind: "generic" };

export function registerFailureOf(error: unknown): RegisterFailure {
  if (!isApiError(error)) return { kind: "generic" };
  if (error.status === 403) {
    return error.reason === "QUOTA_EXCEEDED" ? { kind: "quota" } : { kind: "closed" };
  }
  if (error.status === 409) return { kind: "conflict" };
  if (error.status === 429) {
    return { kind: "rateLimited", retryAfter: Math.max(1, error.retryAfter ?? 1) };
  }
  return { kind: "generic" };
}

const PROVIDER_LABELS: Record<string, string> = {
  github: "GitHub",
  google: "Google",
  qq: "QQ",
};

/** The configured provider id is the route segment; the label is cosmetic. */
export function providerLabel(provider: { id: string; name: string }): string {
  return PROVIDER_LABELS[provider.id.toLowerCase()] ?? (provider.name || provider.id);
}

export function providerInitial(provider: { id: string; name: string }): string {
  const label = providerLabel(provider);
  return label.charAt(0).toUpperCase();
}
