import { Music2, Play } from "lucide-react";
import { useState } from "react";
import { useTranslation } from "react-i18next";
import {
  parseMusicUrl,
  type ParsedMusicUrl,
} from "@/lib/music";
import { cn } from "@ech0/ui/cn";
import { EmbedFrame } from "./extension/EmbedFrame";
import {
  ExtensionLinkCard,
  ExtensionOpenLink,
  ExtensionRow,
  ExtensionShell,
  extensionRowClass,
  extensionRowInteractiveClass,
} from "./extension/ExtensionShell";
import { hostLabel, httpUrl } from "./extension/urls";

const TYPE_KEYS = {
  song: "echoCard.extension.mediaTypes.song",
  album: "echoCard.extension.mediaTypes.album",
} as const satisfies Record<ParsedMusicUrl["type"], string>;

export function MusicExtension({ url }: { url: string }) {
  const { t } = useTranslation();
  const parsed = parseMusicUrl(url);
  const href = httpUrl(url);

  if (!parsed) {
    const host = href ? hostLabel(href) : "";
    return (
      <ExtensionLinkCard href={href}>
        <ExtensionRow
          icon={<Music2 />}
          title={t("echoCard.extension.music")}
          meta={host || t("echoCard.extension.unavailable")}
          mono
        />
      </ExtensionLinkCard>
    );
  }

  const provider = t("echoCard.extension.providers.apple");
  const typeLabel = t(TYPE_KEYS[parsed.type]);

  return <AppleMusicCard info={parsed} provider={provider} typeLabel={typeLabel} href={href} />;
}

function AppleMusicCard({
  info,
  provider,
  typeLabel,
  href,
}: {
  info: ParsedMusicUrl;
  provider: string;
  typeLabel: string;
  href: string | null;
}) {
  const { t } = useTranslation();
  const [activeId, setActiveId] = useState<string | null>(null);
  const active = activeId === info.id;

  if (active) {
    return (
      <ExtensionShell>
        <EmbedFrame
          key={info.id}
          src={`https://embed.music.apple.com/cn/${info.type}/${encodeURIComponent(info.id)}`}
          title={t("echoCard.extension.musicPlayer", { provider })}
          className="h-44"
          allow="autoplay *; encrypted-media *; fullscreen *; clipboard-write"
          allowFullScreen
          sandbox="allow-forms allow-popups allow-same-origin allow-scripts allow-storage-access-by-user-activation allow-top-navigation-by-user-activation"
        />
      </ExtensionShell>
    );
  }

  return (
    <ExtensionShell>
      <div className="flex items-center">
        <button
          type="button"
          onClick={() => setActiveId(info.id)}
          aria-label={t("echoCard.extension.loadPlayer", { provider })}
          className={cn("group flex-1", extensionRowClass, extensionRowInteractiveClass)}
        >
          <ExtensionRow
            icon={<Music2 />}
            title={provider}
            meta={typeLabel}
            trailing={
              <span
                aria-hidden="true"
                className="flex size-8 items-center justify-center border border-line bg-surface text-ink transition-colors group-hover:border-line-strong"
              >
                <Play className="ms-0.5 size-3.5 fill-current" />
              </span>
            }
          />
        </button>
        {href ? (
          <ExtensionOpenLink
            href={href}
            label={t("echoCard.extension.openOnProvider", { provider })}
            className="me-1"
          />
        ) : null}
      </div>
    </ExtensionShell>
  );
}
