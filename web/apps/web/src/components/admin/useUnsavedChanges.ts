import { useBlocker } from "@tanstack/react-router";

/** Block navigation and tab close while a staged form holds unsaved edits. */
export function useUnsavedChanges(dirty: boolean) {
  return useBlocker({
    shouldBlockFn: () => dirty,
    enableBeforeUnload: () => dirty,
    withResolver: true,
  });
}

export type UnsavedChangesBlocker = ReturnType<typeof useUnsavedChanges>;
