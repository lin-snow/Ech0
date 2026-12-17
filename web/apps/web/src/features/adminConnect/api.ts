import { queryOptions, useMutation, useQueryClient } from "@tanstack/react-query";
import { useTranslation } from "react-i18next";
import { api } from "@/api/client";
import { errorMessageKey } from "@/api/errors";
import { toast } from "@/lib/toast";
import type { ConnectPeer } from "@ech0/api-client";

/** Connect identity and peer collection keys; the feed has its own key. */
export const connectKeys = {
  all: ["connect"] as const,
  profile: () => [...connectKeys.all, "profile"] as const,
  peers: () => [...connectKeys.all, "peers"] as const,
};

/**
 * This installation's published identity. A peer reads the same document when
 * it adds this instance, so the page shows exactly what the network sees.
 */
export const connectProfileQuery = queryOptions({
  queryKey: connectKeys.profile(),
  queryFn: () => api.connect.profile(),
  staleTime: 30_000,
});

/** The owner-curated peer list; unpaginated and capped by the server. */
export const connectPeersQuery = queryOptions({
  queryKey: connectKeys.peers(),
  queryFn: () => api.connect.listPeers(),
});

function replacePeer(peers: ConnectPeer[] | undefined, peer: ConnectPeer): ConnectPeer[] {
  if (!peers) return [peer];
  const index = peers.findIndex((item) => item.id === peer.id);
  if (index === -1) return [...peers, peer];
  const next = [...peers];
  next[index] = peer;
  return next;
}

/** Add by URL; the server validates the profile before it stores the peer. */
export function useAddConnectPeer() {
  const queryClient = useQueryClient();
  const { t } = useTranslation();

  return useMutation({
    mutationFn: (url: string) => api.connect.addPeer(url),
    onSuccess: (peer) => {
      queryClient.setQueryData<ConnectPeer[]>(connectKeys.peers(), (peers) =>
        replacePeer(peers, peer),
      );
      void queryClient.invalidateQueries({ queryKey: connectKeys.peers() });
      toast.success(t("admin.connect.add.success"));
    },
    onError: (error) => {
      toast.error(t("error.title"), t(errorMessageKey(error)));
    },
  });
}

/**
 * A probe records the outcome on the server whichever way it goes, so the
 * refreshed peer, not the request status, says whether the peer answered.
 */
export function useProbeConnectPeer() {
  const queryClient = useQueryClient();
  const { t } = useTranslation();

  return useMutation({
    mutationFn: (id: string) => api.connect.probePeer(id),
    onSuccess: (peer) => {
      queryClient.setQueryData<ConnectPeer[]>(connectKeys.peers(), (peers) =>
        peers?.map((item) => (item.id === peer.id ? peer : item)),
      );
      if (peer.status === "ok") {
        toast.success(t("admin.connect.peer.probeSuccess"));
      } else {
        toast.info(t("admin.connect.peer.probeProblem"));
      }
    },
    onError: (error) => {
      toast.error(t("error.title"), t(errorMessageKey(error)));
    },
  });
}

/** Remove only forgets the local row; the remote instance is untouched. */
export function useRemoveConnectPeer() {
  const queryClient = useQueryClient();
  const { t } = useTranslation();

  return useMutation({
    mutationFn: (id: string) => api.connect.removePeer(id),
    onSuccess: (_data, id) => {
      queryClient.setQueryData<ConnectPeer[]>(connectKeys.peers(), (peers) =>
        peers?.filter((peer) => peer.id !== id),
      );
      void queryClient.invalidateQueries({ queryKey: connectKeys.peers() });
      toast.success(t("admin.connect.peer.removeSuccess"));
    },
    onError: (error) => {
      toast.error(t("error.title"), t(errorMessageKey(error)));
    },
  });
}
