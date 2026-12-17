import { cn } from "@ech0/ui/cn";
import { Tooltip, TooltipContent, TooltipProvider, TooltipTrigger } from "@ech0/ui/tooltip";
import { useTranslation } from "react-i18next";
import type { EchoVisibility } from "../model/types";
import { ECHO_VISIBILITY } from "./visibility";

export interface EchoVisibilityBadgeProps {
  visibility: EchoVisibility;
  className?: string;
}

/**
 * The read authority of an Echo as a quiet icon and label, with the full
 * explanation one hover or focus away.
 */
export function EchoVisibilityBadge({ visibility, className }: EchoVisibilityBadgeProps) {
  const { t } = useTranslation();
  const { icon: Icon, label, hint } = ECHO_VISIBILITY[visibility];

  return (
    <TooltipProvider delay={120} closeDelay={100}>
      <Tooltip>
        <TooltipTrigger
          render={
            <span
              tabIndex={0}
              aria-label={`${t(label)}: ${t(hint)}`}
              className={cn(
                "inline-flex shrink-0 cursor-default items-center gap-1 rounded-pill border border-line px-1.5 py-0.5 text-micro leading-none font-medium text-muted",
                "transition-colors hover:border-line-strong hover:text-ink-2",
                "focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-ink",
                className,
              )}
            >
              <Icon size={11} strokeWidth={1.9} aria-hidden="true" />
              {t(label)}
            </span>
          }
        />
        <TooltipContent side="top" align="start" sideOffset={6}>
          {t(hint)}
        </TooltipContent>
      </Tooltip>
    </TooltipProvider>
  );
}
