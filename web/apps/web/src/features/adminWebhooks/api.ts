import { queryOptions, useMutation, useQueryClient } from "@tanstack/react-query";
import { useTranslation } from "react-i18next";
import type { Webhook } from "@ech0/api-client";
import { api } from "@/api/client";
import { errorMessageKey } from "@/api/errors";
import { toast } from "@/lib/toast";

export interface WebhookInput {
  label: string;
  url: string;
  events: string[];
  enabled: boolean;
}

export interface CreateWebhookOutcome {
  webhook: Webhook;
  secret: string;
}

export interface WebhookTestResult {
  ok: boolean;
  statusCode: number;
  latencyMs?: number;
  error?: string;
}

export const webhookKeys = {
  all: ["webhooks"] as const,
  list: () => [...webhookKeys.all, "list"] as const,
};

/** The collection is bounded server-side, so one request is the whole list. */
export function webhooksQuery() {
  return queryOptions({
    queryKey: webhookKeys.list(),
    queryFn: () => api.webhooks.list(),
  });
}

function useInvalidateWebhooks() {
  const queryClient = useQueryClient();
  return () => void queryClient.invalidateQueries({ queryKey: webhookKeys.all });
}

export function useCreateWebhook() {
  const invalidate = useInvalidateWebhooks();
  const { t } = useTranslation();

  return useMutation({
    mutationFn: (input: WebhookInput) => api.webhooks.create(input),
    onSuccess: () => {
      invalidate();
      toast.success(t("admin.webhooks.toast.created"));
    },
    onError: (error) => toast.error(t("error.title"), t(errorMessageKey(error))),
  });
}

export interface UpdateWebhookVariables {
  id: string;
  input: WebhookInput;
}

export function useUpdateWebhook() {
  const invalidate = useInvalidateWebhooks();
  const { t } = useTranslation();

  return useMutation({
    mutationFn: ({ id, input }: UpdateWebhookVariables) => api.webhooks.update(id, input),
    onSuccess: () => {
      invalidate();
      toast.success(t("admin.webhooks.toast.updated"));
    },
    onError: (error) => toast.error(t("error.title"), t(errorMessageKey(error))),
  });
}

export function useDeleteWebhook() {
  const invalidate = useInvalidateWebhooks();
  const { t } = useTranslation();

  return useMutation({
    mutationFn: (id: string) => api.webhooks.remove(id),
    onSuccess: () => {
      invalidate();
      toast.success(t("admin.webhooks.toast.deleted"));
    },
    onError: (error) => toast.error(t("error.title"), t(errorMessageKey(error))),
  });
}

export function useRotateWebhookSecret() {
  const invalidate = useInvalidateWebhooks();
  const { t } = useTranslation();

  return useMutation({
    mutationFn: (id: string) => api.webhooks.rotateSecret(id),
    onSuccess: () => {
      invalidate();
      toast.success(t("admin.webhooks.toast.rotated"));
    },
    onError: (error) => toast.error(t("error.title"), t(errorMessageKey(error))),
  });
}

/** A probe performs one attempt and does not touch the endpoint's last status. */
export function useTestWebhook() {
  const { t } = useTranslation();

  return useMutation({
    mutationFn: (id: string) => api.webhooks.test(id),
    onError: (error) => toast.error(t("error.title"), t(errorMessageKey(error))),
  });
}
