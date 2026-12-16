import type { Session } from "@ech0/api-client";
import { useMutation, useQueryClient } from "@tanstack/react-query";
import { api } from "@/api/client";
import { adoptSession } from "@/api/session";
import { normalizeServerUrl, type SetupFormValues } from "./model";

export interface SetupResult {
  /** Null when the claim succeeded but the follow-up sign-in did not. */
  session: Session | null;
  settingsApplied: boolean;
}

/**
 * Claiming the instance does not mint a session, so the same credentials are
 * used once more to sign the new owner in before leaving the setup screen.
 */
export function useSetupInstance() {
  const queryClient = useQueryClient();

  return useMutation({
    mutationFn: async (values: SetupFormValues): Promise<SetupResult> => {
      const result = await api.instance.initialize({
        username: values.username.trim(),
        password: values.password,
        email: values.email.trim().toLowerCase() || undefined,
        siteTitle: values.siteTitle.trim(),
        serverUrl: normalizeServerUrl(values.serverUrl),
        locale: values.locale,
        allowRegister: values.allowRegister,
      });

      let session: Session | null = null;
      try {
        session = await api.auth.login({
          username: values.username.trim(),
          password: values.password,
        });
        adoptSession(queryClient, session);
      } catch {
        session = null;
      }

      return { session, settingsApplied: result.settingsApplied };
    },
  });
}
