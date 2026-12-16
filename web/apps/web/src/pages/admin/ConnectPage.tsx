import { Badge } from "@ech0/ui/badge";
import { Button } from "@ech0/ui/button";
import { cn } from "@ech0/ui/cn";
import { Field, FieldError } from "@ech0/ui/field";
import { Input } from "@ech0/ui/input";
import { useQuery } from "@tanstack/react-query";
import { Check, Copy } from "lucide-react";
import { useState, type FormEvent } from "react";
import { useTranslation } from "react-i18next";
import { errorMessageKey } from "@/api/errors";
import { SegmentedTabs } from "@/app/layouts/SegmentedTabs";
import { SettingsRow } from "@/components/admin/Settings";
import { EmptyState, Section } from "@/components/ui/Page";
import {
  connectPeersQuery,
  connectProfileQuery,
  useAddConnectPeer,
  useProbeConnectPeer,
  useRemoveConnectPeer,
} from "@/features/adminConnect/api";
import { formatDateTime, formatRelativeTime } from "@/lib/date";
import { toast } from "@/lib/toast";
import { ConfirmDialog } from "@/shared/ui/ConfirmDialog";
import type { ConnectPeer } from "@ech0/api-client";

type PeerStatus = "ok" | "stale" | "error" | "identity_changed" | "unknown";

type ConnectTab = "identity" | "peers";

const STATUS_TONE: Record<PeerStatus, "success" | "accent" | "danger" | "neutral"> = {
  ok: "success",
  stale: "accent",
  error: "danger",
  identity_changed: "danger",
  unknown: "neutral",
};

function peerStatus(peer: ConnectPeer): PeerStatus {
  const status = peer.status;
  return status === "ok" ||
    status === "stale" ||
    status === "error" ||
    status === "identity_changed"
    ? status
    : "unknown";
}

/** Mirror the server rule: an absolute http(s) base, nothing else. */
function isAbsoluteHttpUrl(value: string): boolean {
  try {
    const url = new URL(value);
    return url.protocol === "http:" || url.protocol === "https:";
  } catch {
    return false;
  }
}

/** The server drops a trailing slash; do it before the request so the field clears. */
function normalizePeerUrl(value: string): string {
  return value.trim().replace(/\/+$/, "");
}

function QueryError({
  error,
  retrying,
  onRetry,
}: {
  error: unknown;
  retrying: boolean;
  onRetry: () => void;
}) {
  const { t } = useTranslation();

  return (
    <div className="flex flex-col items-center gap-sm py-8 text-center">
      <p role="alert" className="text-sm text-danger">
        {t(errorMessageKey(error))}
      </p>
      <Button type="button" variant="outline" size="sm" disabled={retrying} onClick={onRetry}>
        {retrying ? t("common.retrying") : t("error.retry")}
      </Button>
    </div>
  );
}

function CopyButton({ value, label }: { value: string; label: string }) {
  const { t } = useTranslation();
  const [copied, setCopied] = useState(false);

  const copy = async () => {
    try {
      if (!navigator.clipboard) throw new Error("clipboard unavailable");
      await navigator.clipboard.writeText(value);
      setCopied(true);
      toast.success(t("admin.connect.profile.copied"));
      window.setTimeout(() => setCopied(false), 1600);
    } catch {
      toast.error(t("error.title"), t("admin.connect.profile.copyFailed"));
    }
  };

  return (
    <Button
      type="button"
      variant="ghost"
      size="icon"
      className="size-7 shrink-0"
      aria-label={t("admin.connect.profile.copy", { label })}
      title={t("admin.connect.profile.copy", { label })}
      onClick={() => void copy()}
    >
      {copied ? <Check size={14} aria-hidden="true" /> : <Copy size={14} aria-hidden="true" />}
    </Button>
  );
}

/** One labelled fact of the published identity: what it is, and its value. */
function IdentityRow({
  label,
  hint,
  value,
  mono,
  copyLabel,
}: {
  label: string;
  hint: string;
  value?: string;
  mono?: boolean;
  copyLabel?: string;
}) {
  const { t } = useTranslation();
  const shown = value?.trim() ? value : t("admin.connect.profile.missing");

  return (
    <div className="grid gap-2xs px-lg py-md sm:grid-cols-[16rem_minmax(0,1fr)] sm:items-start sm:gap-lg">
      <div className="min-w-0">
        <dt className="text-sm font-semibold text-ink">{label}</dt>
        <p className="mt-2xs text-xs leading-relaxed text-muted">{hint}</p>
      </div>
      <dd className="flex min-w-0 items-center gap-xs">
        <span
          className={cn(
            "min-w-0 break-all",
            mono ? "font-mono text-xs text-ink-2" : "text-sm text-ink",
          )}
        >
          {shown}
        </span>
        {copyLabel && value?.trim() ? <CopyButton value={value} label={copyLabel} /> : null}
      </dd>
    </div>
  );
}

/**
 * The identity peers read. It is read-only: the values come from the instance
 * settings and setup, not from Connect.
 */
function IdentityPanel() {
  const { t } = useTranslation();
  const query = useQuery(connectProfileQuery);

  return (
    <Section>
      {query.isPending ? (
        <p role="status" className="px-lg py-10 text-center text-[0.8125rem] text-muted">
          {t("common.loading")}
        </p>
      ) : query.isError ? (
        <QueryError
          error={query.error}
          retrying={query.isFetching}
          onRetry={() => void query.refetch()}
        />
      ) : (
        <dl className="divide-y divide-line">
          <IdentityRow
            label={t("admin.connect.profile.protocol")}
            hint={t("admin.connect.profile.protocolHint")}
            value={query.data.protocol}
            mono
          />
          <IdentityRow
            label={t("admin.connect.profile.instanceId")}
            hint={t("admin.connect.profile.instanceIdHint")}
            value={query.data.instanceId}
            mono
            copyLabel={t("admin.connect.profile.instanceId")}
          />
          <IdentityRow
            label={t("admin.connect.profile.url")}
            hint={t("admin.connect.profile.urlHint")}
            value={query.data.url}
            mono
            copyLabel={t("admin.connect.profile.url")}
          />
          <IdentityRow
            label={t("admin.connect.profile.name")}
            hint={t("admin.connect.profile.nameHint")}
            value={query.data.name}
          />
          <IdentityRow
            label={t("admin.connect.profile.locale")}
            hint={t("admin.connect.profile.localeHint")}
            value={query.data.locale}
          />
        </dl>
      )}
    </Section>
  );
}

function AddPeerCard() {
  const { t } = useTranslation();
  const addPeer = useAddConnectPeer();
  const [url, setUrl] = useState("");
  const [error, setError] = useState("");

  const onSubmit = async (event: FormEvent<HTMLFormElement>) => {
    event.preventDefault();
    const value = normalizePeerUrl(url);
    if (!isAbsoluteHttpUrl(value)) {
      setError(t("admin.connect.add.invalid"));
      return;
    }

    setError("");
    try {
      await addPeer.mutateAsync(value);
      setUrl("");
    } catch {
      // The mutation already reported the failure with a toast.
    }
  };

  return (
    <Section title={t("admin.connect.add.title")} description={t("admin.connect.add.description")}>
      <form onSubmit={onSubmit} noValidate>
        <SettingsRow label={t("admin.connect.add.label")} htmlFor="connect-peer-url">
          <div className="flex flex-col gap-sm sm:flex-row sm:items-start">
            <Field invalid={Boolean(error)}>
              <Input
                id="connect-peer-url"
                type="url"
                inputMode="url"
                autoComplete="url"
                placeholder={t("admin.connect.add.placeholder")}
                value={url}
                onChange={(event) => {
                  setUrl(event.target.value);
                  if (error) setError("");
                }}
              />
              {error ? <FieldError>{error}</FieldError> : null}
            </Field>
            <Button
              type="submit"
              variant="outline"
              size="sm"
              className="sm:shrink-0"
              disabled={addPeer.isPending || url.trim() === ""}
            >
              {addPeer.isPending
                ? t("admin.connect.add.submitting")
                : t("admin.connect.add.submit")}
            </Button>
          </div>
        </SettingsRow>
      </form>
    </Section>
  );
}

function PeerRow({
  peer,
  probing,
  onProbe,
  onRemove,
}: {
  peer: ConnectPeer;
  probing: boolean;
  onProbe: () => void;
  onRemove: () => void;
}) {
  const { t, i18n } = useTranslation();
  const locale = i18n.resolvedLanguage ?? i18n.language;
  const status = peerStatus(peer);
  const name = peer.name?.trim() || t("admin.connect.peer.unnamed");
  const url = peer.url ?? "";
  const instanceId = peer.instanceId?.trim() || t("admin.connect.profile.missing");
  const initial =
    (peer.name?.trim() || url.replace(/^https?:\/\//, "") || "?").slice(0, 1).toUpperCase() || "?";
  const failed = status === "error" || status === "identity_changed";
  const statusKey = `admin.connect.peer.status.${status}` as const;
  const statusHelpKey = `admin.connect.peer.statusHelp.${status}` as const;

  return (
    <li className="flex flex-col gap-sm px-lg py-md sm:flex-row sm:items-start sm:gap-lg">
      <div className="flex min-w-0 flex-1 items-start gap-sm">
        {peer.logoUrl ? (
          <img
            src={peer.logoUrl}
            alt=""
            loading="lazy"
            referrerPolicy="no-referrer"
            className="size-9 shrink-0 rounded-full border border-line object-cover"
          />
        ) : (
          <span
            aria-hidden="true"
            className="flex size-9 shrink-0 items-center justify-center rounded-full bg-soft text-xs font-semibold text-ink-2"
          >
            {initial}
          </span>
        )}

        <div className="min-w-0 flex-1">
          <div className="flex flex-wrap items-center gap-x-sm gap-y-2xs">
            <span className="min-w-0 max-w-full truncate text-sm font-medium text-ink">{name}</span>
            <Badge tone={STATUS_TONE[status]} role="status" title={t(statusHelpKey)}>
              {t(statusKey)}
            </Badge>
          </div>

          <p className="mt-2xs truncate font-mono text-xs text-ink-2" title={url}>
            {url || t("admin.connect.profile.missing")}
          </p>

          <p className="mt-1 flex min-w-0 items-baseline gap-xs text-xs text-muted">
            <span className="shrink-0">{t("admin.connect.peer.instanceIdLabel")}</span>
            <span
              className="min-w-0 truncate font-mono"
              title={peer.instanceId?.trim() || undefined}
            >
              {instanceId}
            </span>
          </p>

          <p className="mt-2xs text-xs text-muted">
            {peer.lastProbeAt ? (
              <time dateTime={peer.lastProbeAt} title={formatDateTime(peer.lastProbeAt, locale)}>
                {t("admin.connect.peer.lastProbe", {
                  time: formatRelativeTime(peer.lastProbeAt, locale),
                })}
              </time>
            ) : (
              t("admin.connect.peer.neverProbed")
            )}
          </p>

          {status !== "ok" ? (
            <p className="mt-2xs text-xs leading-relaxed text-muted">{t(statusHelpKey)}</p>
          ) : null}

          {failed && peer.lastError ? (
            <p className="mt-2xs break-words text-xs leading-relaxed text-danger">
              {peer.lastError}
            </p>
          ) : null}
        </div>
      </div>

      <div className="flex shrink-0 items-center gap-xs sm:pt-0.5">
        <Button
          type="button"
          variant="outline"
          size="sm"
          disabled={probing || !peer.id}
          onClick={onProbe}
        >
          {probing ? t("admin.connect.peer.probing") : t("admin.connect.peer.probe")}
        </Button>
        <Button
          type="button"
          variant="ghost"
          size="sm"
          className="text-danger hover:text-danger"
          disabled={!peer.id}
          onClick={onRemove}
        >
          {t("admin.connect.peer.remove")}
        </Button>
      </div>
    </li>
  );
}

function PeersCard() {
  const { t } = useTranslation();
  const query = useQuery(connectPeersQuery);
  const probe = useProbeConnectPeer();
  const remove = useRemoveConnectPeer();
  const [removing, setRemoving] = useState<ConnectPeer | null>(null);

  const confirmRemove = async () => {
    if (!removing?.id) return;
    try {
      await remove.mutateAsync(removing.id);
      setRemoving(null);
    } catch {
      // The mutation already reported the failure with a toast.
    }
  };

  const removeName = removing?.name?.trim() || removing?.url || removing?.id || "";

  return (
    <Section
      title={t("admin.connect.peers.title")}
      description={t("admin.connect.peers.description")}
    >
      {query.isPending ? (
        <p role="status" className="px-lg py-10 text-center text-[0.8125rem] text-muted">
          {t("common.loading")}
        </p>
      ) : query.isError ? (
        <QueryError
          error={query.error}
          retrying={query.isFetching}
          onRetry={() => void query.refetch()}
        />
      ) : query.data.length === 0 ? (
        <EmptyState label={t("admin.connect.peers.emptyTitle")} />
      ) : (
        <ul className="divide-y divide-line">
          {query.data.map((peer) => (
            <PeerRow
              key={peer.id ?? peer.url}
              peer={peer}
              probing={probe.isPending && probe.variables === peer.id}
              onProbe={() => {
                if (peer.id) probe.mutate(peer.id);
              }}
              onRemove={() => setRemoving(peer)}
            />
          ))}
        </ul>
      )}

      <ConfirmDialog
        open={removing !== null}
        onOpenChange={(open) => {
          if (!open) setRemoving(null);
        }}
        title={t("admin.connect.peer.removeTitle")}
        description={t("admin.connect.peer.removeDescription", { name: removeName })}
        cancelLabel={t("common.cancel")}
        confirmLabel={
          remove.isPending
            ? t("admin.connect.peer.removing")
            : t("admin.connect.peer.removeConfirm")
        }
        tone="danger"
        pending={remove.isPending}
        onConfirm={() => void confirmRemove()}
      />
    </Section>
  );
}

function PeersPanel() {
  return (
    <div className="flex flex-col gap-lg">
      <AddPeerCard />
      <PeersCard />
    </div>
  );
}

/**
 * Two surfaces share the tab: the identity this instance publishes and the
 * peers it reads. Both stay mounted so a half-typed peer URL survives a switch.
 */
export function ConnectPage() {
  const { t } = useTranslation();
  const [tab, setTab] = useState<ConnectTab>("identity");
  const tabs = [
    { value: "identity" as const, label: t("admin.connect.tabs.identity") },
    { value: "peers" as const, label: t("admin.connect.tabs.peers") },
  ];

  return (
    <div className="flex flex-col gap-lg">
      <SegmentedTabs
        idPrefix="connect"
        label={t("admin.sections.connect")}
        options={tabs}
        value={tab}
        onValueChange={setTab}
      />

      <div
        id="connect-panel-identity"
        role="tabpanel"
        aria-labelledby="connect-tab-identity"
        hidden={tab !== "identity"}
      >
        <IdentityPanel />
      </div>

      <div
        id="connect-panel-peers"
        role="tabpanel"
        aria-labelledby="connect-tab-peers"
        hidden={tab !== "peers"}
      >
        <PeersPanel />
      </div>
    </div>
  );
}
