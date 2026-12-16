import { ArrowUpRight } from "lucide-react";
import { useEffect, useRef, useState } from "react";
import { useTranslation } from "react-i18next";
import { Button } from "@ech0/ui/button";
import { useDocumentTheme } from "@/lib/documentTheme";
import { ExtensionHeaderLink, ExtensionShell } from "./extension/ExtensionShell";
import { hostLabel, httpUrl } from "./extension/urls";

const WIDGETS_SRC = "https://platform.twitter.com/widgets.js";
const LOAD_TIMEOUT_MS = 8_000;

interface TwitterWidgets {
  createTweet?: (
    tweetId: string,
    target: HTMLElement,
    options?: { theme?: "light" | "dark"; dnt?: boolean; conversation?: "none" },
  ) => Promise<HTMLElement | undefined>;
}

type TwitterWindow = Window & { twttr?: { widgets?: TwitterWidgets } };

let widgetsPromise: Promise<void> | null = null;

function loadTwitterWidgets(): Promise<void> {
  const win = window as TwitterWindow;
  if (win.twttr?.widgets?.createTweet) return Promise.resolve();
  if (widgetsPromise) return widgetsPromise;

  widgetsPromise = new Promise((resolve, reject) => {
    const existing = document.querySelector<HTMLScriptElement>(
      `script[src="${WIDGETS_SRC}"]`,
    );
    if (existing) {
      if (win.twttr?.widgets?.createTweet) {
        resolve();
        return;
      }
      existing.addEventListener("load", () => resolve(), { once: true });
      existing.addEventListener(
        "error",
        () => {
          existing.remove();
          widgetsPromise = null;
          reject(new Error("tweet: script"));
        },
        { once: true },
      );
      return;
    }

    const script = document.createElement("script");
    script.src = WIDGETS_SRC;
    script.async = true;
    script.addEventListener("load", () => resolve(), { once: true });

    script.addEventListener(
      "error",
      () => {
        script.remove();
        widgetsPromise = null;
        reject(new Error("tweet: script"));
      },
      { once: true },
    );
    document.head.appendChild(script);
  });
  return widgetsPromise;
}

type Phase = "loading" | "rendered" | "fallback";

export function TweetExtension({
  url,
  username,
  statusId,
}: {
  url: string;
  username: string;
  statusId: string;
}) {
  const { t } = useTranslation();
  const theme = useDocumentTheme();
  const href = httpUrl(url);
  const handle = username.trim();
  const id = statusId.trim();
  const [started, setStarted] = useState(false);
  const [phase, setPhase] = useState<Phase>("loading");
  const containerRef = useRef<HTMLDivElement>(null);
  const failedIdRef = useRef<string | null>(null);

  useEffect(() => {
    if (!started || !id || failedIdRef.current === id) return;
    const container = containerRef.current;
    if (!container) return;

    let cancelled = false;
    setPhase("loading");
    container.replaceChildren();

    let finished = false;
    const fail = () => {
      if (cancelled || finished) return;
      finished = true;
      failedIdRef.current = id;
      setPhase("fallback");
    };
    const timer = window.setTimeout(fail, LOAD_TIMEOUT_MS);

    void (async () => {
      try {
        await loadTwitterWidgets();
      } catch {
        window.clearTimeout(timer);
        fail();
        return;
      }
      if (cancelled || finished) return;
      const widgets = (window as TwitterWindow).twttr?.widgets;
      if (!widgets?.createTweet) {
        window.clearTimeout(timer);
        fail();
        return;
      }
      try {
        const element = await widgets.createTweet(id, container, {
          theme,
          dnt: true,
          conversation: "none",
        });
        if (cancelled || finished) return;
        window.clearTimeout(timer);
        if (!element) {
          fail();
          return;
        }
        finished = true;
        setPhase("rendered");
      } catch {
        window.clearTimeout(timer);
        fail();
      }
    })();

    return () => {
      cancelled = true;
      window.clearTimeout(timer);
    };
  }, [started, id, theme]);

  const label = t("echoCard.extension.tweet");
  const title = handle ? `@${handle}` : t("echoCard.extension.providers.x");

  if (!href) {
    return (
      <ExtensionShell icon={<XBrand />} label={label}>
        <p className="text-meta text-muted">{t("echoCard.extension.unavailable")}</p>
      </ExtensionShell>
    );
  }

  if (!id) {
    return (
      <ExtensionShell icon={<XBrand />} label={label} href={href}>
        <TweetFallbackBody title={title} text={t("echoCard.extension.tweetFallback")} />
      </ExtensionShell>
    );
  }

  const action = (
    <ExtensionHeaderLink
      href={href}
      label={t("echoCard.extension.openOnProvider", {
        provider: t("echoCard.extension.providers.x"),
      })}
    />
  );

  return (
    <ExtensionShell icon={<XBrand />} label={label} action={action} bodyClassName="p-0">
      {!started ? (
        <div className="flex items-center gap-md p-md">
          <span
            aria-hidden="true"
            className="flex size-avatar shrink-0 items-center justify-center rounded-pill border border-line bg-soft text-ink"
          >
            <XBrand className="size-4" />
          </span>
          <span className="flex min-w-0 flex-1 flex-col gap-2xs">
            <span className="truncate text-compact font-medium text-ink">{title}</span>
            <span className="truncate font-mono text-meta text-muted">{hostLabel(href)}</span>
          </span>
          <Button type="button" size="md" variant="outline" onClick={() => setStarted(true)}>
            {t("echoCard.extension.loadPost")}
          </Button>
        </div>
      ) : phase === "fallback" ? (
        <a
          href={href}
          target="_blank"
          rel="noreferrer noopener"
          className="flex items-center gap-md p-md transition-colors hover:bg-soft/40 focus-visible:outline-2 focus-visible:-outline-offset-2 focus-visible:outline-ink"
        >
          <TweetFallbackBody title={title} text={t("echoCard.extension.tweetFallback")} />
          <ArrowUpRight aria-hidden="true" className="size-3.5 shrink-0 text-muted" />
        </a>
      ) : (
        <div className="relative min-h-40">
          <div ref={containerRef} className="min-w-0 [&_iframe]:w-full" />
          {phase === "loading" ? (
            <>
              <div
                aria-hidden="true"
                className="absolute inset-0 flex flex-col gap-sm bg-surface p-md"
              >
                <div className="flex items-center gap-sm">
                  <span className="size-avatar rounded-pill bg-soft" />
                  <span className="flex flex-col gap-xs">
                    <span className="block h-2.5 w-24 bg-soft" />
                    <span className="block h-2 w-16 bg-soft" />
                  </span>
                </div>
                <span className="block h-2.5 w-full bg-soft" />
                <span className="block h-2.5 w-4/5 bg-soft" />
                <span className="block h-2.5 w-3/5 bg-soft" />
              </div>
              <span role="status" className="sr-only">
                {t("echoCard.extension.loading")}
              </span>
            </>
          ) : null}
        </div>
      )}
    </ExtensionShell>
  );
}

function TweetFallbackBody({ title, text }: { title: string; text: string }) {
  return (
    <span className="flex min-w-0 flex-1 items-center gap-md">
      <span
        aria-hidden="true"
        className="flex size-avatar shrink-0 items-center justify-center rounded-pill border border-line bg-soft text-ink"
      >
        <XBrand className="size-4" />
      </span>
      <span className="flex min-w-0 flex-1 flex-col gap-2xs">
        <span className="truncate text-compact font-medium text-ink">{title}</span>
        <span className="truncate text-meta text-muted">{text}</span>
      </span>
    </span>
  );
}

function XBrand({ className }: { className?: string }) {
  return (
    <svg viewBox="0 0 24 24" fill="currentColor" aria-hidden="true" className={className}>
      <path d="M18.244 2.25h3.308l-7.227 8.26 8.502 11.24H16.17l-5.214-6.817L4.99 21.75H1.68l7.73-8.835L1.254 2.25H8.08l4.713 6.231zm-1.161 17.52h1.833L7.084 4.126H5.117z" />
    </svg>
  );
}
