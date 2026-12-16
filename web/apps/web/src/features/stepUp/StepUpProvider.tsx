import type { Session } from "@ech0/api-client";
import { useQueryClient } from "@tanstack/react-query";
import { useCallback, useEffect, useMemo, useRef, useState, type ReactNode } from "react";
import { useTranslation } from "react-i18next";
import { api } from "@/api/client";
import { isSessionStale } from "@/api/errors";
import { adoptSession, sessionQuery } from "@/api/session";
import { credentialToJSON, normalizeRequestOptions } from "@/features/auth/passkey";
import { toast } from "@/lib/toast";
import {
  StepUpCancelled,
  StepUpContext,
  StepUpLoopError,
  stepUpOAuthFailureEvent,
  stepUpOAuthSuccessEvent,
  type StepUpController,
  type StepUpRunOptions,
  type StepUpState,
} from "./context";
import { isSessionFresh } from "./freshness";
import { StepUpDialog } from "./StepUpDialog";

const CLOSED: StepUpState = { open: false, request: {} };

interface Waiter {
  promise: Promise<void>;
  resolve: () => void;
  reject: (error: Error) => void;
}

/**
 * One step-up surface for the whole app.
 *
 * Gated mutations call `run`; a stale response opens the dialog once, the
 * action retries exactly once, and concurrent callers queue behind the first.
 */
export function StepUpProvider({ children }: { children: ReactNode }) {
  const { t } = useTranslation();
  const queryClient = useQueryClient();
  const [state, setState] = useState<StepUpState>(CLOSED);
  const waiterRef = useRef<Waiter | null>(null);
  const channelRef = useRef<BroadcastChannel | null>(null);
  const tailRef = useRef<Promise<unknown>>(Promise.resolve());

  const settle = useCallback((error?: Error) => {
    const waiter = waiterRef.current;
    waiterRef.current = null;
    setState(CLOSED);
    if (!waiter) return;
    if (error) waiter.reject(error);
    else waiter.resolve();
  }, []);

  const open = useCallback((request: StepUpRunOptions): Promise<void> => {
    const existing = waiterRef.current;
    if (existing) return existing.promise;

    let resolve!: () => void;
    let reject!: (error: Error) => void;
    const promise = new Promise<void>((res, rej) => {
      resolve = res;
      reject = rej;
    });
    waiterRef.current = { promise, resolve, reject };
    setState({ open: true, request });
    return promise;
  }, []);

  /** Serialize gated actions so two stale responses share one dialog. */
  const enqueue = useCallback(<T,>(task: () => Promise<T>): Promise<T> => {
    const next = tailRef.current.then(task, task);
    tailRef.current = next.then(
      () => undefined,
      () => undefined,
    );
    return next;
  }, []);

  const run = useCallback(
    <T,>(action: () => Promise<T>, options: StepUpRunOptions = {}): Promise<T> =>
      enqueue(async () => {
        let cached = queryClient.getQueryData<Session | null>(sessionQuery.queryKey);
        if (cached === undefined) cached = await queryClient.fetchQuery(sessionQuery);
        if (!isSessionFresh(cached)) await open(options);

        try {
          return await action();
        } catch (error) {
          if (!isSessionStale(error)) throw error;
          await open(options);
          try {
            return await action();
          } catch (retryError) {
            if (isSessionStale(retryError)) {
              toast.error(t("error.title"), t("stepUp.errors.loop"));
              throw new StepUpLoopError();
            }
            throw retryError;
          }
        }
      }),
    [enqueue, open, queryClient, t],
  );

  const close = useCallback(() => settle(new StepUpCancelled()), [settle]);

  const announce = useCallback(() => {
    channelRef.current?.postMessage("fresh");
  }, []);

  const confirmPassword = useCallback(
    async (password: string) => {
      const session = await api.auth.reauth({ password });
      adoptSession(queryClient, session);
      announce();
      settle();
    },
    [announce, queryClient, settle],
  );

  const confirmPasskey = useCallback(async () => {
    const ceremony = await api.auth.beginPasskeyReauth();
    const credential = await navigator.credentials.get({
      publicKey: normalizeRequestOptions(ceremony.options),
    });
    if (!(credential instanceof PublicKeyCredential)) {
      throw new Error("step-up: passkey ceremony returned no credential");
    }
    const session = await api.auth.finishPasskeyReauth(
      ceremony.ceremonyId,
      credentialToJSON(credential),
    );
    adoptSession(queryClient, session);
    announce();
    settle();
  }, [announce, queryClient, settle]);

  useEffect(() => {
    if (typeof BroadcastChannel === "undefined") return;
    const channel = new BroadcastChannel("ech0.session");
    channel.onmessage = (event: MessageEvent) => {
      const message: unknown = event.data;
      if (message === "fresh") {
        void queryClient.invalidateQueries({ queryKey: sessionQuery.queryKey });
        return;
      }
      if (message === stepUpOAuthSuccessEvent) {
        void queryClient.invalidateQueries({ queryKey: sessionQuery.queryKey });
        if (waiterRef.current) {
          settle();
          toast.success(t("stepUp.oauthSuccess"));
        }
        return;
      }
      if (message === stepUpOAuthFailureEvent && waiterRef.current) {
        toast.error(t("stepUp.oauthFailed"));
      }
    };
    channelRef.current = channel;
    return () => {
      channelRef.current = null;
      channel.close();
    };
  }, [queryClient, settle, t]);

  /** Finish the OAuth round trip in place; a popup reports back and closes. */
  useEffect(() => {
    const params = new URLSearchParams(window.location.search);
    const result = params.get("stepup");
    if (!result) return;
    params.delete("stepup");
    const query = params.toString();
    const next = `${window.location.pathname}${query ? `?${query}` : ""}${window.location.hash}`;
    window.history.replaceState(null, "", next);

    // The popup round trip always lands on /stepup/oauth; a redirect lands elsewhere.
    const popup = window.location.pathname === "/stepup/oauth";

    if (result === "failed") {
      if (popup) {
        channelRef.current?.postMessage(stepUpOAuthFailureEvent);
        window.setTimeout(() => window.close(), 50);
        return;
      }
      toast.error(t("stepUp.oauthFailed"));
      return;
    }

    if (result !== "oauth") return;
    void (async () => {
      try {
        await queryClient.invalidateQueries({ queryKey: sessionQuery.queryKey });
        const session = await queryClient.fetchQuery(sessionQuery);
        const fresh = isSessionFresh(session);
        if (popup) {
          if (fresh) announce();
          channelRef.current?.postMessage(
            fresh ? stepUpOAuthSuccessEvent : stepUpOAuthFailureEvent,
          );
          window.setTimeout(() => window.close(), 50);
          return;
        }
        if (!fresh) {
          toast.error(t("stepUp.oauthFailed"));
          return;
        }
        announce();
        toast.success(t("stepUp.oauthSuccess"));
      } catch {
        if (popup) {
          channelRef.current?.postMessage(stepUpOAuthFailureEvent);
          window.setTimeout(() => window.close(), 50);
          return;
        }
        toast.error(t("stepUp.oauthFailed"));
      }
    })();
  }, [announce, queryClient, t]);

  const value = useMemo<StepUpController>(
    () => ({ state, run, confirmPassword, confirmPasskey, close }),
    [close, confirmPasskey, confirmPassword, run, state],
  );

  return (
    <StepUpContext.Provider value={value}>
      {children}
      <StepUpDialog />
    </StepUpContext.Provider>
  );
}
