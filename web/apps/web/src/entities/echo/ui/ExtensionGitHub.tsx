import { GitFork, Star } from "lucide-react";
import type { ReactNode } from "react";
import { useTranslation } from "react-i18next";
import { parseGitHubRepo, useGitHubRepo } from "@/lib/github";
import { ExtensionShell } from "./extension/ExtensionShell";
import { httpUrl } from "./extension/urls";

export function GitHubExtension({ repoUrl }: { repoUrl: string }) {
  const { t, i18n } = useTranslation();
  const parsed = parseGitHubRepo(repoUrl);
  const repo = useGitHubRepo(repoUrl);
  const data = repo.data;
  const href = httpUrl(repoUrl);
  const fallbackName = parsed
    ? `${parsed.owner}/${parsed.repo}`
    : repoUrl.replace(/^https?:\/\/github\.com\//i, "").replace(/\/$/, "");
  const repoName = data?.name ?? parsed?.repo ?? fallbackName;

  return (
    <ExtensionShell
      icon={<GitFork />}
      label={t("echoCard.extension.github")}
      href={href}
    >
      {repo.isLoading ? (
        <div className="flex flex-col" aria-busy="true">
          <div className="flex items-start gap-md" aria-hidden="true">
            <span className="size-avatar shrink-0 rounded-pill bg-soft" />
            <span className="flex min-w-0 flex-1 flex-col gap-xs">
              <span className="block h-3 w-2/3 bg-soft" />
              <span className="block h-2.5 w-full bg-soft" />
              <span className="block h-2.5 w-3/4 bg-soft" />
            </span>
          </div>
          <div
            className="mt-md flex items-center gap-md border-t border-line pt-sm"
            aria-hidden="true"
          >
            <span className="block h-2.5 w-14 bg-soft" />
            <span className="block h-2.5 w-14 bg-soft" />
          </div>
          <span role="status" className="sr-only">
            {t("echoCard.extension.loading")}
          </span>
        </div>
      ) : (
        <div className="flex flex-col">
          <div className="flex items-start gap-md">
            <span className="flex size-avatar shrink-0 items-center justify-center overflow-hidden rounded-pill border border-line bg-soft text-muted">
              {data?.avatarUrl ? (
                <img
                  src={data.avatarUrl}
                  alt=""
                  loading="lazy"
                  decoding="async"
                  referrerPolicy="no-referrer"
                  className="size-full object-cover"
                />
              ) : (
                <GitFork className="size-4" aria-hidden="true" />
              )}
            </span>
            <div className="flex min-w-0 flex-1 flex-col gap-2xs">
              <p
                className="truncate text-compact leading-snug font-medium text-ink"
                dir="auto"
              >
                {parsed ? (
                  <>
                    <span className="font-normal text-muted">{parsed.owner}/</span>
                    {repoName}
                  </>
                ) : (
                  repoName
                )}
              </p>
              {data?.description ? (
                <p
                  className="line-clamp-2 text-meta leading-relaxed break-words text-ink-2"
                  dir="auto"
                >
                  {data.description}
                </p>
              ) : null}
            </div>
          </div>
          {data ? (
            <div className="mt-md flex items-center gap-md border-t border-line pt-sm text-meta text-muted">
              <RepoStat
                icon={<Star />}
                value={data.stars}
                label={t("echoCard.extension.stars", { count: data.stars })}
                locale={i18n.language}
              />
              <RepoStat
                icon={<GitFork />}
                value={data.forks}
                label={t("echoCard.extension.forks", { count: data.forks })}
                locale={i18n.language}
              />
            </div>
          ) : null}
        </div>
      )}
    </ExtensionShell>
  );
}

function RepoStat({
  icon,
  value,
  label,
  locale,
}: {
  icon: ReactNode;
  value: number;
  label: string;
  locale: string;
}) {
  return (
    <span className="inline-flex items-center gap-xs" title={label} aria-label={label}>
      <span className="text-muted [&_svg]:size-3.5" aria-hidden="true">
        {icon}
      </span>
      <span className="font-mono text-meta tabular-nums text-ink-2">
        {value.toLocaleString(locale)}
      </span>
    </span>
  );
}
