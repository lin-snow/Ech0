import type { EchoExtensionDraft, Visibility } from "@ech0/api-client";
import { Button } from "@ech0/ui/button";
import { Dialog, DialogContent, DialogDescription, DialogTitle } from "@ech0/ui/dialog";
import { Menu, MenuContent, MenuItem, MenuTrigger } from "@ech0/ui/menu";
import { ChevronDown, ChevronsUpDown, Eye, Loader2, Paperclip, Puzzle } from "lucide-react";
import { useState } from "react";
import { useTranslation } from "react-i18next";
import { api } from "@/api/client";
import { errorMessageKey } from "@/api/errors";
import { useSession } from "@/api/session";
import { useCreateEchoMutation, useUpdateEchoMutation } from "@/entities/echo";
import { TagPicker } from "@/features/tags";
import { toast } from "@/lib/toast";
import { Avatar } from "@/shared/ui/Avatar";
import { MarkdownContent } from "@/shared/ui/MarkdownContent";
import type { TagRef } from "@/shared/ui/TagLink";
import {
  publishBlocker,
  toEchoDraft,
  type ComposerAttachment,
  type ComposerState,
  type PublishBlocker,
} from "../model/draft";
import { useAttachments } from "../useAttachments";
import { AttachmentPanel } from "./AttachmentPanel";
import { ComposerAction } from "./ComposerAction";
import { ExtensionPanel } from "./ExtensionPanel";
import { VisibilityMenu } from "./VisibilityMenu";

const BLOCKER_KEYS = {
  empty: "composer.blocked.empty",
  preparing: "composer.blocked.preparing",
  uploading: "composer.blocked.uploading",
  failed: "composer.blocked.failed",
} as const satisfies Record<PublishBlocker, string>;

type ComposerMode = "write" | "extension" | "attachment";

export type ComposerSurface = "timeline" | "dialog";

/** The values an existing Echo already holds, as the composer edits them. */
export interface ComposerInitial {
  content: string;
  attachments: readonly ComposerAttachment[];
  tags: readonly TagRef[];
  visibility: Visibility;
  extension: EchoExtensionDraft | null;
}

export interface EchoComposerEditing {
  /** The Echo this composer saves instead of creating. */
  id: string;
  initial: ComposerInitial;
}

export interface EchoComposerProps {
  /**
   * The timeline shows a bare input; the dialog adds the author's avatar and
   * name above it.
   */
  surface?: ComposerSurface;
  /** Called after an Echo is published or saved, so a hosting dialog can close. */
  onPublished?: () => void;
  /** Present when the composer edits an existing Echo rather than creating one. */
  editing?: EchoComposerEditing;
  /** Cancel an edit without touching the stored Echo. */
  onCancel?: () => void;
}

/**
 * The home composer: write, attach, tag, and pick who reads it. The extension
 * and attachment editors take over the card instead of floating over it, so a
 * half-finished editor is one `返回` away from the text it belongs to.
 */
export function EchoComposer({
  surface = "timeline",
  onPublished,
  editing,
  onCancel,
}: EchoComposerProps) {
  const { t } = useTranslation();
  const session = useSession();
  const attachments = useAttachments({
    initial: editing?.initial.attachments,
    disposeOnUnmount: Boolean(editing),
  });
  const [content, setContent] = useState(editing?.initial.content ?? "");
  const [tags, setTags] = useState<TagRef[]>(editing ? [...editing.initial.tags] : []);
  const [visibility, setVisibility] = useState<Visibility>(
    editing?.initial.visibility ?? "public",
  );
  const [extension, setExtension] = useState<EchoExtensionDraft | null>(
    editing?.initial.extension ?? null,
  );
  const [mode, setMode] = useState<ComposerMode>("write");
  const [preview, setPreview] = useState(false);

  const create = useCreateEchoMutation({
    onSuccess: () => {
      toast.success(t("timeline.published"));
      setContent("");
      setTags([]);
      setExtension(null);
      attachments.clear();
      onPublished?.();
    },
    onError: (error) => toast.error(t("error.title"), t(errorMessageKey(error))),
  });
  const update = useUpdateEchoMutation({
    onSuccess: () => {
      toast.success(t("echoCard.actions.saved"));
      attachments.persist();
      onPublished?.();
    },
    onError: (error) => toast.error(t("error.title"), t(errorMessageKey(error))),
  });

  const creating = create.isPending;
  const updating = update.isPending;
  const user = session.data?.user;
  if (!user) return null;

  const state: ComposerState = {
    content,
    attachments: attachments.attachments,
    tags,
    visibility,
    extension,
  };
  const blocker = publishBlocker(state);
  const name = user.nickname || user.username;

  const saving = creating || updating;

  const publish = () => {
    if (blocker) {
      toast.info(t(BLOCKER_KEYS[blocker]));
      return;
    }
    const draft = toEchoDraft(state);
    if (!editing) {
      create.mutate(draft);
      return;
    }
    // The endpoint replaces the whole aggregate; write every field this
    // composer owns so attachments, tags, visibility, and the card survive.
    update.mutate({
      id: editing.id,
      content: draft.content,
      attachments: draft.attachments,
      tagIds: draft.tagIds,
      visibility: draft.visibility,
      extension: state.extension,
    });
  };

  const toggleTag = (tag: TagRef) => {
    setTags((current) =>
      current.some((item) => item.id === tag.id)
        ? current.filter((item) => item.id !== tag.id)
        : [...current, tag],
    );
  };

  return (
    <section
      className={
        surface === "dialog"
          ? "flex flex-col gap-md"
          : "flex flex-col gap-sm border-b border-line px-lg py-md"
      }
      aria-label={t("composer.title")}
    >
      {mode === "extension" ? (
        <ExtensionPanel
          value={extension}
          onChange={setExtension}
          onBack={() => setMode("write")}
        />
      ) : mode === "attachment" ? (
        <AttachmentPanel drafts={attachments} onBack={() => setMode("write")} />
      ) : (
        <>
          {surface === "dialog" ? (
            <div className="flex gap-md">
              <Avatar
                src={user.avatarFileId ? api.files.contentURL(user.avatarFileId) : undefined}
                fallback={name.slice(0, 1).toUpperCase()}
              />
              <div className="flex min-w-0 flex-1 flex-col gap-xs">
                <span className="text-sm font-medium text-ink">{name}</span>
                <textarea
                  value={content}
                  onChange={(event) => setContent(event.target.value)}
                  placeholder={t("composer.placeholder")}
                  aria-label={t("composer.placeholder")}
                  rows={1}
                  className="field-sizing-content max-h-64 min-h-24 w-full resize-none overflow-y-auto border-0 bg-transparent p-0 text-feed text-ink placeholder:text-muted focus:outline-none"
                />
              </div>
            </div>
          ) : (
            <textarea
              value={content}
              onChange={(event) => setContent(event.target.value)}
              placeholder={t("composer.placeholder")}
              aria-label={t("composer.placeholder")}
              rows={1}
              className="field-sizing-content max-h-64 min-h-24 w-full resize-none overflow-y-auto border-0 bg-transparent p-0 text-feed text-ink placeholder:text-muted focus:outline-none"
            />
          )}

          <footer className="flex flex-wrap items-center gap-sm">
            <TagPicker
              trigger={
                <button
                  type="button"
                  aria-label={t("composer.tags.pick")}
                  className="flex h-8 w-full min-w-0 items-center gap-sm border border-line px-sm text-sm text-ink transition-colors hover:border-line-strong focus-visible:outline-2 focus-visible:-outline-offset-1 focus-visible:outline-ink data-[popup-open=true]:border-ink sm:w-44"
                >
                  {tags.length === 0 ? (
                    <span className="text-muted">{t("composer.tags.pick")}</span>
                  ) : (
                    <span className="min-w-0 flex-1 truncate text-start">
                      {tags.map((tag) => `#${tag.label}`).join(" ")}
                    </span>
                  )}
                  <ChevronsUpDown
                    size={13}
                    strokeWidth={1.75}
                    className="ms-auto shrink-0 text-muted"
                    aria-hidden="true"
                  />
                </button>
              }
              selected={tags}
              onToggle={toggleTag}
            />

            <div className="flex items-center gap-2xs">
              <ComposerAction
                label={t("composer.actions.extension")}
                active={extension !== null}
                onClick={() => setMode("extension")}
              >
                <Puzzle strokeWidth={1.75} aria-hidden="true" />
              </ComposerAction>
              <ComposerAction
                label={t("composer.actions.attachment")}
                badge={attachments.attachments.length || undefined}
                onClick={() => setMode("attachment")}
              >
                <Paperclip strokeWidth={1.75} aria-hidden="true" />
              </ComposerAction>
              <VisibilityMenu value={visibility} onChange={setVisibility} />
            </div>

            <div className="ms-auto flex">
              {editing && onCancel ? (
                <Button type="button" variant="outline" disabled={saving} onClick={onCancel}>
                  {t("common.cancel")}
                </Button>
              ) : null}
              <Button
                type="button"
                disabled={saving}
                className={editing && onCancel ? "border-s-0" : "border-e-0"}
                onClick={publish}
              >
                {saving ? (
                  <Loader2 size={14} className="animate-spin" aria-hidden="true" />
                ) : null}
                {editing
                  ? updating
                    ? t("echoCard.actions.saving")
                    : t("echoCard.actions.save")
                  : t("timeline.publish")}
              </Button>
              <Menu>
                <MenuTrigger
                  render={
                    <button
                      type="button"
                      aria-label={t("composer.more")}
                      className="flex size-8 items-center justify-center border border-s-0 border-accent bg-accent text-on-accent transition-colors hover:bg-accent-strong focus-visible:outline-2 focus-visible:-outline-offset-1 focus-visible:outline-ink"
                    />
                  }
                >
                  <ChevronDown size={14} strokeWidth={2} aria-hidden="true" />
                </MenuTrigger>
                <MenuContent side="top" align="end" className="w-40">
                  <MenuItem onClick={() => setPreview(true)}>
                    <Eye size={14} strokeWidth={1.75} aria-hidden="true" />
                    {t("composer.preview")}
                  </MenuItem>
                </MenuContent>
              </Menu>
            </div>
          </footer>
        </>
      )}

      <Dialog open={preview} onOpenChange={setPreview}>
        <DialogContent className="max-w-[36rem]">
          <DialogTitle>{t("composer.previewTitle")}</DialogTitle>
          {content.trim() ? (
            <div className="text-feed text-ink">
              <MarkdownContent source={content} profile="echo" collapse={false} />
            </div>
          ) : (
            <DialogDescription>{t("composer.previewEmpty")}</DialogDescription>
          )}
          {tags.length > 0 ? (
            <p className="flex flex-wrap gap-sm text-sm text-muted">
              {tags.map((tag) => (
                <span key={tag.id}>#{tag.label}</span>
              ))}
            </p>
          ) : null}
        </DialogContent>
      </Dialog>
    </section>
  );
}
