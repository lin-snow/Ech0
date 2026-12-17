import { useCallback, useEffect, useRef, useState } from "react";
import type { Ech0File, LivePhotoFamily, MotionRole } from "@ech0/api-client";
import { useTranslation } from "react-i18next";
import { api } from "@/api/client";
import { useUploadStorage } from "@/features/uploads/useUploadStorage";
import { needsHeicPreparation, prepareImageSources } from "@/lib/media/heic/prepare";
import { toast } from "@/lib/toast";
import { WasmHeicTranscoder } from "@/lib/media/heic/wasmTranscoder";
import {
  rejectionOf,
  type AttachmentError,
  type AttachmentRejection,
  type ComposerAttachment,
  type MediaKind,
} from "./model/draft";

const REJECTION_KEYS = {
  kind: "composer.attachment.reject.kind",
  type: "composer.attachment.reject.type",
  image: "composer.attachment.reject.image",
  single: "composer.attachment.reject.single",
  livePair: "composer.attachment.live.needsPair",
  liveSingle: "composer.attachment.live.needsSingle",
} as const satisfies Record<AttachmentRejection, string>;

const REJECTION_MAX = {
  kind: 0,
  type: 0,
  image: 9,
  single: 1,
  livePair: 2,
  liveSingle: 1,
} as const satisfies Record<AttachmentRejection, number>;

/** Files reach the Echo still-first so a live photo reads in the right order. */
const ROLE_ORDER: Record<MotionRole, number> = { still: 0, video: 1, motion: 1 };

const wasmHeicTranscoder = new WasmHeicTranscoder();

function initialStatus(sources: readonly File[]): ComposerAttachment["status"] {
  return needsHeicPreparation(sources) ? "preparing" : "uploading";
}

const LIVE_REASON_KEYS: Record<string, AttachmentError> = {
  no_embedded_video: "composer.attachment.live.reason.noEmbeddedVideo",
  identifier_mismatch: "composer.attachment.live.reason.identifierMismatch",
  missing_identifier: "composer.attachment.live.reason.missingIdentifier",
  wrong_kind: "composer.attachment.live.reason.wrongKind",
};

export interface AttachmentDrafts {
  attachments: ComposerAttachment[];
  uploading: boolean;
  failed: boolean;
  add: (kind: MediaKind, files: FileList | readonly File[], family?: LivePhotoFamily) => void;
  remove: (id: string) => void;
  retry: (id: string) => void;
  move: (id: string, direction: -1 | 1) => void;
  clear: () => void;
  /** The server accepted every current row; they are no longer this session's. */
  persist: () => void;
}

/** Deletes are best effort: an orphaned file is cheaper than a failed removal. */
function discard(ids: readonly string[]) {
  for (const id of ids) void api.files.remove(id).catch(() => {});
}

export interface UseAttachmentsOptions {
  /** Rows already stored on the Echo being edited. */
  initial?: readonly ComposerAttachment[];
  /** Delete uploads this editor never saved when it unmounts. */
  disposeOnUnmount?: boolean;
}

export function useAttachments({
  initial = [],
  disposeOnUnmount = false,
}: UseAttachmentsOptions = {}): AttachmentDrafts {
  const { t } = useTranslation();
  const { storage } = useUploadStorage();
  const storageId = storage?.id;
  const [attachments, setAttachments] = useState<ComposerAttachment[]>(() => [...initial]);
  /** Handlers mutate several rows before React renders; state alone is a render behind. */
  const rows = useRef<ComposerAttachment[]>([...initial]);
  const controllers = useRef(new Map<string, AbortController>());

  const commit = useCallback((next: ComposerAttachment[]) => {
    rows.current = next;
    setAttachments(next);
  }, []);

  const patch = useCallback(
    (id: string, values: Partial<ComposerAttachment>) => {
      commit(rows.current.map((row) => (row.id === id ? { ...row, ...values } : row)));
    },
    [commit],
  );

  const uploadAll = useCallback(
    async (row: ComposerAttachment, sources: readonly File[], controller: AbortController) => {
      const progress = new Map<number, number>();
      const files = await Promise.all(
        sources.map((source, index) =>
          api.files
            .upload([source], {
              storageId,
              signal: controller.signal,
              onProgress: (value) => {
                progress.set(index, value);
                const total = [...progress.values()].reduce((sum, value) => sum + value, 0);
                if (!controller.signal.aborted) {
                  patch(row.id, { progress: Math.round(total / sources.length) });
                }
              },
            })
            .then(([file]) => {
              if (!file?.id) throw new Error("upload returned no file");
              return file;
            }),
        ),
      );
      return files;
    },
    [patch, storageId],
  );

  const settle = useCallback(
    (row: ComposerAttachment, files: Ech0File[], parts: ComposerAttachment["parts"]) => {
      const stillIndex = parts.findIndex((part) => part.role === "still");
      const still = stillIndex >= 0 ? files[stillIndex] : files[0];
      patch(row.id, {
        status: "ready",
        progress: 100,
        previewFileId: still?.id ?? null,
        parts,
        name: still?.name || row.name,
        size: parts.length === files.length ? files.reduce((sum, file) => sum + file.size, 0) : row.size,
        error: undefined,
      });
    },
    [patch],
  );

  const start = useCallback(
    async (row: ComposerAttachment) => {
      if (row.sources.length === 0) return;
      const controller = new AbortController();
      controllers.current.set(row.id, controller);
      let files: Ech0File[] = [];
      try {
        const prepared = await prepareImageSources(row.sources, {
          signal: controller.signal,
          transcoder: wasmHeicTranscoder,
        });
        if (controller.signal.aborted) return;
        patch(row.id, { status: "uploading", progress: 0 });
        files = await uploadAll(row, prepared, controller);
        if (controller.signal.aborted) return;
        if (row.kind !== "live") {
          const [file] = files;
          if (!file) throw new Error("upload returned no file");
          settle(row, files, [{ fileId: file.id }]);
          return;
        }

        const verdict = await api.files.analyzeLivePhoto(
          row.family ?? "android",
          files.map((file) => file.id),
        );
        if (!verdict.detected) {
          discard(files.map((file) => file.id));
          patch(row.id, {
            status: "failed",
            progress: 0,
            error: LIVE_REASON_KEYS[verdict.reason ?? "wrong_kind"],
          });
          return;
        }

        const parts = (verdict.files ?? [])
          .map((file) => ({ fileId: file.fileId, role: file.role }))
          .sort((left, right) => ROLE_ORDER[left.role] - ROLE_ORDER[right.role]);
        if (parts.length === 0) throw new Error("live photo verdict carried no files");
        settle(row, files, parts);
      } catch {
        if (controller.signal.aborted) return;
        discard(files.map((file) => file.id));
        patch(row.id, { status: "failed", progress: 0, error: "composer.attachment.failed" });
      } finally {
        controllers.current.delete(row.id);
      }
    },
    [patch, settle, uploadAll],
  );

  const add = useCallback(
    (kind: MediaKind, input: FileList | readonly File[], family: LivePhotoFamily = "android") => {
      const files = input instanceof FileList ? Array.from(input) : [...input];
      if (files.length === 0) return;

      const rejection = rejectionOf(rows.current, kind, files, family);
      if (rejection) {
        toast.info(
          t(REJECTION_KEYS[rejection], {
            max: REJECTION_MAX[rejection],
          }),
        );
        return;
      }

      // A row is one asset, so a multi-image pick becomes one row per file.
      // A Live Photo is the exception: its pair stays together in one row.
      const groups: File[][] = kind === "live" ? [files] : files.map((file) => [file]);
      const added: ComposerAttachment[] = groups.map((sources) => {
        const [first] = sources;
        if (!first) throw new Error("attachment row needs a source");
        return {
          id: crypto.randomUUID(),
          kind,
          name: first.name,
          size: sources.reduce((sum, file) => sum + file.size, 0),
          status: initialStatus(sources),
          progress: 0,
          previewFileId: null,
          parts: [],
          sources,
          family: kind === "live" ? family : undefined,
        };
      });
      commit([...rows.current, ...added]);
      for (const row of added) void start(row);
    },
    [commit, start, t],
  );

  const remove = useCallback(
    (id: string) => {
      controllers.current.get(id)?.abort();
      controllers.current.delete(id);
      const row = rows.current.find((candidate) => candidate.id === id);
      if (!row?.persisted) discard(row?.parts.map((part) => part.fileId) ?? []);
      commit(rows.current.filter((candidate) => candidate.id !== id));
    },
    [commit],
  );

  const retry = useCallback(
    (id: string) => {
      const row = rows.current.find((candidate) => candidate.id === id);
      if (!row || row.status !== "failed") return;
      patch(id, { status: initialStatus(row.sources), progress: 0, error: undefined, parts: [] });
      void start(row);
    },
    [patch, start],
  );

  const move = useCallback(
    (id: string, direction: -1 | 1) => {
      const next = [...rows.current];
      const index = next.findIndex((row) => row.id === id);
      const target = index + direction;
      const current = next[index];
      const sibling = next[target];
      if (!current || !sibling) return;
      next[index] = sibling;
      next[target] = current;
      commit(next);
    },
    [commit],
  );

  const clear = useCallback(() => {
    for (const controller of controllers.current.values()) controller.abort();
    controllers.current.clear();
    discard(
      rows.current
        .filter((row) => !row.persisted)
        .flatMap((row) => row.parts.map((part) => part.fileId)),
    );
    commit([]);
  }, [commit]);

  const persist = useCallback(() => {
    commit(rows.current.map((row) => ({ ...row, persisted: true })));
  }, [commit]);

  const dispose = useCallback(() => {
    for (const controller of controllers.current.values()) controller.abort();
    discard(
      rows.current
        .filter((row) => !row.persisted)
        .flatMap((row) => row.parts.map((part) => part.fileId)),
    );
  }, []);

  useEffect(() => {
    if (!disposeOnUnmount) return;
    return dispose;
  }, [dispose, disposeOnUnmount]);

  return {
    attachments,
    uploading: attachments.some((row) => row.status === "preparing" || row.status === "uploading"),
    failed: attachments.some((row) => row.status === "failed"),
    add,
    remove,
    retry,
    move,
    clear,
    persist,
  };
}
