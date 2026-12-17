import { queryOptions, useQuery } from "@tanstack/react-query";

export interface GitHubRepo {
  name: string;
  description: string | null;
  avatarUrl: string;
  stars: number;
  forks: number;
}

const REPO_URL = /^https:\/\/github\.com\/([A-Za-z0-9_.-]+)\/([A-Za-z0-9_.-]+)\/?$/;

interface GitHubRepoResponse {
  name?: string;
  full_name?: string;
  description?: string | null;
  avatar_url?: string;
  stargazers_count?: number;
  forks_count?: number;
}

/** The owner and repository a canonical GitHub URL names, if it names one. */
export function parseGitHubRepo(repoUrl: string): { owner: string; repo: string } | null {
  const [, owner, repo] = REPO_URL.exec(repoUrl) ?? [];
  if (!owner || !repo) return null;
  return { owner, repo };
}

/**
 * Repository metadata for one card.
 *
 * GitHub's public API is CORS readable without a token; an anonymous client
 * gets 60 requests an hour. That budget is why the answer is cached for an hour
 * and never retried: a failing call should not spend the quota twice.
 */
export function githubRepoQuery(owner: string, repo: string) {
  return queryOptions({
    queryKey: ["github", "repo", owner, repo] as const,
    enabled: owner !== "" && repo !== "",
    staleTime: 60 * 60 * 1000,
    retry: false,
    queryFn: async ({ signal }): Promise<GitHubRepo> => {
      const response = await fetch(`https://api.github.com/repos/${owner}/${repo}`, {
        signal,
        headers: { Accept: "application/vnd.github+json" },
      });
      if (!response.ok) throw new Error(`github: ${response.status}`);

      const data = (await response.json()) as GitHubRepoResponse;
      return {
        name: data.name ?? data.full_name ?? `${owner}/${repo}`,
        description: data.description ?? null,
        avatarUrl: data.avatar_url ?? "",
        stars: data.stargazers_count ?? 0,
        forks: data.forks_count ?? 0,
      };
    },
  });
}

/** The repository behind a URL, or nothing when the URL is not a repository. */
export function useGitHubRepo(repoUrl: string | null) {
  const target = repoUrl ? parseGitHubRepo(repoUrl) : null;

  return useQuery(githubRepoQuery(target?.owner ?? "", target?.repo ?? ""));
}
