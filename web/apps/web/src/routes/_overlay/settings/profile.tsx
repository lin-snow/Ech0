import { Button } from "@ech0/ui/button";
import { Field, FieldLabel } from "@ech0/ui/field";
import { Input } from "@ech0/ui/input";
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { Link, createFileRoute } from "@tanstack/react-router";
import type { Session } from "@ech0/api-client";
import { Camera, ChevronRight, Loader2, LogOut, Pencil, Shield } from "lucide-react";
import { useRef, useState } from "react";
import { useTranslation } from "react-i18next";
import { api } from "../../../api/client";
import { errorMessageKey } from "../../../api/errors";
import { sessionKeys } from "../../../api/keys";
import { sessionQuery } from "../../../api/session";
import { useLogout } from "../../../features/auth";
import {
  exceedsStorageLimit,
  pickUploadStorage,
  storageKindLabel,
  uploadStoragesQuery,
} from "../../../features/uploads/api";
import { isAdministrator } from "../../../lib/auth";
import { formatBytes } from "../../../lib/date";
import { Avatar } from "../../../shared/ui/Avatar";
import { toast } from "../../../lib/toast";

const EMAIL_RE = /^[^\s@]+@[^\s@]+\.[^\s@]+$/;

export const Route = createFileRoute("/_overlay/settings/profile")({
  component: ProfileSettings,
});

/**
 * The account tab: identity, the profile fields the API can write, and the two
 * account actions. The page reads as a profile until "Edit" is pressed; the
 * drafts are seeded from the session at that moment, so an avatar upload never
 * carries half-typed edits and a late session never leaves the form blank.
 */
function ProfileSettings() {
  const { t } = useTranslation();
  const queryClient = useQueryClient();
  const { data: session } = useQuery(sessionQuery);
  const storages = useQuery(uploadStoragesQuery);
  const logout = useLogout();
  const avatarInput = useRef<HTMLInputElement>(null);

  const [editing, setEditing] = useState(false);
  const [draft, setDraft] = useState({ username: "", nickname: "", email: "" });

  const user = session?.user;
  const displayName = user?.nickname?.trim() || user?.username?.trim() || "?";
  const handle = user?.username ?? "";
  const email = user?.email?.trim() ?? "";
  const administrator = session ? isAdministrator(session) : false;
  const avatarUrl = user?.avatarFileId ? api.files.contentURL(user.avatarFileId) : null;

  // Avatars are instance-bound assets, so they default to BlobFS when present.
  const avatarStorage = pickUploadStorage(storages.data?.storages ?? [], "blob");

  const trimmed = {
    username: draft.username.trim(),
    nickname: draft.nickname.trim(),
    email: draft.email.trim(),
  };
  const usernameMissing = trimmed.username === "";
  const emailInvalid = trimmed.email !== "" && !EMAIL_RE.test(trimmed.email);
  const dirty =
    trimmed.username !== (user?.username ?? "") ||
    trimmed.nickname !== (user?.nickname ?? "") ||
    trimmed.email !== (user?.email ?? "");

  const uploadAvatar = useMutation({
    mutationFn: async (file: File) => {
      if (!session || !avatarStorage) throw new Error(t("uploads.noStorage"));
      const [uploaded] = await api.files.upload([file], { storageId: avatarStorage.id });
      if (!uploaded) throw new Error("upload did not return a file");

      await api.users.updateCurrent({
        username: session.user.username,
        nickname: session.user.nickname,
        email: session.user.email,
        avatarFileId: uploaded.id,
        locale: session.user.locale,
        timezone: session.user.timeZone,
        expectedVersion: String(session.user.version),
      });
      return uploaded;
    },
    onSuccess: () => {
      void queryClient.invalidateQueries({ queryKey: sessionKeys.all });
      toast.success(t("uploads.avatarUploaded"));
    },
    onError: (error) => {
      toast.error(t("error.title"), t(errorMessageKey(error)));
    },
  });

  const saveProfile = useMutation({
    mutationFn: () => {
      if (!user) throw new Error("no session");
      return api.users.updateCurrent({
        username: trimmed.username,
        nickname: trimmed.nickname,
        email: trimmed.email,
        avatarFileId: user.avatarFileId,
        locale: user.locale,
        timezone: user.timeZone,
        expectedVersion: String(user.version),
      });
    },
    onSuccess: (next) => {
      queryClient.setQueryData(sessionKeys.all, (previous: Session | null) =>
        previous ? { ...previous, user: next } : previous,
      );
      setEditing(false);
      toast.success(t("settings.saved"));
    },
    onError: (error) => {
      toast.error(t("error.title"), t(errorMessageKey(error)));
    },
  });

  const startEditing = () => {
    if (!user) return;
    setDraft({
      username: user.username,
      nickname: user.nickname ?? "",
      email: user.email ?? "",
    });
    setEditing(true);
  };

  const pickAvatar = (file: File) => {
    if (!avatarStorage) {
      toast.error(t("error.title"), t("uploads.noStorage"));
      return;
    }
    if (exceedsStorageLimit(avatarStorage, file.size)) {
      toast.error(
        t("error.title"),
        t("uploads.exceedsLimit", {
          name: avatarStorage.label || t(storageKindLabel(avatarStorage.type)),
          size: formatBytes(avatarStorage.maxObjectSize),
        }),
      );
      return;
    }
    uploadAvatar.mutate(file);
  };

  const avatarBusy = uploadAvatar.isPending;

  return (
    <div className="flex max-w-[28rem] flex-col gap-lg py-1">
      <div className="flex items-start gap-md">
        <div className="relative shrink-0">
          <Avatar
            src={avatarUrl ?? ""}
            fallback={Array.from(displayName)[0] ?? "?"}
            aria-hidden="true"
            className="size-12 text-base"
          />
          <button
            type="button"
            aria-label={t("uploads.changeAvatar")}
            title={t("uploads.changeAvatar")}
            aria-busy={avatarBusy || undefined}
            disabled={avatarBusy || storages.isPending || !user}
            onClick={() => avatarInput.current?.click()}
            className="absolute -right-0.5 -bottom-0.5 grid size-5 place-items-center rounded-full border border-line bg-surface text-ink-2 transition-colors hover:border-line-strong hover:text-ink disabled:border-line disabled:text-muted"
          >
            {avatarBusy ? (
              <Loader2 className="size-3 animate-spin" aria-hidden="true" />
            ) : (
              <Camera className="size-3" aria-hidden="true" />
            )}
          </button>
          <input
            ref={avatarInput}
            type="file"
            accept="image/*"
            className="sr-only"
            tabIndex={-1}
            onChange={(event) => {
              const file = event.target.files?.[0];
              event.target.value = "";
              if (file) pickAvatar(file);
            }}
          />
        </div>

        <div className="flex min-w-0 flex-1 flex-col gap-2xs pt-2xs">
          <span className="truncate text-base leading-tight font-semibold">{displayName}</span>
          <span className="truncate text-xs text-muted">
            {handle ? `@${handle}` : null}
            {handle && (email || !user) ? <span aria-hidden="true"> · </span> : null}
            {email || (user ? t("settings.noEmail") : null)}
          </span>
        </div>

        {editing || !user ? null : (
          <Button type="button" variant="outline" size="sm" onClick={startEditing}>
            <Pencil size={13} aria-hidden="true" />
            {t("settings.edit")}
          </Button>
        )}
      </div>

      {editing ? (
        <form
          noValidate
          className="flex flex-col gap-md border-t border-line pt-lg"
          onSubmit={(event) => {
            event.preventDefault();
            if (usernameMissing || emailInvalid || !dirty) return;
            saveProfile.mutate();
          }}
          onKeyDown={(event) => {
            // Escape leaves the editor, not the whole settings sheet.
            if (event.key === "Escape" && !saveProfile.isPending) {
              event.preventDefault();
              event.stopPropagation();
              setEditing(false);
            }
          }}
        >
          <Field>
            <FieldLabel>{t("settings.fields.username")}</FieldLabel>
            <Input
              value={draft.username}
              autoComplete="username"
              required
              aria-invalid={usernameMissing || undefined}
              onChange={(event) => setDraft({ ...draft, username: event.target.value })}
            />
            {usernameMissing ? (
              <p className="text-xs text-danger" role="alert">
                {t("settings.errors.username")}
              </p>
            ) : null}
          </Field>

          <Field>
            <FieldLabel>{t("settings.fields.nickname")}</FieldLabel>
            <Input
              value={draft.nickname}
              autoComplete="nickname"
              onChange={(event) => setDraft({ ...draft, nickname: event.target.value })}
            />
          </Field>

          <Field>
            <FieldLabel>{t("settings.fields.email")}</FieldLabel>
            <Input
              type="email"
              value={draft.email}
              autoComplete="email"
              aria-invalid={emailInvalid || undefined}
              onChange={(event) => setDraft({ ...draft, email: event.target.value })}
            />
            {emailInvalid ? (
              <p className="text-xs text-danger" role="alert">
                {t("settings.errors.email")}
              </p>
            ) : null}
          </Field>

          <div className="flex items-center justify-end gap-sm pt-2xs">
            <Button
              type="button"
              variant="ghost"
              onClick={() => setEditing(false)}
              disabled={saveProfile.isPending}
            >
              {t("common.cancel")}
            </Button>
            <Button type="submit" disabled={!dirty || usernameMissing || emailInvalid}>
              {saveProfile.isPending ? t("common.saving") : t("common.save")}
            </Button>
          </div>
        </form>
      ) : null}

      <div className="flex flex-col gap-2xs border-t border-line pt-sm">
        {administrator ? (
          <Link
            to="/admin"
            className="flex items-center gap-sm rounded-control bg-sky-500/10 px-sm py-sm text-sm font-medium text-sky-600 transition-colors hover:bg-sky-500/15"
          >
            <Shield size={15} aria-hidden="true" />
            {t("nav.admin")}
            <ChevronRight size={15} className="ml-auto text-sky-600/70" aria-hidden="true" />
          </Link>
        ) : null}

        <button
          type="button"
          disabled={logout.isPending}
          onClick={() => logout.mutate()}
          className="flex items-center gap-sm rounded-control bg-danger/10 px-sm py-sm text-left text-sm font-medium text-danger transition-colors hover:bg-danger/15 disabled:opacity-60"
        >
          <LogOut size={15} aria-hidden="true" />
          {t("nav.logout")}
        </button>
      </div>
    </div>
  );
}
