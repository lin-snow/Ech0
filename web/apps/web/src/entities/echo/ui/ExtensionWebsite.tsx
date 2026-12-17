import { useTranslation } from "react-i18next";
import type { EchoExtensionView } from "../model/extension";
import { ExtensionLinkCard, ExtensionRow } from "./extension/ExtensionShell";
import { absoluteHttpUrl, hostLabel } from "./extension/urls";

type WebsitePayload = Extract<EchoExtensionView, { type: "website" }>["payload"];

export function WebsiteExtension({ payload }: { payload: WebsitePayload }) {
  const { t } = useTranslation();
  const site = absoluteHttpUrl(payload.site);
  const rawSite = payload.site.trim();
  const host = site ? hostLabel(site) : "";
  const typedTitle = payload.title.trim();
  const title = typedTitle || host || rawSite || t("echoCard.extension.unavailable");
  const initial = Array.from(host || title)[0]?.toUpperCase() ?? "·";
  const detail = site ? (typedTitle ? host : null) : t("echoCard.extension.unavailable");

  return (
    <ExtensionLinkCard href={site}>
      <ExtensionRow
        icon={<span className="font-display text-title leading-none font-semibold">{initial}</span>}
        title={title}
        meta={detail ?? undefined}
        mono
      />
    </ExtensionLinkCard>
  );
}
