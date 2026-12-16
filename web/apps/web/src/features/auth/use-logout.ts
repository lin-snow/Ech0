import { useMutation, useQueryClient } from "@tanstack/react-query";
import { useNavigate } from "@tanstack/react-router";
import { useTranslation } from "react-i18next";
import { api } from "@/api/client";
import { errorMessageKey } from "@/api/errors";
import { sessionQuery } from "@/api/session";
import { toast } from "@/lib/toast";

/**
 * Logout drops the previous identity's cache: the next identity must not see
 * its data, even for a frame. Clearing before navigation cancels the queries
 * the destination route is awaiting and surfaces a `CancelledError` in the
 * route error boundary, so the session is nulled first to send the guards to
 * the public page, then the inactive queries are removed once the navigation
 * has committed. Clearing every query would cancel the ones the destination is
 * still fetching, which is the same error by another path.
 * `redirectTo` returns to a flow that outlives the identity, such as a device
 * approval code.
 */
export function useLogout(redirectTo?: string) {
  const queryClient = useQueryClient();
  const navigate = useNavigate();
  const { t } = useTranslation();

  return useMutation({
    mutationFn: () => api.auth.logout(),
    onSuccess: async () => {
      queryClient.setQueryData(sessionQuery.queryKey, null);
      if (redirectTo) {
        await navigate({ to: "/login", search: { redirect: redirectTo } });
      } else {
        await navigate({ to: "/" });
      }
      queryClient.removeQueries({ type: "inactive" });
    },
    onError: (error) => {
      toast.error(t("error.title"), t(errorMessageKey(error)));
    },
  });
}
