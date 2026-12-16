import { useId } from "react";
import { useTranslation } from "react-i18next";

/**
 * The full-screen loading page: the echo bird alone, alive. The tail wags,
 * the crest sways, the eye blinks, and a soft glow breathes behind the mark.
 * No wordmark — the bird carries the wait on its own.
 *
 * Markup and class names mirror the boot copy in index.html; styles live in
 * app/styles/bird-loader.css, which index.html links so the first paint is
 * already animated. Reduced motion keeps the bird still and fades it slowly.
 */
export function BirdLoader() {
  const { t } = useTranslation();
  const uid = useId().replace(/[^a-zA-Z0-9_-]/g, "");
  const rough = `bird-rough-${uid}`;
  const shadow = `bird-shadow-${uid}`;

  return (
    <div className="bird-loader" role="status">
      <div className="bird-loader__stage">
        <span className="bird-loader__glow" aria-hidden="true" />
        <svg className="bird-loader__bird" viewBox="0 0 64 64" aria-hidden="true">
          <defs>
            <filter id={rough} x="-30%" y="-30%" width="160%" height="160%">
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
            <radialGradient id={shadow}>
              <stop offset="0%" stopColor="currentColor" stopOpacity="0.16" />
              <stop offset="100%" stopColor="currentColor" stopOpacity="0" />
            </radialGradient>
          </defs>
          <ellipse
            className="bird-loader__shadow"
            cx="33"
            cy="60"
            rx="20"
            ry="3.2"
            fill={`url(#${shadow})`}
          />
          <g className="bird-loader__bob">
            <g
              filter={`url(#${rough})`}
              fill="none"
              stroke="currentColor"
              strokeWidth="5"
              strokeLinecap="round"
              strokeLinejoin="round"
            >
              <path d="M14.8 27.8A18.5 18.5 0 1 0 21.1 16.8" />
              <path
                className="bird-loader__beak"
                d="M21 16.6C15 17.2 9 19.4 5.2 21.6C9.6 24 13.4 26.2 14.9 27.9C17.8 24.8 20.2 21 21 16.6Z"
                fill="#D94E09"
                stroke="none"
              />
              <path d="M21 16.6C15 17.2 9 19.4 5.2 21.6" strokeWidth="2.4" />
              <circle
                className="bird-loader__eye"
                cx="24"
                cy="24"
                r="2.1"
                fill="currentColor"
                stroke="none"
              />
              <g className="bird-loader__crest bird-loader__crest--a">
                <path d="M28.5 12.5C27.5 8.5 30 5.5 33 3.5" strokeWidth="3.2" />
              </g>
              <g className="bird-loader__crest bird-loader__crest--b">
                <path d="M33.5 11.5C34 8 36.5 5.5 39.5 4" strokeWidth="2.8" />
              </g>
              <path d="M25.5 35.5C31 39 37 42 42.5 40.2" strokeWidth="2.7" />
              <path d="M30 39.5C34 41.5 38.5 42.6 42.5 41.5" strokeWidth="1.7" opacity="0.65" />
              <g className="bird-loader__tail bird-loader__tail--a">
                <path d="M44 41C50 44 55 49 59 57" strokeWidth="4.2" />
              </g>
              <g className="bird-loader__tail bird-loader__tail--b">
                <path d="M45 41.5C51 43 57 46.5 62 51" strokeWidth="3.6" />
              </g>
            </g>
          </g>
        </svg>
      </div>
      <span className="bird-loader__caption">{t("common.loading")}</span>
    </div>
  );
}
