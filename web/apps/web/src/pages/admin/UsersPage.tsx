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
import { Field, FieldControl, FieldDescription, FieldLabel } from "@ech0/ui/field";
import { Menu, MenuContent, MenuItem, MenuSeparator, MenuTrigger } from "@ech0/ui/menu";
import { useInfiniteQuery, useQuery } from "@tanstack/react-query";
import { Crown, MoreHorizontal, Shield, ShieldCheck, Trash2 } from "lucide-react";
import { useState, type FormEvent } from "react";
import { useTranslation } from "react-i18next";
import { api } from "@/api/client";
import { errorMessageKey } from "@/api/errors";
import { sessionQuery } from "@/api/session";
import { EmptyState, Section } from "@/components/ui/Page";
import {
  adminUsersQuery,
  usePurgeUser,
  useTransferOwnership,
  useUpdateUserRole,
  useUpdateUserStatus,
} from "@/features/adminUsers/api";
import { StepUpCancelled, useStepUp } from "@/features/stepUp/context";
import { formatDateTime, formatDay } from "@/lib/date";
import { Avatar } from "@/shared/ui/Avatar";
import { ConfirmDialog } from "@/shared/ui/ConfirmDialog";
import type { User } from "@ech0/api-client";

const ROLE_LABEL = {
  owner: "admin.users.roles.owner",
  admin: "admin.users.roles.admin",
  member: "admin.users.roles.member",
} as const;

function displayNameOf(user: User): string {
  return user.nickname || user.username;
}

function initialOf(user: User): string {
  const name = displayNameOf(user).trim();
  return Array.from(name)[0]?.toUpperCase() ?? "?";
}

function roleKey(role: string): (typeof ROLE_LABEL)[keyof typeof ROLE_LABEL] {
  return ROLE_LABEL[role as keyof typeof ROLE_LABEL] ?? ROLE_LABEL.member;
}

function roleTone(role: User["role"]): "accent" | "neutral" {
  return role === "member" ? "neutral" : "accent";
}

/** Who may exist on this instance, and what they may do. */
export function UsersPage() {
  const { t, i18n } = useTranslation();
  const session = useQuery(sessionQuery);
  const users = useInfiniteQuery(adminUsersQuery);
  const roleMutation = useUpdateUserRole();
  const statusMutation = useUpdateUserStatus();
  const transferMutation = useTransferOwnership();
  const stepUp = useStepUp();
  const [disableTarget, setDisableTarget] = useState<User | null>(null);
  const [transferTarget, setTransferTarget] = useState<User | null>(null);
  const [purgeTarget, setPurgeTarget] = useState<User | null>(null);

  const viewer = session.data?.user;
  const isOwner = viewer?.role === "owner";
  const canManage = viewer?.role === "owner" || viewer?.role === "admin";
  const members = users.data?.pages.flatMap((page) => page.items) ?? [];

  return (
    <div className="flex flex-col gap-lg">
      {users.isPending ? (
        <Section>
          <p role="status" className="px-lg py-10 text-center text-[0.8125rem] text-muted">
            {t("common.loading")}
          </p>
        </Section>
      ) : users.isError ? (
        <Section>
          <div className="flex flex-col items-center gap-sm px-lg py-10">
            <p role="alert" className="text-sm text-danger">
              {t(errorMessageKey(users.error))}
            </p>
            <Button variant="outline" size="sm" onClick={() => void users.refetch()}>
              {t("error.retry")}
            </Button>
          </div>
        </Section>
      ) : members.length === 0 ? (
        <Section>
          <EmptyState label={t("admin.users.empty")} />
        </Section>
      ) : (
        <Section>
          <ul className="divide-y divide-line" aria-busy={users.isFetching}>
            {members.map((member) => {
              const name = displayNameOf(member);
              const isSelf = viewer?.id === member.id;
              // Only the owner grants roles; an admin manages member accounts but
              // cannot touch another admin or hand out a privileged role.
              const canEditRole = isOwner && !isSelf && member.role !== "owner";
              const canEditStatus =
                canManage &&
                !isSelf &&
                member.role !== "owner" &&
                (isOwner || member.role === "member");
              const canTransfer =
                isOwner && member.role === "admin" && !isSelf && member.status === "active";
              const canPurge = isOwner && !isSelf && member.role !== "owner";
              const rolePending =
                roleMutation.isPending && roleMutation.variables?.id === member.id;
              const statusPending =
                statusMutation.isPending && statusMutation.variables?.id === member.id;

              return (
                <li
                  key={member.id}
                  className="flex flex-col gap-sm px-lg py-md sm:flex-row sm:items-center sm:gap-lg"
                >
                  <div className="flex min-w-0 flex-1 items-center gap-sm">
                    <Avatar
                      src={member.avatarFileId ? api.files.contentURL(member.avatarFileId) : ""}
                      fallback={initialOf(member)}
                      aria-hidden="true"
                      className={cn(
                        "size-10 border border-line text-sm text-ink",
                        member.status === "disabled" && "opacity-60",
                      )}
                    />

                    <div className="min-w-0">
                      <div className="flex flex-wrap items-center gap-x-sm gap-y-2xs">
                        <span className="truncate text-sm font-semibold text-ink">{name}</span>
                        {isSelf ? <Badge>{t("admin.users.you")}</Badge> : null}
                        {member.role === "member" ? null : (
                          <Badge tone={roleTone(member.role)}>{t(roleKey(member.role))}</Badge>
                        )}
                        {member.status === "disabled" ? (
                          <Badge tone="danger">{t("admin.users.statuses.disabled")}</Badge>
                        ) : null}
                      </div>
                      <p
                        className={cn(
                          "mt-2xs flex min-w-0 flex-wrap items-center gap-x-sm gap-y-2xs text-xs text-muted sm:flex-nowrap",
                          member.status === "disabled" && "opacity-60",
                        )}
                      >
                        <span className="max-w-[12rem] shrink-0 truncate">@{member.username}</span>
                        <span aria-hidden="true">·</span>
                        <span className="min-w-0 flex-1 truncate" title={member.email || undefined}>
                          {member.email || t("admin.users.noEmail")}
                        </span>
                      </p>
                    </div>
                  </div>

                  <div className="flex shrink-0 items-center gap-sm">
                    <div className="ml-auto flex items-center gap-xs">
                      {canEditStatus ? (
                        member.status === "active" ? (
                          <Button
                            type="button"
                            variant="outline"
                            size="sm"
                            onClick={() => setDisableTarget(member)}
                          >
                            {t("admin.users.actions.disable")}
                          </Button>
                        ) : (
                          <Button
                            type="button"
                            variant="outline"
                            size="sm"
                            disabled={statusPending}
                            onClick={() =>
                              statusMutation.mutate({ id: member.id, name, status: "active" })
                            }
                          >
                            {t("admin.users.actions.enable")}
                          </Button>
                        )
                      ) : null}

                      {canEditRole || canTransfer || canPurge ? (
                        <Menu>
                          <MenuTrigger
                            render={
                              <Button
                                type="button"
                                variant="ghost"
                                size="icon"
                                className="size-8"
                                aria-label={t("admin.users.actions.more", { name })}
                              />
                            }
                          >
                            <MoreHorizontal size={18} aria-hidden="true" />
                          </MenuTrigger>
                          <MenuContent>
                            {canEditRole ? (
                              <MenuItem
                                disabled={rolePending}
                                onClick={() =>
                                  roleMutation.mutate({
                                    id: member.id,
                                    name,
                                    role: member.role === "admin" ? "member" : "admin",
                                  })
                                }
                              >
                                {member.role === "admin" ? (
                                  <Shield size={14} aria-hidden="true" />
                                ) : (
                                  <ShieldCheck size={14} aria-hidden="true" />
                                )}
                                {member.role === "admin"
                                  ? t("admin.users.actions.makeMember")
                                  : t("admin.users.actions.makeAdmin")}
                              </MenuItem>
                            ) : null}
                            {canTransfer ? (
                              <MenuItem onClick={() => setTransferTarget(member)}>
                                <Crown size={14} aria-hidden="true" />
                                {t("admin.users.actions.transfer")}
                              </MenuItem>
                            ) : null}
                            {canPurge ? (
                              <>
                                {canEditRole || canTransfer ? <MenuSeparator /> : null}
                                <MenuItem tone="danger" onClick={() => setPurgeTarget(member)}>
                                  <Trash2 size={14} aria-hidden="true" />
                                  {t("admin.users.actions.purge")}
                                </MenuItem>
                              </>
                            ) : null}
                          </MenuContent>
                        </Menu>
                      ) : null}
                    </div>
                    <time
                      className={cn(
                        "min-w-[6.5rem] text-right text-xs text-muted tabular-nums",
                        member.status === "disabled" && "opacity-60",
                      )}
                      dateTime={member.createTime}
                      title={formatDateTime(member.createTime, i18n.language)}
                    >
                      {t("admin.users.created", {
                        date: formatDay(member.createTime, i18n.language),
                      })}
                    </time>
                  </div>
                </li>
              );
            })}
          </ul>
          {users.hasNextPage ? (
            <div className="flex justify-end border-t border-line px-lg py-md">
              <Button
                type="button"
                variant="outline"
                size="sm"
                disabled={users.isFetchingNextPage}
                onClick={() => void users.fetchNextPage()}
              >
                {users.isFetchingNextPage ? t("common.loading") : t("admin.users.loadMore")}
              </Button>
            </div>
          ) : null}
        </Section>
      )}

      <ConfirmDialog
        open={disableTarget !== null}
        onOpenChange={(open) => {
          if (!open) setDisableTarget(null);
        }}
        title={t("admin.users.disable.title")}
        description={
          disableTarget
            ? t("admin.users.disable.description", { name: displayNameOf(disableTarget) })
            : undefined
        }
        cancelLabel={t("common.cancel")}
        confirmLabel={
          statusMutation.isPending
            ? t("admin.users.disable.pending")
            : t("admin.users.actions.disable")
        }
        tone="danger"
        pending={statusMutation.isPending}
        onConfirm={() => {
          if (!disableTarget) return;
          statusMutation.mutate(
            { id: disableTarget.id, name: displayNameOf(disableTarget), status: "disabled" },
            { onSuccess: () => setDisableTarget(null) },
          );
        }}
      />

      <ConfirmDialog
        open={transferTarget !== null}
        onOpenChange={(open) => {
          if (!open) setTransferTarget(null);
        }}
        title={t("admin.users.transfer.title")}
        description={
          transferTarget
            ? t("admin.users.transfer.description", { name: displayNameOf(transferTarget) })
            : undefined
        }
        cancelLabel={t("common.cancel")}
        confirmLabel={
          transferMutation.isPending
            ? t("admin.users.transfer.pending")
            : t("admin.users.transfer.confirm")
        }
        tone="danger"
        pending={transferMutation.isPending}
        onConfirm={() => {
          if (!transferTarget) return;
          void stepUp
            .run(
              async () => {
                await transferMutation.mutateAsync({
                  id: transferTarget.id,
                  name: displayNameOf(transferTarget),
                  version: transferTarget.version,
                });
                setTransferTarget(null);
              },
              { actions: ["user.transfer"] },
            )
            .catch((error: unknown) => {
              if (!(error instanceof StepUpCancelled)) setTransferTarget(null);
            });
        }}
      />

      {purgeTarget ? (
        <PurgeUserDialog user={purgeTarget} onClose={() => setPurgeTarget(null)} />
      ) : null}
    </div>
  );
}

interface PurgeUserDialogProps {
  user: User;
  onClose: () => void;
}

/**
 * Purging is irreversible, so the confirmation is a typed username rather than
 * a single click.
 */
function PurgeUserDialog({ user, onClose }: PurgeUserDialogProps) {
  const { t } = useTranslation();
  const purge = usePurgeUser();
  const stepUp = useStepUp();
  const [confirmation, setConfirmation] = useState("");
  const name = displayNameOf(user);
  const matches = confirmation === user.username;

  const submit = (event: FormEvent<HTMLFormElement>) => {
    event.preventDefault();
    if (!matches || purge.isPending) return;
    void stepUp
      .run(
        async () => {
          await purge.mutateAsync({ id: user.id, name, confirmUsername: confirmation });
          onClose();
        },
        { actions: ["user.purge"] },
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
        <DialogTitle>{t("admin.users.purge.title")}</DialogTitle>
        <DialogDescription>{t("admin.users.purge.description", { name })}</DialogDescription>
        <form className="flex flex-col gap-md" onSubmit={submit} noValidate>
          <Field>
            <FieldLabel>
              {t("admin.users.purge.confirmLabel", { username: user.username })}
            </FieldLabel>
            <FieldControl
              id="purge-confirmation"
              autoComplete="off"
              autoCapitalize="none"
              spellCheck={false}
              value={confirmation}
              onChange={(event) => setConfirmation(event.target.value)}
            />
            <FieldDescription>{t("admin.users.purge.confirmHint")}</FieldDescription>
          </Field>

          <div className="flex justify-end gap-sm">
            <DialogClose render={<Button type="button" variant="outline" size="sm" />}>
              {t("common.cancel")}
            </DialogClose>
            <Button type="submit" variant="danger" size="sm" disabled={!matches || purge.isPending}>
              {purge.isPending ? t("admin.users.purge.pending") : t("admin.users.purge.confirm")}
            </Button>
          </div>
        </form>
      </DialogContent>
    </Dialog>
  );
}
