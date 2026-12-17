import { ChevronDown, MapPin } from "lucide-react";
import { useTranslation } from "react-i18next";
import { cn } from "@ech0/ui/cn";
import { Popover, PopoverContent, PopoverTrigger } from "@ech0/ui/popover";
import type { EchoExtensionView } from "../model/extension";
import { EmbedFrame } from "./extension/EmbedFrame";
import {
  ExtensionLinkCard,
  ExtensionRow,
  ExtensionShell,
  extensionRowClass,
  extensionRowInteractiveClass,
} from "./extension/ExtensionShell";

type LocationPayload = Extract<EchoExtensionView, { type: "location" }>["payload"];

export function LocationExtension({ payload }: { payload: LocationPayload }) {
  const { t } = useTranslation();
  const placeholder = payload.placeholder.trim();
  const valid =
    Number.isFinite(payload.latitude) &&
    Number.isFinite(payload.longitude) &&
    Math.abs(payload.latitude) <= 90 &&
    Math.abs(payload.longitude) <= 180;

  if (!valid) {
    return (
      <ExtensionLinkCard href={null}>
        <ExtensionRow
          icon={<MapPin />}
          title={placeholder || t("echoCard.extension.location")}
          meta={t("echoCard.extension.unavailable")}
        />
      </ExtensionLinkCard>
    );
  }

  const latitude = payload.latitude;
  const longitude = payload.longitude;
  const coords = `${latitude.toFixed(4)}, ${longitude.toFixed(4)}`;
  const title = placeholder || coords;
  const mapUrl = `https://www.openstreetmap.org/?mlat=${latitude}&mlon=${longitude}#map=15/${latitude}/${longitude}`;
  const embedUrl = osmEmbedUrl(latitude, longitude);

  return (
    <ExtensionShell>
      <Popover>
        <PopoverTrigger
          render={
            <button
              type="button"
              className={cn("group w-full", extensionRowClass, extensionRowInteractiveClass)}
            />
          }
        >
          <ExtensionRow
            icon={<MapPin />}
            title={placeholder ? placeholder : <span className="font-mono">{coords}</span>}
            meta={placeholder ? coords : undefined}
            mono
            trailing={
              <ChevronDown
                aria-hidden="true"
                className="size-4 text-muted transition-colors group-hover:text-ink"
              />
            }
          />
        </PopoverTrigger>
        <PopoverContent
          side="bottom"
          align="start"
          sideOffset={8}
          className="w-96 max-w-[calc(100vw-2rem)] overflow-hidden p-0"
        >
          <EmbedFrame
            src={embedUrl}
            title={t("echoCard.extension.mapPreview", { place: title })}
            className="aspect-video"
          />
          <div className="flex items-center justify-between gap-sm border-t border-line px-md py-sm">
            <span className="flex min-w-0 flex-col gap-2xs">
              {placeholder ? (
                <span className="truncate text-meta font-medium text-ink" dir="auto">
                  {placeholder}
                </span>
              ) : null}
              <span
                className={
                  placeholder
                    ? "truncate font-mono text-micro text-muted"
                    : "truncate font-mono text-meta font-medium text-ink"
                }
                dir="ltr"
              >
                {coords}
              </span>
            </span>
            <a
              href={mapUrl}
              target="_blank"
              rel="noreferrer noopener"
              className="inline-flex shrink-0 items-center gap-2xs text-meta font-medium text-ink underline-offset-4 hover:underline focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-ink"
            >
              {t("echoCard.extension.openMap")}
            </a>
          </div>
        </PopoverContent>
      </Popover>
    </ExtensionShell>
  );
}

function osmEmbedUrl(latitude: number, longitude: number): string {
  const latitudeSpan = 0.008;
  const cos = Math.max(Math.cos((latitude * Math.PI) / 180), 0.05);
  const longitudeSpan = Math.min(0.5, (latitudeSpan * (16 / 9)) / cos);
  const bbox = [
    Math.max(-180, longitude - longitudeSpan),
    Math.max(-90, latitude - latitudeSpan),
    Math.min(180, longitude + longitudeSpan),
    Math.min(90, latitude + latitudeSpan),
  ].join(",");
  const params = new URLSearchParams({
    bbox,
    layer: "mapnik",
    marker: `${latitude},${longitude}`,
  });
  return `https://www.openstreetmap.org/export/embed.html?${params.toString()}`;
}
