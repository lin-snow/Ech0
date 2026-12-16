import { Globe } from "lucide-react";
import { useTranslation } from "react-i18next";
import type { EchoExtensionView } from "../model/extension";
import { ExtensionShell } from "./extension/ExtensionShell";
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
    <ExtensionShell icon={<Globe />} label={t("echoCard.extension.website")} href={site}>
      <div className="flex items-start gap-md">
        <span
          aria-hidden="true"
          className="flex size-avatar shrink-0 items-center justify-center border border-line bg-soft font-display text-title leading-none font-semibold text-ink-2"
        >
          {initial}
        </span>
        <span className="flex min-w-0 flex-1 flex-col gap-2xs">
          <span
            className="line-clamp-2 text-compact leading-snug font-medium break-words text-ink"
            dir="auto"
          >
            {title}
          </span>
          {detail ? (
            <span className="truncate font-mono text-meta text-muted" dir="ltr">
              {detail}
            </span>
          ) : null}
        </span>
      </div>
    </ExtensionShell>
  );
}
