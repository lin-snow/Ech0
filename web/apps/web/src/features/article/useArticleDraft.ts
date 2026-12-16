import { useQueryClient } from "@tanstack/react-query";
import type { Echo } from "@ech0/api-client";
import { useCallback, useEffect, useRef, useState } from "react";
import { useSaveArticleMutation } from "@/entities/echo";
import { articleEditorKey } from "./api";
import { articleDraftFromState, articleStateFromEcho, type ArticleState, type ArticleStatus } from "./model";

const AUTOSAVE_DELAY = 1200;

export interface ArticleDraftController {
  state: ArticleState;
  status: ArticleStatus;
  savedAt: string;
  saving: boolean;
  dirty: boolean;
  saveError: unknown;
  update: (updater: (current: ArticleState) => ArticleState) => void;
  flushSave: () => Promise<Echo>;
  applyServerEcho: (echo: Echo) => void;
  retrySave: () => void;
}

/**
 * Owns the editor's local snapshot and its optimistic-concurrency write loop.
 * Edits are batched for a short debounce; saves run one at a time so the next
 * request always carries the version the previous response returned.
 */
export function useArticleDraft(echo: Echo): ArticleDraftController {
  const echoId = echo.id ?? "";
  const queryClient = useQueryClient();
  const { mutateAsync: saveEcho } = useSaveArticleMutation();

  const [state, setState] = useState<ArticleState>(() => articleStateFromEcho(echo));
  const stateRef = useRef(state);
  const [status, setStatus] = useState<ArticleStatus>(
    echo.status === "published" ? "published" : "draft",
  );
  const [savedAt, setSavedAt] = useState(echo.updateTime ?? "");
  const [saving, setSaving] = useState(false);
  const [dirty, setDirty] = useState(false);
  const [saveError, setSaveError] = useState<unknown>(null);

  const versionRef = useRef(echo.version ?? "");
  const dirtyRef = useRef(false);
  const lastServerRef = useRef<Echo>(echo);
  const inflightRef = useRef<Promise<Echo> | null>(null);
  const chainRef = useRef<Promise<unknown>>(Promise.resolve());
  const timerRef = useRef<ReturnType<typeof setTimeout> | null>(null);
  const mountedRef = useRef(true);

  const applyServerEcho = useCallback(
    (updated: Echo) => {
      versionRef.current = updated.version ?? versionRef.current;
      lastServerRef.current = updated;
      setSavedAt(updated.updateTime || new Date().toISOString());
      if (updated.status === "published" || updated.status === "draft") {
        setStatus(updated.status);
      }
      queryClient.setQueryData(articleEditorKey(updated.id ?? echoId), updated);
    },
    [echoId, queryClient],
  );

  const saveNow = useCallback((): Promise<Echo> => {
    if (timerRef.current) {
      clearTimeout(timerRef.current);
      timerRef.current = null;
    }

    const run = async (): Promise<Echo> => {
      if (inflightRef.current) {
        try {
          await inflightRef.current;
        } catch {
          // The previous save already surfaced its error; this attempt retries.
        }
      }
      if (!dirtyRef.current) return lastServerRef.current;

      dirtyRef.current = false;
      const snapshot = stateRef.current;
      if (mountedRef.current) {
        setSaving(true);
        setSaveError(null);
      }

      const request = saveEcho({
        id: echoId,
        draft: articleDraftFromState(snapshot),
        version: versionRef.current,
      });
      inflightRef.current = request;

      try {
        const updated = await request;
        versionRef.current = updated.version ?? versionRef.current;
        lastServerRef.current = updated;
        if (mountedRef.current) {
          setSavedAt(updated.updateTime || new Date().toISOString());
        }
        queryClient.setQueryData(articleEditorKey(updated.id ?? echoId), updated);
        return updated;
      } catch (error) {
        dirtyRef.current = true;
        if (mountedRef.current) setSaveError(error);
        throw error;
      } finally {
        inflightRef.current = null;
        if (mountedRef.current) setSaving(false);
      }
    };

    const next = chainRef.current.then(run, run);
    chainRef.current = next.catch(() => {});
    return next;
  }, [echoId, queryClient, saveEcho]);

  const saveRef = useRef(saveNow);
  useEffect(() => {
    saveRef.current = saveNow;
  }, [saveNow]);

  const update = useCallback((updater: (current: ArticleState) => ArticleState) => {
    const next = updater(stateRef.current);
    if (next === stateRef.current) return;
    stateRef.current = next;
    setState(next);
    dirtyRef.current = true;
    setDirty(true);
    if (timerRef.current) clearTimeout(timerRef.current);
    timerRef.current = setTimeout(() => {
      timerRef.current = null;
      void saveRef.current().catch(() => {});
    }, AUTOSAVE_DELAY);
  }, []);

  const flushSave = useCallback(async (): Promise<Echo> => {
    let result = lastServerRef.current;
    for (let attempt = 0; attempt < 5; attempt += 1) {
      result = await saveNow();
      if (!dirtyRef.current && !inflightRef.current) return result;
      if (timerRef.current) {
        clearTimeout(timerRef.current);
        timerRef.current = null;
      }
    }
    return result;
  }, [saveNow]);

  const retrySave = useCallback(() => {
    void saveNow().catch(() => {});
  }, [saveNow]);

  useEffect(() => {
    mountedRef.current = true;
    return () => {
      mountedRef.current = false;
      if (timerRef.current) {
        clearTimeout(timerRef.current);
        timerRef.current = null;
      }
      if (dirtyRef.current) {
        void saveRef.current().catch(() => {});
      }
    };
  }, []);

  return {
    state,
    status,
    savedAt,
    saving,
    dirty,
    saveError,
    update,
    flushSave,
    applyServerEcho,
    retrySave,
  };
}
