import { ArrowUpRight, GitFork, Star } from "lucide-react";
import type { ReactNode } from "react";
import { useTranslation } from "react-i18next";
import { cn } from "@ech0/ui/cn";
import { parseGitHubRepo, useGitHubRepo } from "@/lib/github";
import { ExtensionTile, extensionFrameClass } from "./extension/ExtensionShell";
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

  const frameClass = cn(
    extensionFrameClass,
    "flex-col gap-sm p-md",
    href &&
      "group hover:border-line-strong hover:bg-soft/30 focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-ink",
  );

  const content = repo.isLoading ? (
    <div className="flex items-center gap-md" aria-busy="true">
      <span aria-hidden="true" className="size-10 shrink-0 bg-soft" />
      <span aria-hidden="true" className="flex min-w-0 flex-1 flex-col gap-xs">
        <span className="block h-3 w-1/2 bg-soft" />
        <span className="block h-2.5 w-full bg-soft" />
        <span className="block h-2.5 w-3/4 bg-soft" />
      </span>
      <span role="status" className="sr-only">
        {t("echoCard.extension.loading")}
      </span>
    </div>
  ) : (
    <div className="flex items-start gap-md">
      <ExtensionTile>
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
          <GitFork />
        )}
      </ExtensionTile>
      <div className="flex min-w-0 flex-1 flex-col gap-2xs">
        <div className="flex items-start gap-sm">
          <p
            className="min-w-0 flex-1 truncate text-compact leading-snug font-medium text-ink"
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
          {href ? (
            <ArrowUpRight
              aria-hidden="true"
              className="-mt-0.5 ms-auto size-4 shrink-0 text-muted transition-colors group-hover:text-ink"
            />
          ) : null}
        </div>
        {data?.description ? (
          <p className="line-clamp-2 text-meta leading-relaxed break-words text-ink-2" dir="auto">
            {data.description}
          </p>
        ) : null}
        {data ? (
          <div className="mt-1 flex items-center gap-md text-meta text-muted">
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
    </div>
  );

  if (!href) {
    return <div className={frameClass}>{content}</div>;
  }

  return (
    <a href={href} target="_blank" rel="noreferrer noopener" className={frameClass}>
      {content}
    </a>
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
