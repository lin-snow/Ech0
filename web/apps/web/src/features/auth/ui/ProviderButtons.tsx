import { buttonVariants } from "@ech0/ui/button";
import { cn } from "@ech0/ui/cn";
import { useTranslation } from "react-i18next";
import { providerStartURL } from "../api";
import { providerLabel } from "../model";
import { ProviderMark } from "./ProviderMark";

interface ProviderButtonsProps {
  providers: { id: string; name: string }[];
  disabled?: boolean;
  /** Override the start URL, for example to add a step-up purpose. */
  start?: (id: string) => string;
  /** Run the flow in place, for example in a popup that keeps the form alive. */
  onStart?: (id: string) => void;
}

/** OAuth starts are full-page navigations, so these are links, not mutations. */
export function ProviderButtons({ providers, disabled, start, onStart }: ProviderButtonsProps) {
  const { t } = useTranslation();
  const className = buttonVariants({
    variant: "outline",
    size: "md",
    className: cn("w-full", disabled && "opacity-50"),
  });

  return (
    <div className="flex flex-col gap-sm">
      {providers.map((provider) => {
        const content = (
          <>
            <ProviderMark id={provider.id} name={provider.name} className="size-5" />
            {t("auth.provider.continue", { provider: providerLabel(provider) })}
          </>
        );

        if (onStart) {
          return (
            <button
              key={provider.id}
              type="button"
              className={className}
              disabled={disabled}
              onClick={() => onStart(provider.id)}
            >
              {content}
            </button>
          );
        }

        return (
          <a
            key={provider.id}
            href={start ? start(provider.id) : providerStartURL(provider.id)}
            aria-disabled={disabled || undefined}
            tabIndex={disabled ? -1 : undefined}
            className={cn(className, disabled && "pointer-events-none")}
          >
            {content}
          </a>
        );
      })}
    </div>
  );
}
