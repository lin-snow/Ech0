import { useInfiniteQuery, useQuery } from "@tanstack/react-query";
import { Badge } from "@ech0/ui/badge";
import { Button } from "@ech0/ui/button";
import { cn } from "@ech0/ui/cn";
import { Input } from "@ech0/ui/input";
import { Select } from "@ech0/ui/select";
import { Switch } from "@ech0/ui/switch";
import { useLayoutEffect, useMemo, useRef, useState } from "react";
import { Controller, useForm } from "react-hook-form";
import { useTranslation } from "react-i18next";
import type { Comment, CommentSettings, CommentStatus, SettingWithValue } from "@ech0/api-client";
import { errorMessageKey } from "@/api/errors";
import { SegmentedTabs } from "@/app/layouts/SegmentedTabs";
import {
  ApplyStatus,
  SettingsGroup,
  SettingsList,
  SettingsRow,
  SettingsSaveBar,
} from "@/components/admin/Settings";
import { UnsavedChangesDialog } from "@/components/admin/UnsavedChanges";
import { useUnsavedChanges } from "@/components/admin/useUnsavedChanges";
import { EmptyState } from "@/components/ui/Page";
import {
  adminCommentListQuery,
  commentEchoIndexQuery,
  useRemoveComment,
  useSetCommentPinned,
  useSetCommentStatus,
} from "@/features/adminComments/api";
import { settingQuery, useReconcileSetting, useUpdateSetting } from "@/features/settings/api";
import { changedFields } from "@/features/settings/model";
import { formatDateTime } from "@/lib/date";
import { ConfirmDialog } from "@/shared/ui/ConfirmDialog";

type CommentsTab = "settings" | "list";
type StatusFilter = "all" | CommentStatus;

const ALL_ECHOES = "all";

/** Comment rows arrive with a plain string; anything unknown reads as pending. */
function commentStatusOf(value: string | undefined): CommentStatus {
  return value === "approved" || value === "rejected" ? value : "pending";
}

const STATUS_TONE: Record<CommentStatus, "accent" | "success" | "danger"> = {
  pending: "accent",
  approved: "success",
  rejected: "danger",
};

const STATUS_LABEL: Record<
  CommentStatus,
  | "admin.comments.statuses.pending"
  | "admin.comments.statuses.approved"
  | "admin.comments.statuses.rejected"
> = {
  pending: "admin.comments.statuses.pending",
  approved: "admin.comments.statuses.approved",
  rejected: "admin.comments.statuses.rejected",
};

/** One line of an echo, so an article reads as text rather than an id. */
function echoText(content: string | undefined): string {
  return (content ?? "")
    .replace(/!\[[^\]]*\]\([^)]*\)/g, " ")
    .replace(/\[([^\]]*)\]\([^)]*\)/g, "$1")
    .replace(/^\s{0,3}(?:#{1,6}|>|[-*+])\s+/gm, "")
    .replace(/(\*\*|__)(.*?)\1/g, "$2")
    .replace(/(\*|_)(.*?)\1/g, "$2")
    .replace(/`([^`]*)`/g, "$1")
    .replace(/\s+/g, " ")
    .trim();
}

/**
 * Two independent surfaces share the admin tab: the site-wide comment policy
 * and the moderation list. Policy comes first; both stay mounted so switching
 * tabs keeps the filters, the fetched pages and half-typed policy edits intact.
 */
export function CommentsPage() {
  const { t } = useTranslation();
  const [tab, setTab] = useState<CommentsTab>("settings");
  const tabs = [
    { value: "settings" as const, label: t("admin.comments.tabs.settings") },
    { value: "list" as const, label: t("admin.comments.tabs.list") },
  ];

  return (
    <div className="flex flex-col gap-lg">
      <SegmentedTabs
        idPrefix="comments"
        label={t("admin.comments.title")}
        options={tabs}
        value={tab}
        onValueChange={setTab}
      />

      <div
        id="comments-panel-settings"
        role="tabpanel"
        aria-labelledby="comments-tab-settings"
        hidden={tab !== "settings"}
      >
        <SettingsPanel />
      </div>

      <div
        id="comments-panel-list"
        role="tabpanel"
        aria-labelledby="comments-tab-list"
        hidden={tab !== "list"}
      >
        <ListPanel />
      </div>
    </div>
  );
}

function ListPanel() {
  const { t } = useTranslation();
  const [status, setStatus] = useState<StatusFilter>("all");
  const [echoId, setEchoId] = useState<string | null>(null);
  const [draft, setDraft] = useState("");
  const [search, setSearch] = useState("");

  const echoIndex = useQuery(commentEchoIndexQuery);
  const echoLabels = useMemo(() => {
    const labels = new Map<string, string>();
    for (const echo of echoIndex.data ?? []) {
      labels.set(echo.id, echoText(echo.content));
    }
    return labels;
  }, [echoIndex.data]);

  const filters = {
    status: status === "all" ? undefined : status,
    echoId: echoId ?? undefined,
    search: search || undefined,
  };
  const query = useInfiniteQuery(adminCommentListQuery(filters));
  const comments = query.data?.pages.flatMap((page) => page.items) ?? [];
  const filtersActive = status !== "all" || echoId !== null || search !== "";

  const statusOptions = [
    { value: "all", label: t("admin.comments.filters.statusAll") },
    { value: "pending", label: t("admin.comments.filters.statusPending") },
    { value: "approved", label: t("admin.comments.filters.statusApproved") },
    { value: "rejected", label: t("admin.comments.filters.statusRejected") },
  ];

  const echoOptions = useMemo(() => {
    const options = [{ value: ALL_ECHOES, label: t("admin.comments.filters.echoAll") }];
    for (const [id, label] of echoLabels) {
      options.push({ value: id, label: label || t("admin.comments.list.echoEmpty") });
    }
    // A row can select an article outside the newest page; keep it selectable.
    if (echoId !== null && !echoLabels.has(echoId)) {
      options.push({
        value: echoId,
        label: t("admin.comments.filters.echoUnknown", { id: echoId.slice(0, 8) }),
      });
    }
    return options;
  }, [echoLabels, echoId, t]);

  return (
    <div className="flex flex-col gap-lg">
      <form
        className="flex flex-col gap-sm sm:flex-row sm:items-center"
        onSubmit={(event) => {
          event.preventDefault();
          setSearch(draft.trim());
        }}
      >
        <div className="flex min-w-0 flex-1 items-center gap-sm">
          <Input
            id="comments-search"
            type="search"
            autoComplete="off"
            className="min-w-0 flex-1"
            value={draft}
            aria-label={t("admin.comments.filters.search")}
            placeholder={t("admin.comments.filters.searchPlaceholder")}
            onChange={(event) => setDraft(event.target.value)}
          />
          <Button type="submit" variant="outline" size="md" className="shrink-0">
            {t("admin.comments.filters.searchAction")}
          </Button>
        </div>
        <div className="min-w-0 sm:w-44 sm:shrink-0">
          <Select
            aria-label={t("admin.comments.filters.echo")}
            value={echoId ?? ALL_ECHOES}
            onValueChange={(value) => setEchoId(value === ALL_ECHOES ? null : value)}
            options={echoOptions}
          />
        </div>
        <div className="min-w-0 sm:w-36 sm:shrink-0">
          <Select
            aria-label={t("admin.comments.filters.status")}
            value={status}
            onValueChange={(value) => setStatus(value as StatusFilter)}
            options={statusOptions}
          />
        </div>
      </form>

      {query.isPending ? (
        <div role="status">
          <EmptyState label={t("admin.comments.list.loading")} />
        </div>
      ) : null}

      {query.isError && !query.data ? (
        <div className="flex flex-col items-center gap-sm py-10">
          <p role="alert" className="text-sm text-danger">
            {t(errorMessageKey(query.error))}
          </p>
          <Button variant="outline" size="sm" onClick={() => void query.refetch()}>
            {t("admin.comments.list.retry")}
          </Button>
        </div>
      ) : null}

      {!query.isPending && (!query.isError || query.data) ? (
        comments.length === 0 ? (
          <EmptyState
            label={
              filtersActive ? t("admin.comments.list.noMatches") : t("admin.comments.list.empty")
            }
          />
        ) : (
          <>
            <ul className="divide-y divide-line overflow-hidden rounded-panel border border-line bg-surface">
              {comments.map((comment) => (
                <CommentRow
                  key={comment.id}
                  comment={comment}
                  echoLabel={comment.echoId ? echoLabels.get(comment.echoId) : undefined}
                  onFilterEcho={setEchoId}
                />
              ))}
            </ul>
            {query.hasNextPage ? (
              <div className="flex justify-center">
                <Button
                  type="button"
                  variant="outline"
                  size="sm"
                  disabled={query.isFetchingNextPage}
                  onClick={() => void query.fetchNextPage()}
                >
                  {query.isFetchingNextPage
                    ? t("admin.comments.list.loadingMore")
                    : t("admin.comments.list.loadMore")}
                </Button>
              </div>
            ) : null}
          </>
        )
      ) : null}
    </div>
  );
}

interface CommentRowProps {
  comment: Comment;
  /** The article's text when the recent-echo index knows it. */
  echoLabel?: string;
  onFilterEcho: (echoId: string) => void;
}

function CommentRow({ comment, echoLabel, onFilterEcho }: CommentRowProps) {
  const { t, i18n } = useTranslation();
  const [expanded, setExpanded] = useState(false);
  const [clamped, setClamped] = useState(false);
  const [confirming, setConfirming] = useState(false);
  const contentRef = useRef<HTMLParagraphElement>(null);
  const setStatus = useSetCommentStatus();
  const setPinned = useSetCommentPinned();
  const remove = useRemoveComment();

  const id = comment.id ?? "";
  const status = commentStatusOf(comment.moderation?.status);
  const content = comment.content ?? "";
  const name = comment.authorName?.trim() || t("admin.comments.list.anonymous");
  const email = comment.moderation?.authorEmail ?? "";
  const echoId = comment.echoId ?? "";
  const echoSlug = t("admin.comments.list.echo", { id: echoId.slice(0, 8) });
  const busy = setStatus.isPending || setPinned.isPending || remove.isPending;

  // Only text the clamp actually hides earns a toggle; measuring the element
  // keeps short comments free of a link that would reveal nothing.
  useLayoutEffect(() => {
    const element = contentRef.current;
    if (!element || expanded) {
      return;
    }
    const measure = () => setClamped(element.scrollHeight > element.clientHeight + 1);
    measure();
    const observer = new ResizeObserver(measure);
    observer.observe(element);
    return () => observer.disconnect();
  }, [content, expanded]);

  return (
    <li className="min-w-0 px-lg py-md">
      <div className="flex min-w-0 flex-wrap items-start justify-between gap-sm">
        <div className="min-w-0">
          <div className="flex min-w-0 flex-wrap items-center gap-sm">
            <span className="max-w-full truncate text-sm font-semibold text-ink">{name}</span>
            {email ? <span className="break-all text-[13px] text-muted">{email}</span> : null}
            {comment.pinned ? <Badge tone="accent">{t("admin.comments.list.pinned")}</Badge> : null}
          </div>
          <div className="mt-2xs flex min-w-0 flex-wrap items-center gap-sm text-[13px] text-muted">
            {comment.createTime ? (
              <time
                dateTime={comment.createTime}
                title={formatDateTime(comment.createTime, i18n.language)}
              >
                {formatDateTime(comment.createTime, i18n.language)}
              </time>
            ) : null}
            {comment.createTime && echoId ? <span aria-hidden>·</span> : null}
            {echoId ? (
              <Button
                type="button"
                variant="ghost"
                size="sm"
                title={echoLabel || echoSlug}
                className="h-6 max-w-[18rem] justify-start px-sm text-[13px] font-normal text-muted"
                onClick={() => onFilterEcho(echoId)}
              >
                <span className="min-w-0 truncate">
                  {echoLabel === undefined
                    ? echoSlug
                    : echoLabel || t("admin.comments.list.echoEmpty")}
                </span>
              </Button>
            ) : null}
          </div>
        </div>
        <Badge tone={STATUS_TONE[status]}>{t(STATUS_LABEL[status])}</Badge>
      </div>

      {content ? (
        <>
          <p
            ref={contentRef}
            className={cn(
              "mt-sm whitespace-pre-wrap break-words text-sm leading-relaxed text-ink-2",
              !expanded && "line-clamp-3",
            )}
          >
            {content}
          </p>
          {clamped || expanded ? (
            <Button
              type="button"
              variant="ghost"
              size="sm"
              className="mt-2xs h-6 px-0 text-xs font-medium text-accent hover:bg-transparent hover:text-accent-strong"
              aria-expanded={expanded}
              onClick={() => setExpanded((value) => !value)}
            >
              {expanded ? t("admin.comments.list.showLess") : t("admin.comments.list.showMore")}
            </Button>
          ) : null}
        </>
      ) : null}

      <div className="mt-sm flex flex-wrap items-center gap-sm border-t border-line pt-sm">
        {status !== "approved" ? (
          <Button
            type="button"
            variant="ghost"
            size="sm"
            disabled={busy}
            onClick={() => setStatus.mutate({ id, status: "approved", version: comment.version })}
          >
            {t("admin.comments.actions.approve")}
          </Button>
        ) : null}

        {status !== "rejected" ? (
          <Button
            type="button"
            variant="ghost"
            size="sm"
            disabled={busy}
            onClick={() => setStatus.mutate({ id, status: "rejected", version: comment.version })}
          >
            {t("admin.comments.actions.reject")}
          </Button>
        ) : null}

        <Button
          type="button"
          variant="ghost"
          size="sm"
          disabled={busy}
          onClick={() =>
            setPinned.mutate({ id, pinned: !comment.pinned, version: comment.version })
          }
        >
          {comment.pinned ? t("admin.comments.actions.unpin") : t("admin.comments.actions.pin")}
        </Button>

        <Button
          type="button"
          variant="ghost"
          size="sm"
          className="text-danger hover:bg-danger/10 hover:text-danger"
          disabled={busy}
          onClick={() => setConfirming(true)}
        >
          {t("admin.comments.actions.delete")}
        </Button>
      </div>

      <ConfirmDialog
        open={confirming}
        onOpenChange={setConfirming}
        title={t("admin.comments.actions.deleteTitle")}
        description={t("admin.comments.actions.deleteBody", { name })}
        cancelLabel={t("common.cancel")}
        confirmLabel={
          remove.isPending ? t("common.saving") : t("admin.comments.actions.deleteConfirm")
        }
        tone="danger"
        pending={remove.isPending}
        onConfirm={() => remove.mutate(id, { onSuccess: () => setConfirming(false) })}
      />
    </li>
  );
}

function SettingsPanel() {
  const { t } = useTranslation();
  const query = useQuery(settingQuery("setting.comment"));

  if (query.isPending) {
    return (
      <div role="status">
        <EmptyState label={t("common.loading")} />
      </div>
    );
  }

  if (query.isError) {
    return (
      <div className="flex flex-col items-center gap-sm py-10">
        <p role="alert" className="text-sm text-danger">
          {t(errorMessageKey(query.error))}
        </p>
        <Button variant="outline" size="sm" onClick={() => void query.refetch()}>
          {t("admin.comments.list.retry")}
        </Button>
      </div>
    );
  }

  return <CommentSettingsForm key={query.data.revision} setting={query.data} />;
}

interface CommentSettingsFormProps {
  setting: SettingWithValue<"setting.comment">;
}

function CommentSettingsForm({ setting }: CommentSettingsFormProps) {
  const { t } = useTranslation();
  const update = useUpdateSetting("setting.comment");
  const reconcile = useReconcileSetting("setting.comment");
  const form = useForm<CommentSettings>({
    defaultValues: setting.value,
    mode: "onSubmit",
  });
  const blocker = useUnsavedChanges(form.formState.isDirty);

  const onSubmit = form.handleSubmit(async (values) => {
    const patch = changedFields(
      values,
      form.formState.dirtyFields as Partial<Record<keyof CommentSettings, unknown>>,
    );
    if (Object.keys(patch).length === 0) return;

    try {
      await update.mutateAsync({ patch });
    } catch {
      // The mutation already surfaces the failure; the edits stay staged.
    }
  });

  return (
    <form onSubmit={onSubmit} noValidate className="flex flex-col gap-md">
      <ApplyStatus
        status={setting.status}
        applyError={setting.applyError}
        retrying={reconcile.isPending}
        onRetry={() => reconcile.mutate()}
      />

      <SettingsSaveBar
        dirty={form.formState.isDirty}
        pending={update.isPending}
        onDiscard={() => form.reset(setting.value)}
      />

      <SettingsGroup title={t("admin.comments.policy.title")}>
        <SettingsList>
          <SettingsRow
            label={t("admin.comments.policy.enabled.label")}
            description={t("admin.comments.policy.enabled.description")}
            htmlFor="comments-enabled"
          >
            <Controller
              control={form.control}
              name="enabled"
              render={({ field }) => (
                <Switch
                  id="comments-enabled"
                  checked={field.value}
                  onCheckedChange={field.onChange}
                />
              )}
            />
          </SettingsRow>

          <SettingsRow
            label={t("admin.comments.policy.requireApproval.label")}
            description={t("admin.comments.policy.requireApproval.description")}
            htmlFor="comments-require-approval"
          >
            <Controller
              control={form.control}
              name="requireApproval"
              render={({ field }) => (
                <Switch
                  id="comments-require-approval"
                  checked={field.value}
                  onCheckedChange={field.onChange}
                />
              )}
            />
          </SettingsRow>
        </SettingsList>
      </SettingsGroup>

      <UnsavedChangesDialog blocker={blocker} />
    </form>
  );
}
