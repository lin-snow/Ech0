import type { Identity, Passkey } from "@ech0/api-client";
import { Badge } from "@ech0/ui/badge";
import { Button } from "@ech0/ui/button";
import { Input } from "@ech0/ui/input";
import { createFileRoute } from "@tanstack/react-router";
import { Pencil, Plus, ShieldAlert, Trash2 } from "lucide-react";
import { useState } from "react";
import { useTranslation } from "react-i18next";
import { isApiError } from "../../../api/errors";
import { formatDateTime } from "../../../lib/date";
import { toast } from "../../../lib/toast";
import {
  providerStartURL,
  useAuthMethods,
  useDeletePasskey,
  useIdentities,
  usePasskeys,
  useRegisterPasskey,
  useRenamePasskey,
  useUnlinkIdentity,
} from "../../../features/auth/api";
import { ProviderMark } from "../../../features/auth/ui/ProviderMark";
import { passkeySupported } from "../../../features/auth/passkey";
import { StepUpCancelled, useStepUp } from "../../../features/stepUp/context";
import { ConfirmDialog } from "../../../shared/ui/ConfirmDialog";

export const Route = createFileRoute("/_overlay/settings/security")({
  component: SecuritySettings,
});

type PasskeyErrorKey =
  | "settings.security.passkeys.errors.cancelled"
  | "settings.security.passkeys.errors.exists"
  | "settings.security.passkeys.errors.origin"
  | "settings.security.passkeys.errors.unsupported"
  | "settings.security.passkeys.errors.config"
  | "settings.security.passkeys.errors.failed";

/** WebAuthn failures the user can act on; everything else is a generic error. */
function passkeyErrorKey(error: unknown): PasskeyErrorKey {
  if (isApiError(error) && error.reason === "PRECONDITION_FAILED") {
    return "settings.security.passkeys.errors.config";
  }
  if (error instanceof DOMException) {
    if (error.name === "NotAllowedError") return "settings.security.passkeys.errors.cancelled";
    if (error.name === "InvalidStateError") return "settings.security.passkeys.errors.exists";
    if (error.name === "SecurityError") return "settings.security.passkeys.errors.origin";
    if (error.name === "NotSupportedError") return "settings.security.passkeys.errors.unsupported";
  }
  return "settings.security.passkeys.errors.failed";
}

function PasskeyRow({
  passkey,
  locale,
  onRename,
  onRemove,
}: {
  passkey: Passkey;
  locale: string;
  onRename: (id: string, name: string) => Promise<void>;
  onRemove: (passkey: Passkey) => void;
}) {
  const { t } = useTranslation();
  const [editing, setEditing] = useState(false);
  const [name, setName] = useState(passkey.name);
  const [saving, setSaving] = useState(false);

  const save = async () => {
    const trimmed = name.trim();
    if (trimmed === "" || trimmed === passkey.name) {
      setEditing(false);
      return;
    }
    setSaving(true);
    try {
      await onRename(passkey.id, trimmed);
      setEditing(false);
    } catch {
      // The parent reports the failure; keep the editor open for a retry.
    } finally {
      setSaving(false);
    }
  };

  return (
    <li className="flex flex-col gap-2xs border-b border-line px-lg py-md last:border-b-0">
      <div className="flex items-start gap-sm">
        <div className="flex min-w-0 flex-1 flex-col gap-2xs">
          {editing ? (
            <div className="flex items-center gap-xs">
              <Input
                value={name}
                maxLength={64}
                aria-label={t("settings.security.passkeys.name")}
                autoFocus
                onChange={(event) => setName(event.target.value)}
                onKeyDown={(event) => {
                  if (event.key === "Enter") void save();
                  if (event.key === "Escape") setEditing(false);
                }}
              />
              <Button type="button" size="sm" disabled={saving} onClick={() => void save()}>
                {t("settings.security.passkeys.save")}
              </Button>
              <Button type="button" size="sm" variant="ghost" onClick={() => setEditing(false)}>
                {t("settings.security.passkeys.cancel")}
              </Button>
            </div>
          ) : (
            <div className="flex flex-wrap items-center gap-xs">
              <span className="truncate text-sm font-medium text-ink">{passkey.name}</span>
              <Badge tone={passkey.backupState ? "success" : "neutral"}>
                {passkey.backupState
                  ? t("settings.security.passkeys.synced")
                  : t("settings.security.passkeys.deviceBound")}
              </Badge>
              {passkey.compromised ? (
                <Badge tone="danger">
                  <ShieldAlert size={12} aria-hidden="true" />
                  {t("settings.security.passkeys.flagged")}
                </Badge>
              ) : null}
            </div>
          )}
          <span className="text-xs text-muted">
            {t("settings.security.passkeys.created", {
              date: formatDateTime(passkey.createdAt, locale),
            })}
            {" · "}
            {passkey.lastUsedAt
              ? t("settings.security.passkeys.lastUsed", {
                  date: formatDateTime(passkey.lastUsedAt, locale),
                })
              : t("settings.security.passkeys.neverUsed")}
          </span>
        </div>
        {editing ? null : (
          <div className="flex shrink-0 items-center gap-xs">
            <Button
              type="button"
              size="icon"
              variant="ghost"
              aria-label={t("settings.security.passkeys.rename")}
              onClick={() => {
                setName(passkey.name);
                setEditing(true);
              }}
            >
              <Pencil size={14} aria-hidden="true" />
            </Button>
            <Button
              type="button"
              size="icon"
              variant="ghost"
              aria-label={t("settings.security.passkeys.delete")}
              onClick={() => onRemove(passkey)}
            >
              <Trash2 size={14} aria-hidden="true" />
            </Button>
          </div>
        )}
      </div>
    </li>
  );
}

/**
 * The account security tab. Passkeys are optional; the password stays visible
 * on the sign-in screen, so this page never turns the account into a single
 * credential.
 */
function SecuritySettings() {
  const { t, i18n } = useTranslation();
  const stepUp = useStepUp();
  const methods = useAuthMethods();
  const passkeys = usePasskeys();
  const register = useRegisterPasskey();
  const rename = useRenamePasskey();
  const remove = useDeletePasskey();
  const identities = useIdentities();
  const unlink = useUnlinkIdentity();
  const [pendingRemoval, setPendingRemoval] = useState<Passkey | null>(null);
  const [pendingUnlink, setPendingUnlink] = useState<Identity | null>(null);
  const [linking, setLinking] = useState<string | null>(null);

  const enabled = Boolean(methods.data?.passkey);
  const supported = passkeySupported();
  const providers = methods.data?.providers ?? [];

  const addPasskey = async () => {
    try {
      await stepUp.run(() => register.mutateAsync(undefined), {
        actions: ["credential.create"],
      });
      toast.success(t("settings.security.passkeys.added"));
    } catch (error) {
      if (error instanceof StepUpCancelled) return;
      toast.error(t("error.title"), t(passkeyErrorKey(error)));
    }
  };

  const renamePasskey = async (id: string, name: string) => {
    try {
      await rename.mutateAsync({ id, name });
      toast.success(t("settings.security.passkeys.renamed"));
    } catch (error) {
      toast.error(t("error.title"), t("settings.security.passkeys.errors.failed"));
      throw error;
    }
  };

  const linkProvider = async (providerId: string) => {
    setLinking(providerId);
    try {
      // The cookie is rotated by the callback; the browser then leaves the SPA,
      // so only the freshness check has to finish here.
      await stepUp.run(() => Promise.resolve(), { actions: ["identity.link"] });
      window.location.assign(
        providerStartURL(providerId, { link: true, returnTo: "/settings/security" }),
      );
    } catch (error) {
      if (error instanceof StepUpCancelled) return;
      toast.error(t("error.title"), t("settings.security.identities.errors.failed"));
      setLinking(null);
    }
  };

  const confirmUnlink = async () => {
    const identity = pendingUnlink;
    if (!identity) return;
    try {
      await stepUp.run(() => unlink.mutateAsync(identity.id), {
        actions: ["identity.revoke"],
      });
      toast.success(t("settings.security.identities.removed"));
      setPendingUnlink(null);
    } catch (error) {
      if (error instanceof StepUpCancelled) return;
      if (isApiError(error) && error.reason === "PRECONDITION_FAILED") {
        toast.error(t("settings.security.passkeys.errors.lastMethod"));
        setPendingUnlink(null);
        return;
      }
      toast.error(t("error.title"), t("settings.security.identities.errors.failed"));
    }
  };

  const confirmRemoval = async () => {
    const passkey = pendingRemoval;
    if (!passkey) return;
    try {
      await stepUp.run(() => remove.mutateAsync(passkey.id), {
        actions: ["passkey.revoke"],
      });
      toast.success(t("settings.security.passkeys.removed"));
      setPendingRemoval(null);
    } catch (error) {
      if (error instanceof StepUpCancelled) return;
      if (isApiError(error) && error.reason === "PRECONDITION_FAILED") {
        toast.error(t("settings.security.passkeys.errors.lastMethod"));
        setPendingRemoval(null);
        return;
      }
      toast.error(t("error.title"), t("settings.security.passkeys.errors.failed"));
    }
  };

  return (
    <div className="flex max-w-[28rem] flex-col gap-lg py-1">
      <header className="flex flex-col gap-2xs">
        <h1 className="text-lg font-semibold">{t("settings.security.title")}</h1>
        <p className="text-xs leading-relaxed text-muted">{t("settings.security.description")}</p>
      </header>

      <section className="rounded-panel border border-line bg-surface">
        <header className="flex items-start justify-between gap-md border-b border-line px-lg py-md">
          <div className="flex min-w-0 flex-col gap-2xs">
            <h2 className="text-sm font-semibold text-ink">
              {t("settings.security.passkeys.title")}
            </h2>
            <p className="text-xs leading-relaxed text-muted">
              {t("settings.security.passkeys.description")}
            </p>
          </div>
          <Button
            type="button"
            size="sm"
            disabled={!enabled || !supported || register.isPending}
            onClick={() => void addPasskey()}
          >
            <Plus size={14} aria-hidden="true" />
            {register.isPending
              ? t("settings.security.passkeys.adding")
              : t("settings.security.passkeys.add")}
          </Button>
        </header>

        {methods.isPending ? (
          <p className="px-lg py-lg text-sm text-muted">{t("common.loading")}</p>
        ) : !enabled ? (
          <p className="px-lg py-lg text-sm text-muted">
            {t("settings.security.passkeys.disabled")}
          </p>
        ) : !supported ? (
          <p className="px-lg py-lg text-sm text-muted">
            {t("settings.security.passkeys.unsupported")}
          </p>
        ) : passkeys.isPending ? (
          <p className="px-lg py-lg text-sm text-muted">{t("common.loading")}</p>
        ) : (passkeys.data?.length ?? 0) === 0 ? (
          <p className="px-lg py-lg text-sm text-muted">{t("settings.security.passkeys.empty")}</p>
        ) : (
          <ul>
            {passkeys.data?.map((passkey) => (
              <PasskeyRow
                key={passkey.id}
                passkey={passkey}
                locale={i18n.language}
                onRename={renamePasskey}
                onRemove={setPendingRemoval}
              />
            ))}
          </ul>
        )}
      </section>

      <section className="rounded-panel border border-line bg-surface">
        <header className="flex flex-col gap-2xs border-b border-line px-lg py-md">
          <h2 className="text-sm font-semibold text-ink">
            {t("settings.security.identities.title")}
          </h2>
          <p className="text-xs leading-relaxed text-muted">
            {t("settings.security.identities.description")}
          </p>
        </header>

        {methods.isPending || identities.isPending ? (
          <p className="px-lg py-lg text-sm text-muted">{t("common.loading")}</p>
        ) : providers.length === 0 ? (
          <p className="px-lg py-lg text-sm text-muted">
            {t("settings.security.identities.empty")}
          </p>
        ) : (
          <ul>
            {providers.map((provider) => {
              const identity = identities.data?.find((item) => item.provider === provider.id);
              return (
                <li
                  key={provider.id}
                  className="flex items-center gap-sm border-b border-line px-lg py-md last:border-b-0"
                >
                  <ProviderMark id={provider.id} name={provider.name} className="size-5" />
                  <span className="min-w-0 flex-1 truncate text-sm font-medium text-ink">
                    {provider.name || provider.id}
                  </span>
                  {identity ? (
                    <Button
                      type="button"
                      size="sm"
                      variant="ghost"
                      disabled={unlink.isPending}
                      onClick={() => setPendingUnlink(identity)}
                    >
                      {t("settings.security.identities.unlink")}
                    </Button>
                  ) : (
                    <Button
                      type="button"
                      size="sm"
                      variant="outline"
                      disabled={linking !== null}
                      onClick={() => void linkProvider(provider.id)}
                    >
                      {linking === provider.id
                        ? t("settings.security.identities.linking")
                        : t("settings.security.identities.link")}
                    </Button>
                  )}
                </li>
              );
            })}
          </ul>
        )}
      </section>

      <ConfirmDialog
        open={pendingUnlink !== null}
        onOpenChange={(open) => {
          if (!open) setPendingUnlink(null);
        }}
        title={t("settings.security.identities.unlinkTitle", {
          provider:
            providers.find((provider) => provider.id === pendingUnlink?.provider)?.name ??
            pendingUnlink?.provider ??
            "",
        })}
        description={t("settings.security.identities.unlinkBody")}
        cancelLabel={t("settings.security.passkeys.cancel")}
        confirmLabel={t("settings.security.identities.unlink")}
        tone="danger"
        pending={unlink.isPending}
        onConfirm={() => void confirmUnlink()}
      />

      <ConfirmDialog
        open={pendingRemoval !== null}
        onOpenChange={(open) => {
          if (!open) setPendingRemoval(null);
        }}
        title={t("settings.security.passkeys.deleteTitle")}
        description={t("settings.security.passkeys.deleteBody")}
        cancelLabel={t("settings.security.passkeys.cancel")}
        confirmLabel={t("settings.security.passkeys.delete")}
        tone="danger"
        pending={remove.isPending}
        onConfirm={() => void confirmRemoval()}
      />
    </div>
  );
}
