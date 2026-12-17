import { Avatar as BaseAvatar } from "@base-ui/react/avatar";
import type { ComponentProps, ReactNode } from "react";
import { mergeClassName } from "../lib/class-name";

const rootClassName =
  "relative inline-flex size-avatar shrink-0 items-center justify-center overflow-hidden rounded-pill bg-soft font-display text-meta font-bold text-ink-2";

/**
 * The picture and the fallback share one box, so swapping them never moves the
 * layout. `keepMounted` keeps `loading="lazy"` honest: a feed of a hundred
 * avatars must not start a hundred requests, and Base UI's default mode
 * preloads every image off-screen.
 */
const imageClassName =
  "absolute inset-0 size-full object-cover data-[error]:invisible data-[loading]:invisible";

const fallbackClassName = "absolute inset-0 flex items-center justify-center";

export interface AvatarProps extends Omit<ComponentProps<typeof BaseAvatar.Root>, "children"> {
  /** The picture. An empty string leaves the fallback alone in the box. */
  src?: string;
  /** Drawn while the image loads, after it fails, or when `src` is empty. */
  fallback: ReactNode;
  /** How long to hold the fallback back, in ms. `0` never shows an empty box. */
  fallbackDelay?: number;
  /** Escape hatch for the image element itself. */
  imageProps?: Omit<ComponentProps<typeof BaseAvatar.Image>, "src">;
}

/** A member's picture in a fixed box, with the caller's own fallback. */
export function Avatar({
  src = "",
  fallback,
  fallbackDelay = 0,
  imageProps,
  className,
  ...props
}: AvatarProps) {
  const { className: imageClassNameOfCaller, ...imageRest } = imageProps ?? {};

  return (
    <BaseAvatar.Root className={mergeClassName(rootClassName, className)} {...props}>
      {src ? (
        <BaseAvatar.Image
          src={src}
          keepMounted
          loading="lazy"
          decoding="async"
          className={mergeClassName(imageClassName, imageClassNameOfCaller)}
          {...imageRest}
        />
      ) : null}
      <BaseAvatar.Fallback delay={fallbackDelay} className={fallbackClassName}>
        {fallback}
      </BaseAvatar.Fallback>
    </BaseAvatar.Root>
  );
}
