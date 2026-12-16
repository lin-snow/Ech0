import { useQuery } from "@tanstack/react-query";
import type { Webhook } from "@ech0/api-client";
import { Badge } from "@ech0/ui/badge";
import { Button } from "@ech0/ui/button";
import { cn } from "@ech0/ui/cn";
import {
  Dialog,
  DialogClose,
  DialogContent,
  DialogDescription,
  DialogTitle,
} from "@ech0/ui/dialog";
import { Checkbox } from "@ech0/ui/checkbox";
import { Field, FieldError, FieldLabel } from "@ech0/ui/field";
import { Input } from "@ech0/ui/input";
import { Switch } from "@ech0/ui/switch";
import { Check, Copy } from "lucide-react";
import { type ReactNode, useState } from "react";
import { useTranslation } from "react-i18next";
import { errorMessageKey } from "@/api/errors";
import { SegmentedTabs } from "@/app/layouts/SegmentedTabs";
import { SettingsRow } from "@/components/admin/Settings";
import { EmptyState, Section } from "@/components/ui/Page";
import {
  useCreateWebhook,
  useDeleteWebhook,
  useRotateWebhookSecret,
  useTestWebhook,
  useUpdateWebhook,
  webhooksQuery,
  type CreateWebhookOutcome,
  type WebhookInput,
  type WebhookTestResult,
} from "@/features/adminWebhooks/api";
import { formatDateTime, formatRelativeTime } from "@/lib/date";
import { toast } from "@/lib/toast";
import { ConfirmDialog } from "@/shared/ui/ConfirmDialog";

/** Wire values are the API's event catalog; labels live in the locale module. */
const EVENT_CATALOG = [
  "echo.created",
  "echo.updated",
  "echo.deleted",
  "comment.created",
  "comment.status.updated",
  "comment.deleted",
] as const;

type WebhookEvent = (typeof EVENT_CATALOG)[number];

const EVENT_LABEL_KEYS = {
  "echo.created": "admin.webhooks.events.echoCreated",
  "echo.updated": "admin.webhooks.events.echoUpdated",
  "echo.deleted": "admin.webhooks.events.echoDeleted",
  "comment.created": "admin.webhooks.events.commentCreated",
  "comment.status.updated": "admin.webhooks.events.commentStatusUpdated",
  "comment.deleted": "admin.webhooks.events.commentDeleted",
} as const;

type EventLabelKey = (typeof EVENT_LABEL_KEYS)[WebhookEvent];

/** A stored event might be newer than this build; fall back to the raw name. */
function eventLabelKey(event: string): EventLabelKey | undefined {
  return (EVENT_LABEL_KEYS as Record<string, EventLabelKey | undefined>)[event];
}

function isHttpURL(value: string): boolean {
  try {
    const parsed = new URL(value);
    return (parsed.protocol === "http:" || parsed.protocol === "https:") && parsed.hostname !== "";
  } catch {
    return false;
  }
}

interface SecretNotice {
  label: string;
  secret: string;
}

type WebhookTab = "manage" | "deliveries";

/** Column template shared by the list header and every row. */
const ROW_GRID =
  "lg:grid lg:grid-cols-[minmax(0,1.1fr)_minmax(0,1.3fr)_minmax(0,1.1fr)_6.5rem_9rem_auto] lg:items-start lg:gap-md";

/** Outbound endpoints, their one-time secrets, and what the last attempt did. */
export function WebhooksPage() {
  const { t } = useTranslation();
  const query = useQuery(webhooksQuery());
  const [tab, setTab] = useState<WebhookTab>("manage");

  const [editing, setEditing] = useState<Webhook | null>(null);
  const [secret, setSecret] = useState<SecretNotice | null>(null);
  const [rotating, setRotating] = useState<Webhook | null>(null);
  const [deleting, setDeleting] = useState<Webhook | null>(null);

  const rotate = useRotateWebhookSecret();
  const remove = useDeleteWebhook();

  const items = query.data?.items ?? [];

  return (
    <div className="flex flex-col gap-lg">
      <SegmentedTabs
        idPrefix="webhooks"
        label={t("admin.webhooks.title")}
        options={[
          { value: "manage", label: t("admin.webhooks.tabs.manage") },
          { value: "deliveries", label: t("admin.webhooks.tabs.deliveries") },
        ]}
        value={tab}
        onValueChange={setTab}
      />

      <div
        id="webhooks-panel-manage"
        role="tabpanel"
        aria-labelledby="webhooks-tab-manage"
        hidden={tab !== "manage"}
        className="flex flex-col gap-lg"
      >
        <Section
          title={t("admin.webhooks.form.createTitle")}
          description={t("admin.webhooks.form.createDescription")}
        >
          <WebhookForm
            key="create"
            onSaved={(outcome) => {
              if (outcome) setSecret({ label: outcome.webhook.label, secret: outcome.secret });
            }}
          />
        </Section>

        <Section
          title={t("admin.webhooks.list.title")}
          description={t("admin.webhooks.list.description")}
        >
          {query.isPending ? (
            <p role="status" className="px-lg py-10 text-center text-[0.8125rem] text-muted">
              {t("common.loading")}
            </p>
          ) : query.isError ? (
            <div className="flex flex-col items-center gap-sm px-lg py-10">
              <p role="alert" className="text-sm text-danger">
                {t(errorMessageKey(query.error))}
              </p>
              <Button variant="outline" size="sm" onClick={() => void query.refetch()}>
                {t("error.retry")}
              </Button>
            </div>
          ) : items.length === 0 ? (
            <EmptyState label={t("admin.webhooks.empty")} />
          ) : (
            <>
              <div
                aria-hidden="true"
                className={cn(
                  "hidden border-b border-line px-lg py-sm text-xs text-muted",
                  ROW_GRID,
                )}
              >
                <span>{t("admin.webhooks.list.columns.name")}</span>
                <span>{t("admin.webhooks.list.columns.url")}</span>
                <span>{t("admin.webhooks.list.columns.events")}</span>
                <span>{t("admin.webhooks.list.columns.enabled")}</span>
                <span>{t("admin.webhooks.list.columns.lastDelivery")}</span>
                <span className="text-end">{t("admin.webhooks.list.columns.actions")}</span>
              </div>
              <ul className="divide-y divide-line">
                {items.map((webhook) => (
                  <WebhookRow
                    key={webhook.id}
                    webhook={webhook}
                    onEdit={() => setEditing(webhook)}
                    onRotate={() => setRotating(webhook)}
                    onDelete={() => setDeleting(webhook)}
                  />
                ))}
              </ul>
            </>
          )}
          <p className="border-t border-line px-lg py-sm text-xs leading-relaxed text-muted">
            {t("admin.webhooks.visibility")}
          </p>
        </Section>
      </div>

      <div
        id="webhooks-panel-deliveries"
        role="tabpanel"
        aria-labelledby="webhooks-tab-deliveries"
        hidden={tab !== "deliveries"}
      >
        <DeliveriesPanel
          webhooks={items}
          pending={query.isPending}
          error={query.isError ? t(errorMessageKey(query.error)) : null}
          onRetry={() => void query.refetch()}
        />
      </div>

      <ConfirmDialog
        open={rotating !== null}
        onOpenChange={(open) => {
          if (!open && !rotate.isPending) setRotating(null);
        }}
        title={t("admin.webhooks.rotate.title")}
        description={t("admin.webhooks.rotate.description")}
        cancelLabel={t("common.cancel")}
        confirmLabel={
          rotate.isPending ? t("admin.webhooks.rotate.pending") : t("admin.webhooks.rotate.confirm")
        }
        pending={rotate.isPending}
        onConfirm={() => {
          if (!rotating) return;
          void (async () => {
            try {
              const nextSecret = await rotate.mutateAsync(rotating.id);
              setSecret({ label: rotating.label, secret: nextSecret });
              setRotating(null);
            } catch {
              // The mutation toast reports the failure; keep the confirmation open.
            }
          })();
        }}
      />

      <ConfirmDialog
        open={deleting !== null}
        onOpenChange={(open) => {
          if (!open && !remove.isPending) setDeleting(null);
        }}
        title={t("admin.webhooks.delete.title")}
        description={t("admin.webhooks.delete.description")}
        cancelLabel={t("common.cancel")}
        confirmLabel={
          remove.isPending ? t("admin.webhooks.delete.pending") : t("admin.webhooks.delete.confirm")
        }
        tone="danger"
        pending={remove.isPending}
        onConfirm={() => {
          if (!deleting) return;
          void (async () => {
            try {
              await remove.mutateAsync(deleting.id);
              setDeleting(null);
            } catch {
              // The mutation toast reports the failure; keep the confirmation open.
            }
          })();
        }}
      />

      <WebhookEditDialog
        webhook={editing}
        onClose={() => setEditing(null)}
        onSaved={() => setEditing(null)}
      />

      <SecretDialog
        key={secret?.secret ?? "none"}
        notice={secret}
        onClose={() => setSecret(null)}
      />
    </div>
  );
}

interface DeliveriesPanelProps {
  webhooks: Webhook[];
  pending: boolean;
  error: string | null;
  onRetry: () => void;
}

/**
 * The delivery surface this build can actually answer for: one last attempt
 * per endpoint. Per-attempt history is not recorded by the API yet, and the
 * panel says so instead of implying records that do not exist.
 */
function DeliveriesPanel({ webhooks, pending, error, onRetry }: DeliveriesPanelProps) {
  const { t, i18n } = useTranslation();
  const attempted = webhooks.filter((webhook) => webhook.lastAttemptTime);

  return (
    <Section description={t("admin.webhooks.deliveries.description")}>
      {pending ? (
        <p role="status" className="px-lg py-10 text-center text-[0.8125rem] text-muted">
          {t("common.loading")}
        </p>
      ) : error ? (
        <div className="flex flex-col items-center gap-sm px-lg py-10">
          <p role="alert" className="text-sm text-danger">
            {error}
          </p>
          <Button variant="outline" size="sm" onClick={onRetry}>
            {t("error.retry")}
          </Button>
        </div>
      ) : attempted.length === 0 ? (
        <EmptyState label={t("admin.webhooks.deliveries.empty")} />
      ) : (
        <>
          <div className="hidden border-b border-line px-lg py-sm text-xs text-muted sm:grid sm:grid-cols-[minmax(0,1fr)_minmax(0,1fr)_9rem] sm:gap-md">
            <span>{t("admin.webhooks.deliveries.columns.name")}</span>
            <span>{t("admin.webhooks.deliveries.columns.time")}</span>
            <span>{t("admin.webhooks.deliveries.columns.result")}</span>
          </div>
          <ul className="divide-y divide-line">
            {attempted.map((webhook) => {
              const status = webhook.lastStatusCode;
              const ok = status >= 200 && status < 300;
              return (
                <li
                  key={webhook.id}
                  className="flex flex-col gap-xs px-lg py-md sm:grid sm:grid-cols-[minmax(0,1fr)_minmax(0,1fr)_9rem] sm:items-baseline sm:gap-md"
                >
                  <span className="min-w-0 break-words text-sm font-medium text-ink">
                    {webhook.label}
                  </span>
                  <time
                    className="text-xs text-muted"
                    dateTime={webhook.lastAttemptTime}
                    title={formatDateTime(webhook.lastAttemptTime, i18n.language)}
                  >
                    {formatRelativeTime(webhook.lastAttemptTime, i18n.language)}
                  </time>
                  <span
                    className={cn("text-xs leading-relaxed", ok ? "text-success" : "text-danger")}
                  >
                    {ok
                      ? t("admin.webhooks.list.statusOk", { status })
                      : status > 0
                        ? t("admin.webhooks.list.statusFailed", { status })
                        : t("admin.webhooks.list.statusNoResponse")}
                  </span>
                </li>
              );
            })}
          </ul>
        </>
      )}
      <p className="border-t border-line px-lg py-sm text-xs leading-relaxed text-muted">
        {t("admin.webhooks.deliveries.gap")}
      </p>
    </Section>
  );
}

interface WebhookRowProps {
  webhook: Webhook;
  onEdit: () => void;
  onRotate: () => void;
  onDelete: () => void;
}

function WebhookRow({ webhook, onEdit, onRotate, onDelete }: WebhookRowProps) {
  const { t, i18n } = useTranslation();
  const update = useUpdateWebhook();
  const test = useTestWebhook();
  const [result, setResult] = useState<WebhookTestResult | null>(null);

  const status = webhook.lastStatusCode;
  const ok = status >= 200 && status < 300;
  const attempted = status > 0 || Boolean(webhook.lastAttemptTime);

  /** A full replacement: preserve every stored field, change only `enabled`. */
  const toggle = (enabled: boolean) => {
    update.mutate({
      id: webhook.id,
      input: {
        label: webhook.label,
        url: webhook.url,
        events: webhook.events,
        enabled,
      },
    });
  };

  const runTest = async () => {
    setResult(null);
    try {
      setResult(await test.mutateAsync(webhook.id));
    } catch {
      // The mutation toast reports the failure.
    }
  };

  return (
    <li className={cn("flex flex-col gap-sm px-lg py-md", ROW_GRID)}>
      <p className="min-w-0 break-words text-sm font-medium text-ink">{webhook.label}</p>
      <p className="min-w-0 break-all font-mono text-xs leading-relaxed text-ink-2">
        {webhook.url}
      </p>
      <div className="flex min-w-0 flex-wrap gap-xs">
        {webhook.events.length === 0 ? (
          <Badge tone="accent">{t("admin.webhooks.events.all")}</Badge>
        ) : (
          webhook.events.map((event) => {
            const labelKey = eventLabelKey(event);
            return (
              <Badge key={event} tone="neutral">
                {labelKey ? t(labelKey) : event}
              </Badge>
            );
          })
        )}
      </div>
      <div className="flex items-center gap-xs">
        <Switch
          checked={webhook.enabled}
          onCheckedChange={toggle}
          disabled={update.isPending}
          aria-label={
            webhook.enabled ? t("admin.webhooks.list.disable") : t("admin.webhooks.list.enable")
          }
        />
        <span className="text-xs text-muted">
          {webhook.enabled ? t("admin.webhooks.list.enabled") : t("admin.webhooks.list.disabled")}
        </span>
      </div>
      <div className="flex min-w-0 flex-col gap-2xs text-xs leading-relaxed">
        {webhook.lastAttemptTime ? (
          <time
            className="text-ink-2"
            dateTime={webhook.lastAttemptTime}
            title={formatDateTime(webhook.lastAttemptTime, i18n.language)}
          >
            {formatRelativeTime(webhook.lastAttemptTime, i18n.language)}
          </time>
        ) : (
          <span className="text-muted">{t("admin.webhooks.list.neverDelivered")}</span>
        )}
        {attempted ? (
          <span className={ok ? "text-success" : "text-danger"}>
            {ok
              ? t("admin.webhooks.list.statusOk", { status })
              : status > 0
                ? t("admin.webhooks.list.statusFailed", { status })
                : t("admin.webhooks.list.statusNoResponse")}
          </span>
        ) : null}
        {attempted && !ok && webhook.lastErrorMessage ? (
          <span className="break-words text-danger">
            {t("admin.webhooks.list.lastError", { error: webhook.lastErrorMessage })}
          </span>
        ) : null}
      </div>
      <div className="flex flex-wrap items-center gap-xs lg:justify-end">
        <Button variant="ghost" size="sm" onClick={onEdit}>
          {t("admin.webhooks.list.edit")}
        </Button>
        <Button variant="ghost" size="sm" disabled={test.isPending} onClick={() => void runTest()}>
          {test.isPending ? t("admin.webhooks.list.testing") : t("admin.webhooks.list.test")}
        </Button>
        <Button variant="ghost" size="sm" onClick={onRotate}>
          {t("admin.webhooks.list.rotate")}
        </Button>
        <Button variant="ghost" size="sm" className="text-danger" onClick={onDelete}>
          {t("admin.webhooks.list.delete")}
        </Button>
      </div>
      {result ? (
        <div
          role="status"
          className="flex flex-col gap-2xs border border-line px-sm py-xs text-xs leading-relaxed text-ink-2 lg:col-span-6"
        >
          <p className={result.ok ? "text-success" : "text-danger"}>
            {result.ok
              ? result.latencyMs !== undefined
                ? t("admin.webhooks.test.successWithLatency", {
                    status: result.statusCode,
                    latency: result.latencyMs,
                  })
                : t("admin.webhooks.test.success", { status: result.statusCode })
              : result.statusCode > 0
                ? t("admin.webhooks.test.failure", { status: result.statusCode })
                : t("admin.webhooks.test.failureNoStatus")}
          </p>
          {result.error ? (
            <p className="break-words">{t("admin.webhooks.test.error", { error: result.error })}</p>
          ) : null}
        </div>
      ) : null}
    </li>
  );
}

interface WebhookFormProps {
  webhook?: Webhook;
  editing?: boolean;
  /** Dialog title and description, rendered above the fields. */
  header?: ReactNode;
  /** Extra classes for the form shell, such as a dialog's padding reset. */
  className?: string;
  onCancel?: () => void;
  /** `outcome` is present only on create, because only create returns a secret. */
  onSaved: (outcome?: CreateWebhookOutcome) => void;
}

function WebhookForm({
  webhook,
  editing = false,
  header,
  className,
  onCancel,
  onSaved,
}: WebhookFormProps) {
  const { t } = useTranslation();
  const create = useCreateWebhook();
  const update = useUpdateWebhook();

  const [label, setLabel] = useState(webhook?.label ?? "");
  const [url, setUrl] = useState(webhook?.url ?? "");
  const [events, setEvents] = useState<string[]>(webhook?.events ?? []);
  const [enabled, setEnabled] = useState(webhook?.enabled ?? true);
  const [errors, setErrors] = useState<{ label?: string; url?: string }>({});

  const pending = create.isPending || update.isPending;

  const toggleEvent = (event: WebhookEvent, checked: boolean) => {
    setEvents((current) =>
      checked ? [...current, event] : current.filter((item) => item !== event),
    );
  };

  const submit = async () => {
    const nextErrors: { label?: string; url?: string } = {};
    const nextLabel = label.trim();
    const nextURL = url.trim();

    if (!nextLabel) nextErrors.label = t("admin.webhooks.form.labelRequired");
    if (!nextURL) nextErrors.url = t("admin.webhooks.form.urlRequired");
    else if (!isHttpURL(nextURL)) nextErrors.url = t("admin.webhooks.form.urlInvalid");

    setErrors(nextErrors);
    if (nextErrors.label || nextErrors.url) return;

    // Keep stored events this build cannot render; they are not the user's to lose.
    const selected = EVENT_CATALOG.filter((event) => events.includes(event));
    const unknown = editing
      ? (webhook?.events ?? []).filter((event) => !EVENT_CATALOG.some((known) => known === event))
      : [];

    const input: WebhookInput = {
      label: nextLabel,
      url: nextURL,
      events: [...selected, ...unknown],
      enabled,
    };

    try {
      if (editing && webhook) {
        await update.mutateAsync({ id: webhook.id, input });
        onSaved();
      } else {
        onSaved(await create.mutateAsync(input));
      }
    } catch {
      // The mutation toast reports the failure; keep the form as it is.
    }
  };

  return (
    <form
      className={cn("divide-y divide-line", className)}
      noValidate
      onSubmit={(event) => {
        event.preventDefault();
        void submit();
      }}
    >
      {header ? <header className="flex flex-col gap-2xs px-lg pt-md">{header}</header> : null}

      <SettingsRow
        label={t("admin.webhooks.form.label")}
        description={t("admin.webhooks.form.labelHint")}
        htmlFor="webhook-label"
      >
        <Field invalid={Boolean(errors.label)}>
          <Input
            id="webhook-label"
            placeholder={t("admin.webhooks.form.labelPlaceholder")}
            value={label}
            autoComplete="off"
            onChange={(event) => setLabel(event.target.value)}
          />
          {errors.label ? <FieldError>{errors.label}</FieldError> : null}
        </Field>
      </SettingsRow>

      <SettingsRow
        label={t("admin.webhooks.form.url")}
        description={t("admin.webhooks.form.urlHint")}
        htmlFor="webhook-url"
      >
        <Field invalid={Boolean(errors.url)}>
          <Input
            id="webhook-url"
            type="url"
            inputMode="url"
            placeholder={t("admin.webhooks.form.urlPlaceholder")}
            value={url}
            autoComplete="url"
            onChange={(event) => setUrl(event.target.value)}
          />
          {errors.url ? <FieldError>{errors.url}</FieldError> : null}
        </Field>
      </SettingsRow>

      <SettingsRow
        label={t("admin.webhooks.form.events")}
        description={t("admin.webhooks.form.eventsHint")}
        orientation="stacked"
      >
        <fieldset className="grid gap-sm sm:grid-cols-2 lg:grid-cols-3">
          <legend className="sr-only">{t("admin.webhooks.form.events")}</legend>
          {EVENT_CATALOG.map((event) => (
            <label
              key={event}
              className="flex items-start gap-sm text-[0.8125rem] leading-relaxed text-ink"
            >
              <Checkbox
                className="mt-0.5"
                checked={events.includes(event)}
                onCheckedChange={(checked) => toggleEvent(event, checked)}
              />
              <span className="min-w-0">
                <span className="block">{t(EVENT_LABEL_KEYS[event])}</span>
                <span className="block break-all font-mono text-xs text-muted">{event}</span>
              </span>
            </label>
          ))}
        </fieldset>
      </SettingsRow>

      <SettingsRow
        label={t("admin.webhooks.form.secret")}
        description={t("admin.webhooks.form.secretHint")}
        orientation="stacked"
      >
        <p className="text-xs leading-relaxed text-ink-2">
          {editing && webhook
            ? t("admin.webhooks.form.secretEdit")
            : t("admin.webhooks.form.secretValue")}
        </p>
      </SettingsRow>

      <SettingsRow
        label={t("admin.webhooks.form.enabled")}
        description={t("admin.webhooks.form.enabledHint")}
        align="end"
      >
        <Switch
          id="webhook-enabled"
          checked={enabled}
          onCheckedChange={setEnabled}
          aria-label={t("admin.webhooks.form.enabled")}
        />
      </SettingsRow>

      <div className="flex justify-end gap-sm px-lg py-md">
        {editing ? (
          <Button type="button" variant="outline" size="sm" disabled={pending} onClick={onCancel}>
            {t("admin.webhooks.form.cancel")}
          </Button>
        ) : null}
        <Button type="submit" size="sm" disabled={pending}>
          {pending
            ? t("admin.webhooks.form.submitting")
            : editing
              ? t("admin.webhooks.form.save")
              : t("admin.webhooks.form.create")}
        </Button>
      </div>
    </form>
  );
}

interface WebhookEditDialogProps {
  webhook: Webhook | null;
  onClose: () => void;
  onSaved: () => void;
}

/** Editing a destination is a form of its own, not a mode of the add card. */
function WebhookEditDialog({ webhook, onClose, onSaved }: WebhookEditDialogProps) {
  const { t } = useTranslation();

  return (
    <Dialog
      open={webhook !== null}
      onOpenChange={(open) => {
        if (!open) onClose();
      }}
    >
      <DialogContent className="max-w-[40rem] p-0">
        {webhook ? (
          <WebhookForm
            key={webhook.id}
            webhook={webhook}
            editing
            header={
              <>
                <DialogTitle>{t("admin.webhooks.form.editTitle")}</DialogTitle>
                <DialogDescription>{t("admin.webhooks.form.editDescription")}</DialogDescription>
              </>
            }
            onCancel={onClose}
            onSaved={onSaved}
          />
        ) : null}
      </DialogContent>
    </Dialog>
  );
}

interface SecretDialogProps {
  notice: SecretNotice | null;
  onClose: () => void;
}

/** The only moment the plaintext secret exists in the browser. */
function SecretDialog({ notice, onClose }: SecretDialogProps) {
  const { t } = useTranslation();
  const [copied, setCopied] = useState(false);
  const value = notice?.secret ?? "";

  const copy = async () => {
    try {
      if (!navigator.clipboard?.writeText) throw new Error("clipboard unavailable");
      await navigator.clipboard.writeText(value);
      setCopied(true);
      toast.success(t("admin.webhooks.secret.copied"));
      window.setTimeout(() => setCopied(false), 1600);
    } catch {
      toast.error(t("error.title"), t("admin.webhooks.secret.copyFailed"));
    }
  };

  return (
    <Dialog
      open={notice !== null}
      onOpenChange={(open) => {
        if (!open) {
          setCopied(false);
          onClose();
        }
      }}
    >
      <DialogContent>
        <DialogTitle>{t("admin.webhooks.secret.title")}</DialogTitle>
        <DialogDescription>
          {notice ? `${notice.label} — ` : ""}
          {t("admin.webhooks.secret.description")}
        </DialogDescription>

        <Field className="gap-sm">
          <FieldLabel htmlFor="webhook-secret">{t("admin.webhooks.secret.label")}</FieldLabel>
          <div className="flex flex-col gap-sm sm:flex-row">
            <Input
              id="webhook-secret"
              readOnly
              value={value}
              className="font-mono text-xs"
              onFocus={(event) => event.currentTarget.select()}
            />
            <Button
              type="button"
              variant="outline"
              size="sm"
              className="sm:shrink-0"
              onClick={() => void copy()}
            >
              {copied ? (
                <Check size={14} aria-hidden="true" />
              ) : (
                <Copy size={14} aria-hidden="true" />
              )}
              <span>
                {copied ? t("admin.webhooks.secret.copied") : t("admin.webhooks.secret.copy")}
              </span>
            </Button>
          </div>
        </Field>

        <p className="border border-line px-sm py-xs text-xs leading-relaxed text-ink-2">
          {t("admin.webhooks.secret.warning")}
        </p>

        <div className="flex justify-end">
          <DialogClose render={<Button type="button" size="sm" />}>
            {t("admin.webhooks.secret.done")}
          </DialogClose>
        </div>
      </DialogContent>
    </Dialog>
  );
}
