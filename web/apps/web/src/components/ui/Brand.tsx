import { useId } from "react";

/**
 * The echo bird is the mark; the ring is the zero in "Ech0".
 * Source: resources/assets/ech0-bird.svg — the full artwork with its rough
 * filter. It must not render below 32 px, so the mark is inlined rather than
 * scaled as an image and keeps the ink colour from the current theme.
 */
export function BrandMark({ size = 32 }: { size?: number }) {
  const filter = `rough-${useId().replace(/[^a-zA-Z0-9_-]/g, "")}`;

  return (
    <svg
      viewBox="0 0 64 64"
      width={size}
      height={size}
      aria-hidden="true"
      className="shrink-0 text-ink"
    >
      <defs>
        <filter id={filter} x="-30%" y="-30%" width="160%" height="160%">
          <feTurbulence
            type="fractalNoise"
            baseFrequency="0.14"
            numOctaves="2"
            seed="7"
            result="n"
          />
          <feDisplacementMap
            in="SourceGraphic"
            in2="n"
            scale="0.55"
            xChannelSelector="R"
            yChannelSelector="G"
          />
        </filter>
      </defs>
      <g
        filter={`url(#${filter})`}
        fill="none"
        stroke="currentColor"
        strokeWidth="5"
        strokeLinecap="round"
        strokeLinejoin="round"
      >
        <path d="M14.8 27.8A18.5 18.5 0 1 0 21.1 16.8" />
        <path
          d="M21 16.6C15 17.2 9 19.4 5.2 21.6C9.6 24 13.4 26.2 14.9 27.9C17.8 24.8 20.2 21 21 16.6Z"
          fill="#D94E09"
          stroke="none"
        />
        <path d="M21 16.6C15 17.2 9 19.4 5.2 21.6" strokeWidth="2.4" />
        <circle cx="24" cy="24" r="2.1" fill="currentColor" stroke="none" />
        <path d="M28.5 12.5C27.5 8.5 30 5.5 33 3.5" strokeWidth="3.2" />
        <path d="M33.5 11.5C34 8 36.5 5.5 39.5 4" strokeWidth="2.8" />
        <path d="M25.5 35.5C31 39 37 42 42.5 40.2" strokeWidth="2.7" />
        <path d="M30 39.5C34 41.5 38.5 42.6 42.5 41.5" strokeWidth="1.7" opacity="0.65" />
        <path d="M44 41C50 44 55 49 59 57" strokeWidth="4.2" />
        <path d="M45 41.5C51 43 57 46.5 62 51" strokeWidth="3.6" />
      </g>
    </svg>
  );
}

export function Brand() {
  return (
    <span className="flex items-center gap-2">
      <BrandMark />
      <span className="text-[20px] leading-none font-bold tracking-tight">Ech0</span>
    </span>
  );
}

/**
 * The small echo bird from resources/assets/ech0-bird-small.svg. Inlined so
 * `currentColor` follows the theme. Used as the Circle row's source link.
 */
export function EchoBirdSmall({ size = 18 }: { size?: number }) {
  const filter = `rough-small-${useId().replace(/[^a-zA-Z0-9_-]/g, "")}`;

  return (
    <svg viewBox="0 0 64 64" width={size} height={size} aria-hidden="true" className="shrink-0">
      <defs>
        <filter id={filter} x="-30%" y="-30%" width="160%" height="160%">
          <feTurbulence
            type="fractalNoise"
            baseFrequency="0.14"
            numOctaves="2"
            seed="7"
            result="n"
          />
          <feDisplacementMap
            in="SourceGraphic"
            in2="n"
            scale="0.55"
            xChannelSelector="R"
            yChannelSelector="G"
          />
        </filter>
      </defs>
      <g
        filter={`url(#${filter})`}
        fill="none"
        stroke="currentColor"
        strokeWidth="6.2"
        strokeLinecap="round"
        strokeLinejoin="round"
      >
        <path d="M14.8 27.8A18.5 18.5 0 1 0 21.1 16.8" />
        <path
          d="M21 16.6C15 17.2 9 19.4 5.2 21.6C9.6 24 13.4 26.2 14.9 27.9C17.8 24.8 20.2 21 21 16.6Z"
          fill="#D94E09"
          stroke="none"
        />
        <path d="M21.1 16.8L5.5 21.6" strokeWidth="3.4" />
        <circle cx="24.5" cy="24" r="3.6" fill="currentColor" stroke="none" />
        <path d="M45 41C51 44 55 49 59 57" strokeWidth="5" />
      </g>
    </svg>
  );
}
