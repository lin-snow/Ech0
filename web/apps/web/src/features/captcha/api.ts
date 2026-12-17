// The challenge transport is mounted outside the versioned API and is not part
// of the generated contract; these two calls are its whole client surface.
import type { Challenge } from "./types";

const JSON_HEADERS = { "Content-Type": "application/json", Accept: "application/json" };

async function post<T>(url: string, body: unknown, signal?: AbortSignal): Promise<T> {
  const response = await fetch(url, {
    method: "POST",
    headers: JSON_HEADERS,
    body: JSON.stringify(body),
    credentials: "same-origin",
    signal,
  });
  const payload: unknown = await response.json().catch(() => null);
  if (!response.ok) {
    const message =
      typeof payload === "object" &&
      payload !== null &&
      "error" in payload &&
      typeof payload.error === "string"
        ? payload.error
        : `captcha: HTTP ${response.status}`;
    throw new Error(message);
  }
  return payload as T;
}

export async function fetchChallenge(endpoint: string, signal?: AbortSignal): Promise<Challenge> {
  return post<Challenge>(`${endpoint}/challenge`, {}, signal);
}

/** Redeems solved pairs and returns the single-use token the wire calls captchaToken. */
export async function redeemChallenge(
  endpoint: string,
  token: string,
  solutions: number[],
  signal?: AbortSignal,
): Promise<string> {
  const payload = await post<Record<string, unknown>>(
    `${endpoint}/redeem`,
    { token, solutions },
    signal,
  );
  if (payload.success !== true || typeof payload.token !== "string" || payload.token === "") {
    throw new Error("captcha: redeem rejected");
  }
  return payload.token;
}
