import { useInfiniteQuery } from "@tanstack/react-query";
import { useEffect, useRef } from "react";
import { useTranslation } from "react-i18next";
import { api } from "@/api/client";
import { errorMessageKey } from "@/api/errors";
import { useSession } from "@/api/session";
import { EmptyState } from "@/components/ui/Page";
import { EchoFeedRow, EchoSkeleton, echoListQuery } from "@/entities/echo";
import { Avatar } from "@/shared/ui/Avatar";

/**
 * A member's public reading surface inside the side sheet: identity header,
 * then the same timeline rows as every other feed.
 */
export function ProfilePage({ username }: { username: string }) {
  const { t } = useTranslation();
  const session = useSession().data ?? null;
  const { data, isPending, isError, error, refetch, fetchNextPage, hasNextPage, isFetchingNextPage } =
    useInfiniteQuery(echoListQuery({ authorUsername: username }));

  const echoes = data?.pages.flatMap((page) => page.items) ?? [];
  const firstAuthor = echoes[0]?.author;
  const normalized = username.trim().toLowerCase();
  const self =
    session && session.user.username.trim().toLowerCase() === normalized ? session : null;
  const handle = self ? self.user.username : firstAuthor?.username || username.trim();
  const displayName = self
    ? self.user.nickname || self.user.username
    : firstAuthor?.displayName || handle;
  const avatarUrl = self
    ? self.user.avatarFileId
      ? api.files.contentURL(self.user.avatarFileId)
      : ""
    : firstAuthor?.avatarUrl ?? "";

  const sentinelRef = useRef<HTMLDivElement | null>(null);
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
    <div className="sheet__body profile-body x-scrollbar">
      <header className="flex items-start gap-lg">
        {isPending ? (
          <div className="flex w-full items-start gap-lg" aria-hidden="true">
            <div className="size-20 shrink-0 rounded-pill bg-soft" />
            <div className="flex min-w-0 flex-1 flex-col gap-sm pt-1">
              <div className="h-6 w-40 max-w-full rounded-full bg-soft" />
              <div className="h-3 w-24 rounded-full bg-soft" />
            </div>
          </div>
        ) : (
          <>
            <Avatar name={displayName} src={avatarUrl} className="size-20 shrink-0" />
            <div className="min-w-0 flex-1 pt-1">
              <h2 className="text-2xl font-semibold leading-tight tracking-title text-ink wrap-anywhere">
                {displayName}
              </h2>
              <p className="mt-xs text-sm text-muted wrap-anywhere">@{handle}</p>
            </div>
          </>
        )}
      </header>

      <div className="mt-xl flex gap-8 border-b border-line px-1">
        <span className="-mb-px border-b-2 border-ink px-0.5 pb-2.5 text-sm font-semibold tracking-ui text-ink">
          {t("profile.echoes")}
        </span>
      </div>

      <section
        className="profile-feed"
        aria-busy={isPending}
        aria-label={t("profile.echoes")}
      >
        {isPending ? (
          <>
            <EchoSkeleton />
            <EchoSkeleton />
            <EchoSkeleton />
          </>
        ) : isError ? (
          <div className="py-10 text-center text-sm text-muted">
            <p>{t(errorMessageKey(error))}</p>
            <button
              type="button"
              className="mt-3 rounded-control border border-line px-3 py-1.5 text-xs font-medium text-ink hover:border-line-strong"
              onClick={() => void refetch()}
            >
              {t("error.retry")}
            </button>
          </div>
        ) : echoes.length === 0 ? (
          <EmptyState label={t("profile.empty")} />
        ) : (
          echoes.map((echo, index) => (
            <EchoFeedRow key={echo.id} echo={echo} priority={index < 2} />
          ))
        )}
      </section>

      {hasNextPage ? <div ref={sentinelRef} className="h-1" aria-hidden="true" /> : null}

      {isFetchingNextPage ? (
        <p className="py-4 text-center text-xs text-muted">{t("common.loading")}</p>
      ) : null}
    </div>
  );
}
