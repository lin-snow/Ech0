import { useInfiniteQuery } from "@tanstack/react-query";
import { createFileRoute } from "@tanstack/react-router";
import { Search, X } from "lucide-react";
import { useEffect, useRef } from "react";
import { useTranslation } from "react-i18next";
import { z } from "zod";
import { EmptyState } from "../../components/ui/Page";
import { EchoMinimalRow, EchoMinimalSkeleton, echoListQuery } from "../../entities/echo";
import { useDebouncedValue } from "../../hooks/use-debounced-value";
import { useSearchShortcut } from "../../hooks/use-search-shortcut";
import { clampSearchQuery } from "../../lib/search";

const searchSchema = z.object({
  q: z.string().catch("").default("").transform(clampSearchQuery),
});

export const Route = createFileRoute("/_public/search")({
  validateSearch: searchSchema,
  component: SearchPage,
});

function SearchPage() {
  const { t } = useTranslation();
  const { q } = Route.useSearch();
  const navigate = Route.useNavigate();

  const term = q.trim();
  // The URL follows every keystroke; the request waits for a pause.
  const debounced = useDebouncedValue(term, 300);
  const searchTerm = term.length > 0 ? debounced : "";
  const waiting = term.length > 0 && searchTerm.length === 0;

  const { data, isPending, isError, refetch, fetchNextPage, hasNextPage, isFetchingNextPage } =
    useInfiniteQuery({
      ...echoListQuery({ search: searchTerm }),
      enabled: searchTerm.length > 0,
    });

  const sentinelRef = useRef<HTMLDivElement | null>(null);
  const inputRef = useRef<HTMLInputElement>(null);
  useSearchShortcut(inputRef);
  const echoes = data?.pages.flatMap((page) => page.items) ?? [];

  useEffect(() => {
    const node = sentinelRef.current;
    if (!node || !hasNextPage) return;

    const observer = new IntersectionObserver(
      (entries) => {
        if (entries.some((entry) => entry.isIntersecting) && !isFetchingNextPage) {
          void fetchNextPage();
        }
      },
      { rootMargin: "400px" },
    );

    observer.observe(node);
    return () => observer.disconnect();
  }, [fetchNextPage, hasNextPage, isFetchingNextPage]);

  return (
    <>
      <form
        role="search"
        className="border-b border-line p-4 sm:p-5"
        onSubmit={(event) => event.preventDefault()}
      >
        <label className="page-search flex h-11 items-center gap-2 border border-line px-4 focus-within:border-accent">
          <Search size={18} className="shrink-0 text-muted" aria-hidden="true" />
          <span className="sr-only">{t("search.title")}</span>
          <input
            ref={inputRef}
            type="search"
            enterKeyHint="search"
            autoComplete="off"
            value={q}
            aria-keyshortcuts="Meta+K Control+K"
            onChange={(event) =>
              void navigate({ search: { q: event.target.value }, replace: true })
            }
            onKeyDown={(event) => {
              if (event.key !== "Escape") return;
              if (q.length > 0) void navigate({ search: { q: "" }, replace: true });
              event.currentTarget.blur();
            }}
            placeholder={t("search.placeholder")}
            className="min-w-0 flex-1 bg-transparent text-[15px] outline-none placeholder:text-muted"
          />
          {q ? (
            <button
              type="button"
              className="-mr-2 shrink-0 p-2 text-muted transition-colors hover:text-ink"
              aria-label={t("search.clear")}
              title={t("search.clear")}
              onClick={() => void navigate({ search: { q: "" }, replace: true })}
            >
              <X size={15} aria-hidden="true" />
            </button>
          ) : null}
        </label>
      </form>

      {term.length === 0 ? (
        <EmptyState label={t("search.idle")} />
      ) : (
        <section className="flex flex-col" aria-busy={waiting || isPending}>
          {waiting || isPending ? (
            <>
              <EchoMinimalSkeleton />
              <EchoMinimalSkeleton />
              <EchoMinimalSkeleton />
            </>
          ) : isError ? (
            <div className="py-10 text-center text-sm text-muted">
              <p>{t("error.description")}</p>
              <button
                type="button"
                className="mt-3 rounded-control border border-line px-3 py-1.5 text-xs font-medium text-ink hover:border-line-strong"
                onClick={() => void refetch()}
              >
                {t("error.retry")}
              </button>
            </div>
          ) : echoes.length === 0 ? (
            <EmptyState label={t("search.noResults", { query: term })} />
          ) : (
            echoes.map((echo) => <EchoMinimalRow key={echo.id} echo={echo} />)
          )}
        </section>
      )}

      {hasNextPage ? <div ref={sentinelRef} className="h-1" aria-hidden="true" /> : null}

      {isFetchingNextPage ? (
        <p className="py-4 text-center text-xs text-muted">{t("common.loading")}</p>
      ) : null}
    </>
  );
}
