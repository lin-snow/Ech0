import { queryOptions, useMutation, useQueryClient } from "@tanstack/react-query";
import { useTranslation } from "react-i18next";
import { api } from "@/api/client";
import { errorMessageKey, isSessionStale } from "@/api/errors";
import { toast } from "@/lib/toast";

export const credentialKeys = {
  all: ["admin", "credentials"] as const,
};

/** Sessions and API tokens belonging to the signed-in account. */
export const credentialsQuery = queryOptions({
  queryKey: credentialKeys.all,
  queryFn: () => api.auth.listCredentials(),
});

export interface CreateTokenInput {
  name: string;
  scopes: string[];
  audience?: string;
  expiresInDays?: number;
}

export function useCreateToken() {
  const queryClient = useQueryClient();
  const { t } = useTranslation();

  return useMutation({
    mutationFn: (input: CreateTokenInput) => api.auth.createToken(input),
    onSuccess: () => {
      void queryClient.invalidateQueries({ queryKey: credentialKeys.all });
      toast.success(t("admin.accessTokens.toasts.created"));
    },
    onError: (error) => {
      if (isSessionStale(error)) return;
      toast.error(t("error.title"), t(errorMessageKey(error)));
    },
  });
}

export function useRevokeCredential() {
  const queryClient = useQueryClient();
  const { t } = useTranslation();

  return useMutation({
    mutationFn: (id: string) => api.auth.revokeCredential(id),
    onSuccess: () => {
      void queryClient.invalidateQueries({ queryKey: credentialKeys.all });
      toast.success(t("admin.accessTokens.toasts.revoked"));
    },
    onError: (error) => {
      if (isSessionStale(error)) return;
      toast.error(t("error.title"), t(errorMessageKey(error)));
    },
  });
}
