import { useCallback, useEffect, useState } from "react";
import { fetchChallenge, redeemChallenge } from "./api";
import { solve } from "./protocol";
import type { Challenge, SolveResponse } from "./types";

export type CaptchaPhase = "idle" | "working" | "solved" | "failed";

/** One run's outcome; `key` says which inputs produced it. */
interface CaptchaRun {
  key: string;
  phase: CaptchaPhase;
  progress: number;
  token: string;
}

/** Auto solves on mount; manual waits for the visitor to click the gate. */
export type CaptchaMode = "auto" | "manual";

export interface CaptchaControl {
  phase: CaptchaPhase;
  mode: CaptchaMode;
  /** Whether the form actually requires a token. */
  enabled: boolean;
  /** 0..1 across the challenge's pairs; 1 once solved. */
  progress: number;
  /** Single-use captchaToken; empty until the redeem succeeds. */
  token: string;
  /** Starts the challenge; calling it again restarts from a fresh one. */
  start: () => void;
  /** Discards the current token and solves a fresh challenge. */
  reset: () => void;
}

/** The server mounts the transport here; older payloads omit the endpoint. */
export const DEFAULT_CAPTCHA_ENDPOINT = "/cap/ech0";

function solveInWorker(
  challenge: Challenge,
  onProgress: (done: number, total: number) => void,
  onWorker: (worker: Worker) => void,
): Promise<number[]> {
  if (typeof Worker === "undefined") {
    // No worker support: degrade to the main thread rather than blocking sign-in.
    return Promise.resolve().then(() => solve(challenge.token, challenge.challenge, onProgress));
  }

  return new Promise((resolve, reject) => {
    const worker = new Worker(new URL("./solver.worker.ts", import.meta.url), { type: "module" });
    onWorker(worker);
    const id = 1;

    worker.onmessage = (event: MessageEvent<SolveResponse>) => {
      const message = event.data;
      if (message.id !== id) return;
      if (message.type === "progress") {
        onProgress(message.done, message.total);
        return;
      }
      worker.terminate();
      if (message.type === "done") resolve(message.solutions);
      else reject(new Error(message.message));
    };
    worker.onerror = () => {
      worker.terminate();
      reject(new Error("captcha: solver worker failed"));
    };
    worker.postMessage({ id, token: challenge.token, challenge: challenge.challenge });
  });
}

/**
 * Runs one challenge end to end. Auto mode solves on mount so the submit is
 * ready before the user finishes typing; manual mode waits for `start`. In both
 * cases a consumed token (failed credentials) is discarded by `reset`.
 */
export function useCaptcha(
  enabled: boolean,
  endpoint?: string,
  mode: CaptchaMode = "auto",
): CaptchaControl {
  const base = endpoint?.replace(/\/+$/, "") || DEFAULT_CAPTCHA_ENDPOINT;
  const [started, setStarted] = useState(mode === "auto");
  const [attempt, setAttempt] = useState(0);
  // A result belongs to the inputs that produced it: a new endpoint state or
  // attempt changes the key, so the derived defaults below start the run clean
  // instead of clearing state from inside the effect.
  const runKey = `${base}|${enabled ? 1 : 0}|${started ? 1 : 0}|${attempt}`;
  const [run, setRun] = useState<CaptchaRun | null>(null);
  const current: CaptchaRun =
    run?.key === runKey
      ? run
      : { key: runKey, phase: enabled && started ? "working" : "idle", progress: 0, token: "" };

  useEffect(() => {
    if (!enabled || !started) return;

    const key = runKey;
    const controller = new AbortController();
    let cancelled = false;
    let worker: Worker | undefined;

    void (async () => {
      try {
        const challenge = await fetchChallenge(base, controller.signal);
        if (cancelled) return;
        const solutions = await solveInWorker(
          challenge,
          (done, total) => {
            if (!cancelled) {
              setRun({
                key,
                phase: "working",
                progress: done / Math.max(1, total),
                token: "",
              });
            }
          },
          (active) => {
            worker = active;
          },
        );
        if (cancelled) return;
        const redeemed = await redeemChallenge(base, challenge.token, solutions, controller.signal);
        if (cancelled) return;
        setRun({ key, phase: "solved", progress: 1, token: redeemed });
      } catch {
        if (!cancelled) setRun({ key, phase: "failed", progress: 0, token: "" });
      } finally {
        worker?.terminate();
        worker = undefined;
      }
    })();

    return () => {
      cancelled = true;
      controller.abort();
      worker?.terminate();
    };
  }, [enabled, started, base, runKey]);

  const restart = useCallback(() => {
    setStarted(true);
    setAttempt((value) => value + 1);
  }, []);

  return {
    phase: enabled ? current.phase : "idle",
    mode,
    enabled,
    progress: enabled ? current.progress : 0,
    token: enabled ? current.token : "",
    start: restart,
    reset: restart,
  };
}
