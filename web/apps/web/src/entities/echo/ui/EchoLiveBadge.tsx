import type { MouseEvent } from "react";
import { Aperture } from "lucide-react";
import { useTranslation } from "react-i18next";

export interface EchoLiveBadgeProps {
  playing: boolean;
  onToggle: () => void;
  className?: string;
}

/** The Live Photo badge that starts and stops sound playback. */
export function EchoLiveBadge({ playing, onToggle, className }: EchoLiveBadgeProps) {
  const { t } = useTranslation();

  const handleClick = (event: MouseEvent<HTMLButtonElement>) => {
    event.preventDefault();
    event.stopPropagation();
    onToggle();
  };

  return (
    <button
      type="button"
      data-live-photo-badge
      aria-pressed={playing}
      onClick={handleClick}
      className={className ? `echo-live-badge ${className}` : "echo-live-badge"}
    >
      <Aperture size={16} aria-hidden="true" className="echo-live-badge__icon" />
      <span aria-hidden="true">{t("echoCard.livePhotoBadge")}</span>
      <span className="sr-only">{t("echoCard.playLivePhoto")}</span>
    </button>
  );
}
