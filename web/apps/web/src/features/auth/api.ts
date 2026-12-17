import type { RegisterInput } from "@ech0/api-client";
import { queryOptions, useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { useEffect, useRef } from "react";
import { api } from "@/api/client";
import { adoptSession } from "@/api/session";
import { authKeys } from "./keys";
import {
  beginConditionalRequest,
  cancelConditionalRequest,
  credentialToJSON,
  endConditionalRequest,
  normalizeCreationOptions,
  normalizeRequestOptions,
  passkeySupported,
  registrationCredentialToJSON,
  supportsConditionalMediation,
} from "./passkey";

export interface LoginCredentials {
  username: string;
  password: string;
  captchaToken?: string;
}

export const authMethodsQuery = queryOptions({
  queryKey: authKeys.methods,
  queryFn: () => api.auth.listAuthMethods(),
  staleTime: 5 * 60_000,
});

export function useAuthMethods() {
  return useQuery(authMethodsQuery);
}

/** The backend sets the cookie; seeding the cache skips the session refetch. */
export function useLogin() {
  const queryClient = useQueryClient();
  return useMutation({
    mutationFn: (input: LoginCredentials) => api.auth.login(input),
    onSuccess: (session) => {
      adoptSession(queryClient, session);
      void queryClient.invalidateQueries({ queryKey: authKeys.methods });
    },
  });
}

export function useRegister() {
  const queryClient = useQueryClient();
  return useMutation({
    mutationFn: (input: RegisterInput) => api.auth.register(input),
    onSuccess: (session) => {
      adoptSession(queryClient, session);
      void queryClient.invalidateQueries({ queryKey: authKeys.methods });
    },
  });
}

export const passkeysQuery = queryOptions({
  queryKey: authKeys.passkeys,
  queryFn: () => api.auth.listPasskeys(),
});

export function usePasskeys() {
  return useQuery(passkeysQuery);
}

/** Run the browser registration ceremony and persist the new credential. */
export function useRegisterPasskey() {
  const queryClient = useQueryClient();
  return useMutation({
    mutationFn: async (name?: string) => {
      const ceremony = await api.auth.beginPasskeyRegistration();
      const publicKey = normalizeCreationOptions(ceremony.options);
      const credential = await navigator.credentials.create({ publicKey });
      if (!credential) throw new Error("passkey: no credential");
      await api.auth.finishPasskeyRegistration(
        ceremony.ceremonyId,
        registrationCredentialToJSON(credential as PublicKeyCredential),
        name,
      );
    },
    onSuccess: () => {
      void queryClient.invalidateQueries({ queryKey: authKeys.passkeys });
      void queryClient.invalidateQueries({ queryKey: authKeys.methods });
    },
  });
}

export function useRenamePasskey() {
  const queryClient = useQueryClient();
  return useMutation({
    mutationFn: ({ id, name }: { id: string; name: string }) => api.auth.renamePasskey(id, name),
    onSuccess: () => queryClient.invalidateQueries({ queryKey: authKeys.passkeys }),
  });
}

export function useDeletePasskey() {
  const queryClient = useQueryClient();
  return useMutation({
    mutationFn: (id: string) => api.auth.deletePasskey(id),
    onSuccess: () => {
      void queryClient.invalidateQueries({ queryKey: authKeys.passkeys });
      void queryClient.invalidateQueries({ queryKey: authKeys.methods });
    },
  });
}

/** An explicit passkey sign-in; the caller reports cancellation and failures. */
export function usePasskeyLogin() {
  const queryClient = useQueryClient();
  return useMutation({
    mutationFn: async (username: string) => {
      // The login screen keeps a conditional ceremony pending; two WebAuthn
      // requests cannot overlap, so release it before asking for a credential.
      cancelConditionalRequest();
      const ceremony = await api.auth.beginPasskeyLogin(username);
      const publicKey = normalizeRequestOptions(ceremony.options);
      const credential = await navigator.credentials.get({ publicKey });
      if (!credential) throw new Error("passkey: no credential");
      return api.auth.finishPasskeyLogin(
        ceremony.ceremonyId,
        credentialToJSON(credential as PublicKeyCredential),
      );
    },
    onSuccess: (session) => {
      adoptSession(queryClient, session);
      void queryClient.invalidateQueries({ queryKey: authKeys.methods });
    },
  });
}

/**
 * Register the browser's conditional UI once per sign-in screen. A passkey
 * chosen from the autofill list signs in without touching the form; the
 * ceremony is best-effort, so aborts and expiry stay silent.
 */
export function useConditionalPasskey(enabled: boolean, onAuthenticated: () => void): void {
  const queryClient = useQueryClient();
  const onAuthenticatedRef = useRef(onAuthenticated);

  useEffect(() => {
    onAuthenticatedRef.current = onAuthenticated;
  }, [onAuthenticated]);

  useEffect(() => {
    if (!enabled || !passkeySupported()) return;

    let cancelled = false;
    const controller = beginConditionalRequest();
    void (async () => {
      try {
        if (!(await supportsConditionalMediation())) return;
        if (controller.signal.aborted) return;
        const ceremony = await api.auth.beginPasskeyLogin("", { conditional: true });
        if (controller.signal.aborted) return;
        const publicKey = normalizeRequestOptions(ceremony.options);
        const credential = await navigator.credentials.get({
          publicKey,
          mediation: "conditional",
          signal: controller.signal,
        });
        if (!credential) return;

        const session = await api.auth.finishPasskeyLogin(
          ceremony.ceremonyId,
          credentialToJSON(credential as PublicKeyCredential),
        );
        adoptSession(queryClient, session);
        void queryClient.invalidateQueries({ queryKey: authKeys.methods });
        if (!cancelled) onAuthenticatedRef.current();
      } catch {
        // Conditional mediation is opportunistic; a dismissed sheet is not an error.
      } finally {
        endConditionalRequest(controller);
      }
    })();

    return () => {
      cancelled = true;
      controller.abort();
      endConditionalRequest(controller);
    };
  }, [enabled, queryClient]);
}

export const identitiesQuery = queryOptions({
  queryKey: authKeys.identities,
  queryFn: () => api.auth.listIdentities(),
});

export function useIdentities() {
  return useQuery(identitiesQuery);
}

export function useUnlinkIdentity() {
  const queryClient = useQueryClient();
  return useMutation({
    mutationFn: (id: string) => api.auth.unlinkIdentity(id),
    onSuccess: () => {
      void queryClient.invalidateQueries({ queryKey: authKeys.identities });
      void queryClient.invalidateQueries({ queryKey: authKeys.methods });
    },
  });
}

/** The OAuth start route names the configured provider, not a generic "oauth2". */
export function providerStartURL(
  providerId: string,
  options: { stepUp?: boolean; returnTo?: string; link?: boolean } = {},
): string {
  const base = api.baseURL.replace(/\/+$/, "");
  const params = new URLSearchParams();
  if (options.stepUp) params.set("step_up", "1");
  if (options.link) params.set("link", "1");
  if (options.returnTo) params.set("return_to", options.returnTo);
  const query = params.toString();
  return `${base}/api/v1/auth/oauth/${encodeURIComponent(providerId)}/start${query ? `?${query}` : ""}`;
}
