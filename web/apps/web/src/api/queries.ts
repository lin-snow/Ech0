import { queryOptions, useQuery } from "@tanstack/react-query";
import { api } from "./client";
import { instanceKeys, publicSettingsKeys } from "./keys";

/**
 * Bootstrap reads. They are slow-moving, so a five-minute stale window keeps
 * navigation free of duplicate requests while still noticing a redeploy.
 */
export const instanceQuery = queryOptions({
  queryKey: instanceKeys.all,
  queryFn: () => api.instance.get(),
  staleTime: 5 * 60_000,
});

export const publicSettingsQuery = queryOptions({
  queryKey: publicSettingsKeys.all,
  queryFn: () => api.settings.public(),
  staleTime: 5 * 60_000,
});

export function useInstance() {
  return useQuery(instanceQuery);
}

export function usePublicSettings() {
  return useQuery(publicSettingsQuery);
}

export interface InstanceIdentity {
  /** The name the instance shows in headers: label first, then site title. */
  label: string;
  /** The uploaded logo URL, or null when the instance keeps the default mark. */
  logoUrl: string | null;
  /** The canonical external address, as configured by the owner. */
  serverUrl: string;
  /** The release version, or "dev" for a local build. */
  version: string;
}

/**
 * The public identity of this installation. Settings and build data are two
 * reads; every public surface picks the same fields and the same fallbacks.
 */
export function useInstanceIdentity(): InstanceIdentity {
  const { data: settings } = usePublicSettings();
  const { data: instance } = useInstance();

  return {
    label: settings?.instanceLabel?.trim() || settings?.siteTitle?.trim() || "",
    logoUrl: settings?.logoFileId ? api.files.contentURL(settings.logoFileId) : null,
    serverUrl: settings?.serverUrl?.trim() ?? "",
    version: instance?.releaseVersion?.trim() || "dev",
  };
}
