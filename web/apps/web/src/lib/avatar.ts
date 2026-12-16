import { Avatar, Style } from "@dicebear/core";
import micah from "@dicebear/styles/micah.json";

const micahStyle = new Style(micah);
const avatarCache = new Map<string, string>();

/**
 * A deterministic Micah avatar as an inline SVG data URI. Caching by seed and
 * size keeps a long comment thread from rendering the same avatar again.
 */
export function generatedAvatarSrc(seed: string, size = 128): string {
  const normalizedSeed = seed.trim() || "guest";
  const normalizedSize = Number.isFinite(size) && size > 0 ? Math.round(size) : 128;
  const cacheKey = `${normalizedSeed}\u0000${normalizedSize}`;
  const cached = avatarCache.get(cacheKey);
  if (cached) return cached;

  const src = new Avatar(micahStyle, {
    seed: normalizedSeed,
    size: normalizedSize,
  }).toDataUri();
  avatarCache.set(cacheKey, src);
  return src;
}
