import type { Attachment } from "@ech0/api-client";
import type { ComposerAttachment } from "./draft";

function motionGroupId(motion: { groupId?: string; group_id?: string } | null | undefined) {
  const group = motion?.groupId?.trim() || motion?.group_id?.trim() || "";
  return group === "" ? undefined : group;
}

function fileCategory(file: NonNullable<Attachment["file"]>) {
  if (file.meta?.image) return "image" as const;
  if (file.meta?.video) return "video" as const;
  if (file.meta?.audio) return "audio" as const;
  if (file.meta?.document) return "document" as const;

  const mime = file.mimeType ?? "";
  if (mime.startsWith("image/")) return "image" as const;
  if (mime.startsWith("video/")) return "video" as const;
  if (mime.startsWith("audio/")) return "audio" as const;
  return "document" as const;
}

/**
 * Rebuild the composer rows from the attachment order the Echo stores.
 * A paired Live Photo is two files with one motion group; every other file is
 * its own row.
 */
export function toComposerAttachments(
  attachments: readonly Attachment[],
): ComposerAttachment[] {
  const ordered = attachments
    .map((attachment, index) => ({ attachment, index }))
    .sort(
      (a, b) =>
        (a.attachment.position ?? 0) - (b.attachment.position ?? 0) || a.index - b.index,
    )
    .map(({ attachment }) => attachment);

  const pairedClips = new Map<string, NonNullable<Attachment["file"]>>();
  for (const attachment of ordered) {
    const file = attachment.file;
    if (!file?.id || fileCategory(file) !== "video") continue;
    const group = motionGroupId(file.meta?.video?.motion);
    if (group) pairedClips.set(group, file);
  }

  const consumed = new Set<string>();
  const rows: ComposerAttachment[] = [];

  for (const attachment of ordered) {
    const file = attachment.file;
    if (!file?.id || consumed.has(file.id)) continue;

    const category = fileCategory(file);
    const size = Number(file.sizeBytes ?? 0);
    const name = file.label?.trim() || file.alt?.trim() || "attachment";
    const id = file.id;

    if (category === "image") {
      const motion = file.meta?.image?.motion;
      const group = motionGroupId(motion);
      const clip = group ? pairedClips.get(group) : undefined;
      if (motion) {
        consumed.add(id);
        if (clip?.id) {
          consumed.add(clip.id);
          rows.push({
            id,
            kind: "live",
            name,
            size: size + Number(clip.sizeBytes ?? 0),
            status: "ready",
            progress: 100,
            previewFileId: id,
            parts: [
              { fileId: id, role: "still" },
              { fileId: clip.id, role: "video" },
            ],
            sources: [],
            family: "apple",
            persisted: true,
          });
        } else {
          rows.push({
            id,
            kind: "live",
            name,
            size,
            status: "ready",
            progress: 100,
            previewFileId: id,
            parts: [{ fileId: id, role: "still" }],
            sources: [],
            family: "android",
            persisted: true,
          });
        }
        continue;
      }
    }

    if (category === "document") continue;

    consumed.add(id);
    rows.push({
      id,
      kind: category,
      name,
      size,
      status: "ready",
      progress: 100,
      previewFileId: category === "audio" ? null : id,
      parts: [{ fileId: id }],
      sources: [],
      persisted: true,
    });
  }

  return rows;
}
