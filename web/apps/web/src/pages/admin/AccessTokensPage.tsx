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
import { Field, FieldControl, FieldDescription, FieldError, FieldLabel } from "@ech0/ui/field";
import { Select } from "@ech0/ui/select";
import { TagsInput } from "@ech0/ui/tags-input";
import { useQuery } from "@tanstack/react-query";
import { useMemo, useState, type FormEvent } from "react";
import { useTranslation } from "react-i18next";
import { errorMessageKey } from "@/api/errors";
import { useInstanceIdentity } from "@/api/queries";
import { EmptyState, Section } from "@/components/ui/Page";
import {
  credentialsQuery,
  useCreateToken,
  useRevokeCredential,
} from "@/features/adminCredentials/api";
import { useStepUp } from "@/features/stepUp/context";
import { formatDateTime } from "@/lib/date";
import { toast } from "@/lib/toast";
import { ConfirmDialog } from "@/shared/ui/ConfirmDialog";
import type { Credential } from "@ech0/api-client";

/** Common grants; the API still accepts any scope the account holds. */
const SCOPE_SUGGESTIONS = [
  "echo:read",
  "echo:write",
  "echo:manage",
  "file:read",
  "file:write",
  "file:manage",
  "comment:write",
  "comment:moderate",
  "user:read",
  "user:write",
  "webhook:read",
  "webhook:write",
  "connect:read",
  "connect:write",
] as const;

function kindLabel(
  kind: string,
): "admin.accessTokens.kinds.session" | "admin.accessTokens.kinds.token" {
  return kind === "token" ? "admin.accessTokens.kinds.token" : "admin.accessTokens.kinds.session";
}

type StatusKey =
  | "admin.accessTokens.status.active"
  | "admin.accessTokens.status.current"
  | "admin.accessTokens.status.expired";

function statusKey(expired: boolean, current: boolean): StatusKey {
  if (expired) return "admin.accessTokens.status.expired";
  return current ? "admin.accessTokens.status.current" : "admin.accessTokens.status.active";
}

/** A zero date means the credential never expires; anything else is real. */
function expiryOf(value: string): Date | null {
  if (!value) return null;
  const date = new Date(value);
  if (Number.isNaN(date.getTime()) || date.getUTCFullYear() <= 1) return null;
  return date;
}

/** Browser sessions and API tokens that can act as the signed-in account. */
export function AccessTokensPage() {
  const { t, i18n } = useTranslation();
  const credentials = useQuery(credentialsQuery);
  const revoke = useRevokeCredential();
  const [revokeTarget, setRevokeTarget] = useState<Credential | null>(null);
  const [creating, setCreating] = useState(false);
  const [secret, setSecret] = useState<string | null>(null);
  // One clock read for expiry styling; re-renders need not re-time the list.
  const [now] = useState(() => Date.now());

  const items = credentials.data?.items ?? [];

  return (
    <div className="flex flex-col gap-lg">
      <div className="flex justify-end">
        <Button type="button" size="sm" onClick={() => setCreating(true)}>
          {t("admin.accessTokens.create.action")}
        </Button>
      </div>

      <Section>
        {credentials.isPending ? (
          <p role="status" className="px-lg py-10 text-center text-[0.8125rem] text-muted">
            {t("common.loading")}
          </p>
        ) : credentials.isError ? (
          <div className="flex flex-col items-center gap-sm px-lg py-10">
            <p role="alert" className="text-sm text-danger">
              {t(errorMessageKey(credentials.error))}
            </p>
            <Button variant="outline" size="sm" onClick={() => void credentials.refetch()}>
              {t("error.retry")}
            </Button>
          </div>
        ) : items.length === 0 ? (
          <EmptyState label={t("admin.accessTokens.empty")} />
        ) : (
          <ul className="divide-y divide-line" aria-busy={credentials.isFetching}>
            {items.map((credential) => {
              const kindName = t(kindLabel(credential.kind));
              const name = credential.name || kindName;
              const expiry = expiryOf(credential.expiresAt);
              const expired = expiry !== null && expiry.getTime() <= now;
              // Sessions carry no scopes, and the API omits the repeated field
              // instead of sending an empty array.
              const scopes = credential.scopes ?? [];

              return (
                <li
                  key={credential.id}
                  className={cn(
                    "flex flex-col gap-sm px-lg py-md sm:flex-row sm:items-start sm:gap-lg",
                    expired && "opacity-60",
                  )}
                >
                  <div className="min-w-0 flex-1">
                    <div className="flex flex-wrap items-center gap-x-sm gap-y-2xs">
                      <span className="truncate text-sm font-semibold text-ink">{name}</span>
                      <Badge tone={credential.kind === "token" ? "accent" : "neutral"}>
                        {kindName}
                      </Badge>
                      <Badge tone={!expired && credential.current ? "accent" : "neutral"}>
                        {t(statusKey(expired, credential.current))}
                      </Badge>
                    </div>

                    <p
                      className="mt-2xs truncate font-mono text-xs text-muted"
                      title={credential.id}
                    >
                      {credential.id}
                    </p>

                    <dl className="mt-sm flex flex-wrap items-baseline gap-x-lg gap-y-2xs text-xs">
                      <div className="flex min-w-0 flex-wrap items-baseline gap-x-xs">
                        <dt className="text-muted">{t("admin.accessTokens.fields.created")}</dt>
                        <dd className="font-mono text-ink-2">
                          <time dateTime={credential.createdAt}>
                            {formatDateTime(credential.createdAt, i18n.language)}
                          </time>
                        </dd>
                      </div>
                      <div className="flex min-w-0 flex-wrap items-baseline gap-x-xs">
                        <dt className="text-muted">{t("admin.accessTokens.fields.lastUsed")}</dt>
                        <dd className="font-mono text-ink-2">
                          {credential.lastUsedAt ? (
                            <time dateTime={credential.lastUsedAt}>
                              {formatDateTime(credential.lastUsedAt, i18n.language)}
                            </time>
                          ) : (
                            t("admin.accessTokens.neverUsed")
                          )}
                        </dd>
                      </div>
                      <div className="flex min-w-0 flex-wrap items-baseline gap-x-xs">
                        <dt className="text-muted">{t("admin.accessTokens.fields.expires")}</dt>
                        <dd className="font-mono text-ink-2">
                          {expiry ? (
                            <time dateTime={credential.expiresAt}>
                              {formatDateTime(credential.expiresAt, i18n.language)}
                            </time>
                          ) : (
                            t("admin.accessTokens.neverExpires")
                          )}
                        </dd>
                      </div>
                      <div className="flex min-w-0 flex-wrap items-baseline gap-x-xs">
                        <dt className="text-muted">{t("admin.accessTokens.fields.audience")}</dt>
                        <dd className="min-w-0 break-words font-mono text-ink-2">
                          {credential.audience || t("admin.accessTokens.anyAudience")}
                        </dd>
                      </div>
                      <div className="flex min-w-0 flex-wrap items-baseline gap-x-xs">
                        <dt className="text-muted">{t("admin.accessTokens.fields.scopes")}</dt>
                        <dd className="min-w-0 break-words font-mono text-ink-2">
                          {scopes.length > 0 ? scopes.join(", ") : t("admin.accessTokens.noScopes")}
                        </dd>
                      </div>
                    </dl>
                  </div>

                  <div className="flex shrink-0 items-center sm:justify-end">
                    <Button
                      type="button"
                      variant="ghost"
                      size="sm"
                      className="text-danger"
                      disabled={credential.current}
                      title={
                        credential.current ? t("admin.accessTokens.revoke.currentHint") : undefined
                      }
                      onClick={() => setRevokeTarget(credential)}
                    >
                      {t("admin.accessTokens.revoke.action")}
                    </Button>
                  </div>
                </li>
              );
            })}
          </ul>
        )}
      </Section>

      {creating ? (
        <CreateTokenDialog
          onClose={() => setCreating(false)}
          onCreated={(token) => {
            setCreating(false);
            setSecret(token);
          }}
        />
      ) : null}

      {secret ? <TokenSecretDialog token={secret} onClose={() => setSecret(null)} /> : null}

      <ConfirmDialog
        open={revokeTarget !== null}
        onOpenChange={(open) => {
          if (!open) setRevokeTarget(null);
        }}
        title={t("admin.accessTokens.revoke.title")}
        description={
          revokeTarget
            ? t("admin.accessTokens.revoke.description", {
                name: revokeTarget.name || t(kindLabel(revokeTarget.kind)),
              })
            : undefined
        }
        cancelLabel={t("common.cancel")}
        confirmLabel={
          revoke.isPending
            ? t("admin.accessTokens.revoke.pending")
            : t("admin.accessTokens.revoke.action")
        }
        tone="danger"
        pending={revoke.isPending}
        onConfirm={() => {
          if (!revokeTarget) return;
          revoke.mutate(revokeTarget.id, { onSuccess: () => setRevokeTarget(null) });
        }}
      />
    </div>
  );
}

interface CreateTokenDialogProps {
  onClose: () => void;
  onCreated: (token: string) => void;
}

function CreateTokenDialog({ onClose, onCreated }: CreateTokenDialogProps) {
  const { t } = useTranslation();
  const create = useCreateToken();
  const stepUp = useStepUp();
  const identity = useInstanceIdentity();
  const [name, setName] = useState("");
  const [scopes, setScopes] = useState("");
  const [audience, setAudience] = useState("api");
  const [expiresInDays, setExpiresInDays] = useState("");
  const [showErrors, setShowErrors] = useState(false);

  // The MCP gate compares the audience with the instance's /mcp resource URL,
  // so the option carries the canonical origin instead of a bare "mcp" label.
  const audienceOptions = useMemo(() => {
    const base = (identity.serverUrl || window.location.origin).replace(/\/+$/, "");
    return [
      { value: "api", label: t("admin.accessTokens.create.audienceApi") },
      { value: `${base}/mcp`, label: t("admin.accessTokens.create.audienceMcp") },
    ];
  }, [identity.serverUrl, t]);

  const scopeList = scopes
    .split(",")
    .map((scope) => scope.trim())
    .filter(Boolean);
  const nameInvalid = name.trim().length === 0;
  const scopesInvalid = scopeList.length === 0;
  const days = expiresInDays.trim() === "" ? undefined : Number(expiresInDays);
  const daysInvalid = days !== undefined && (!Number.isInteger(days) || days < 1 || days > 365);
  const canSubmit = !nameInvalid && !scopesInvalid && !daysInvalid;

  const submit = (event: FormEvent<HTMLFormElement>) => {
    event.preventDefault();
    setShowErrors(true);
    if (!canSubmit || create.isPending) return;
    void stepUp
      .run(
        async () => {
          const result = await create.mutateAsync({
            name: name.trim(),
            scopes: scopeList,
            audience: audience.trim() || undefined,
            expiresInDays: days,
          });
          onCreated(result.token);
        },
        { actions: ["credential.create"] },
      )
      .catch(() => undefined);
  };

  return (
    <Dialog
      open
      onOpenChange={(open) => {
        if (!open) onClose();
      }}
    >
      <DialogContent>
        <DialogTitle>{t("admin.accessTokens.create.title")}</DialogTitle>
        <DialogDescription>{t("admin.accessTokens.create.description")}</DialogDescription>

        <form className="flex flex-col gap-md" onSubmit={submit} noValidate>
          <Field invalid={showErrors && nameInvalid}>
            <FieldLabel>{t("admin.accessTokens.create.name")}</FieldLabel>
            <FieldControl
              id="token-name"
              autoComplete="off"
              maxLength={100}
              value={name}
              onChange={(event) => setName(event.target.value)}
              placeholder={t("admin.accessTokens.create.namePlaceholder")}
            />
            {showErrors && nameInvalid ? (
              <FieldError match>{t("admin.accessTokens.errors.nameRequired")}</FieldError>
            ) : (
              <FieldDescription>{t("admin.accessTokens.create.nameHint")}</FieldDescription>
            )}
          </Field>

          <Field invalid={showErrors && scopesInvalid}>
            <FieldLabel htmlFor="token-scopes">{t("admin.accessTokens.create.scopes")}</FieldLabel>
            <TagsInput
              id="token-scopes"
              values={scopeList}
              onValuesChange={(values) => setScopes(values.join(", "))}
              suggestions={SCOPE_SUGGESTIONS}
              placeholder={t("admin.accessTokens.create.scopesPlaceholder")}
              removeLabel={(value) => t("admin.settings.tags.remove", { value })}
            />
            {showErrors && scopesInvalid ? (
              <FieldError match>{t("admin.accessTokens.errors.scopesRequired")}</FieldError>
            ) : (
              <FieldDescription>{t("admin.accessTokens.create.scopesHint")}</FieldDescription>
            )}
          </Field>

          <Field>
            <FieldLabel>{t("admin.accessTokens.create.audience")}</FieldLabel>
            <Select
              id="token-audience"
              value={audience}
              options={audienceOptions}
              onValueChange={setAudience}
            />
            <FieldDescription>{t("admin.accessTokens.create.audienceHint")}</FieldDescription>
          </Field>

          <Field invalid={showErrors && daysInvalid}>
            <FieldLabel>{t("admin.accessTokens.create.expiresInDays")}</FieldLabel>
            <FieldControl
              id="token-expires"
              type="number"
              inputMode="numeric"
              min={1}
              max={365}
              step={1}
              value={expiresInDays}
              onChange={(event) => setExpiresInDays(event.target.value)}
              placeholder={t("admin.accessTokens.create.expiresPlaceholder")}
            />
            {showErrors && daysInvalid ? (
              <FieldError match>{t("admin.accessTokens.errors.expiresInvalid")}</FieldError>
            ) : (
              <FieldDescription>{t("admin.accessTokens.create.expiresHint")}</FieldDescription>
            )}
          </Field>

          <div className="flex justify-end gap-sm">
            <DialogClose render={<Button type="button" variant="outline" size="sm" />}>
              {t("common.cancel")}
            </DialogClose>
            <Button type="submit" size="sm" disabled={create.isPending}>
              {create.isPending
                ? t("admin.accessTokens.create.submitting")
                : t("admin.accessTokens.create.submit")}
            </Button>
          </div>
        </form>
      </DialogContent>
    </Dialog>
  );
}

interface TokenSecretDialogProps {
  token: string;
  onClose: () => void;
}

/** The secret leaves the dialog once; there is no second read. */
function TokenSecretDialog({ token, onClose }: TokenSecretDialogProps) {
  const { t } = useTranslation();
  const [copied, setCopied] = useState(false);

  const copy = async () => {
    try {
      if (!navigator.clipboard?.writeText) throw new Error("clipboard unavailable");
      await navigator.clipboard.writeText(token);
      setCopied(true);
      toast.success(t("admin.accessTokens.secret.copied"));
    } catch {
      toast.error(
        t("admin.accessTokens.secret.copyFailedTitle"),
        t("admin.accessTokens.secret.copyFailed"),
      );
    }
  };

  return (
    <Dialog
      open
      onOpenChange={(open) => {
        if (!open) onClose();
      }}
    >
      <DialogContent>
        <DialogTitle>{t("admin.accessTokens.secret.title")}</DialogTitle>
        <DialogDescription>{t("admin.accessTokens.secret.description")}</DialogDescription>

        <Field>
          <FieldLabel>{t("admin.accessTokens.secret.label")}</FieldLabel>
          <div className="flex flex-col gap-sm sm:flex-row sm:items-center">
            <FieldControl
              id="token-secret"
              readOnly
              value={token}
              className="min-w-0 flex-1 font-mono text-xs"
              onFocus={(event) => event.currentTarget.select()}
            />
            <Button type="button" variant="outline" size="sm" onClick={() => void copy()}>
              {copied ? t("admin.accessTokens.secret.copied") : t("admin.accessTokens.secret.copy")}
            </Button>
          </div>
        </Field>

        <p className="border border-line px-sm py-xs text-xs leading-relaxed text-ink-2">
          {t("admin.accessTokens.secret.warning")}
        </p>

        <div className="flex justify-end">
          <Button type="button" size="sm" onClick={onClose}>
            {t("admin.accessTokens.secret.done")}
          </Button>
        </div>
      </DialogContent>
    </Dialog>
  );
}
