import { queryOptions, useMutation, useQueryClient } from "@tanstack/react-query";
import { api } from "@/api/client";
import { echoKeys } from "@/entities/echo";
import type { TagView } from "./model";

function toTagView(tag: { id?: string; label?: string; usageCount?: number }): TagView | null {
  const id = tag.id?.trim() ?? "";
  const label = tag.label?.trim() ?? "";
  if (!id || !label) return null;
  return { id, label, usageCount: Math.max(0, Number(tag.usageCount ?? 0)) };
}

/** Every tag the viewer may see, ordered by usage. */
export const tagListQuery = queryOptions({
  queryKey: echoKeys.tags(),
  queryFn: async (): Promise<TagView[]> => {
    const page = await api.echoes.listTags();
    return page.items.flatMap((tag) => {
      const view = toTagView(tag);
      return view ? [view] : [];
    });
  },
  staleTime: 5 * 60_000,
});

/** Create returns the existing row when the name already exists. */
export function useCreateTagMutation() {
  const queryClient = useQueryClient();

  return useMutation({
    mutationFn: async (label: string): Promise<TagView> => {
      const tag = await api.echoes.createTag(label);
      const view = toTagView(tag);
      if (!view) throw new Error("tag: created tag is missing its id or label");
      return view;
    },

    onSuccess: () => {
      void queryClient.invalidateQueries({ queryKey: echoKeys.tags() });
    },
  });
}

/**
 * Deleting a tag detaches it from every Echo but keeps the Echoes. Echo
 * caches are refreshed because their tag rows changed even though their
 * content did not.
 */
export function useDeleteTagMutation() {
  const queryClient = useQueryClient();

  return useMutation({
    mutationFn: (id: string) => api.echoes.deleteTag(id),

    onSuccess: () => {
      void queryClient.invalidateQueries({ queryKey: echoKeys.tags() });
      void queryClient.invalidateQueries({ queryKey: echoKeys.lists() });
      void queryClient.invalidateQueries({ queryKey: echoKeys.details() });
    },
  });
}
