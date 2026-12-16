import { Avatar as AvatarBox, type AvatarProps as AvatarBoxProps } from "@ech0/ui/avatar";
import type { ReactNode } from "react";
import { BrandMark } from "@/components/ui/Brand";

interface AvatarProps extends Omit<AvatarBoxProps, "fallback"> {
  /** Used for the screen-reader label; omit it when the picture is decorative. */
  name?: string;
  /** Shown when `src` is empty or the image fails. Defaults to the instance mark. */
  fallback?: ReactNode;
}

/**
 * An author image in the shared box. A missing picture and a broken one resolve
 * the same way, so a feed never shows a torn image.
 */
export function Avatar({ name, fallback = <BrandMark size={32} />, ...props }: AvatarProps) {
  return (
    <AvatarBox fallback={fallback} role={name ? "img" : undefined} aria-label={name} {...props} />
  );
}
