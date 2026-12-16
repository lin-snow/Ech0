import { MapPin } from "lucide-react";
import { useTranslation } from "react-i18next";
import { Popover, PopoverContent, PopoverTrigger } from "@ech0/ui/popover";
import type { EchoExtensionView } from "../model/extension";
import { EmbedFrame } from "./extension/EmbedFrame";
import { ExtensionHeaderLink, ExtensionShell } from "./extension/ExtensionShell";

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
      <ExtensionShell icon={<MapPin />} label={t("echoCard.extension.location")}>
        <div className="flex items-center gap-md">
          <span
            aria-hidden="true"
            className="flex size-12 shrink-0 items-center justify-center border border-line bg-soft text-muted"
          >
            <MapPin className="size-5" />
          </span>
          <span className="flex min-w-0 flex-1 flex-col gap-2xs">
            <span className="truncate text-compact font-medium text-ink" dir="auto">
              {placeholder || t("echoCard.extension.unavailable")}
            </span>
            {placeholder ? (
              <span className="truncate text-meta text-muted">
                {t("echoCard.extension.unavailable")}
              </span>
            ) : null}
          </span>
        </div>
      </ExtensionShell>
    );
  }

  const latitude = payload.latitude;
  const longitude = payload.longitude;
  const coords = `${latitude.toFixed(4)}, ${longitude.toFixed(4)}`;
  const title = placeholder || coords;
  const mapUrl = `https://www.openstreetmap.org/?mlat=${latitude}&mlon=${longitude}#map=15/${latitude}/${longitude}`;
  const embedUrl = osmEmbedUrl(latitude, longitude);

  return (
    <ExtensionShell
      icon={<MapPin />}
      label={t("echoCard.extension.location")}
      action={
        <ExtensionHeaderLink href={mapUrl} label={t("echoCard.extension.openMap")} />
      }
      bodyClassName="p-0"
    >
      <Popover>
        <PopoverTrigger
          render={
            <button
              type="button"
              className="group/location flex w-full items-center gap-md p-md text-left transition-colors hover:bg-soft/40 focus-visible:outline-2 focus-visible:-outline-offset-2 focus-visible:outline-ink"
            />
          }
        >
          <span
            aria-hidden="true"
            className="flex size-12 shrink-0 items-center justify-center border border-line bg-soft text-muted"
          >
            <MapPin className="size-5" />
          </span>
          <span className="flex min-w-0 flex-1 flex-col gap-2xs">
            {placeholder ? (
              <span className="truncate text-compact font-medium text-ink" dir="auto">
                {placeholder}
              </span>
            ) : null}
            <span
              className={
                placeholder
                  ? "truncate font-mono text-meta text-muted"
                  : "truncate font-mono text-compact font-medium text-ink"
              }
              dir="ltr"
            >
              {coords}
            </span>
          </span>
          <ChevronDown />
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

function ChevronDown() {
  return (
    <svg
      viewBox="0 0 24 24"
      fill="none"
      stroke="currentColor"
      strokeWidth="2"
      strokeLinecap="round"
      strokeLinejoin="round"
      aria-hidden="true"
      className="size-4 shrink-0 text-muted transition-colors group-hover/location:text-ink"
    >
      <path d="m6 9 6 6 6-6" />
    </svg>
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
