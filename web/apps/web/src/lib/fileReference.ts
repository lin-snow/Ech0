const FILE_REFERENCE = /ech0:\/\/file\/([A-Za-z0-9_-]+)(?:\/[^\s)]*)?/g;

/** The stored Markdown reference to a file attached to the same Echo. */
export function fileReference(fileId: string): string {
  return `ech0://file/${fileId}`;
}

/** File ids referenced as `ech0://file/<id>` anywhere in the content. */
export function referencedFileIds(content: string): Set<string> {
  const ids = new Set<string>();
  if (!content.includes("ech0://file/")) return ids;
  for (const match of content.matchAll(FILE_REFERENCE)) {
    const id = match[1];
    if (id) ids.add(id);
  }
  return ids;
}

/** Replace every stored file reference with its presentation URL. */
export function resolveFileReferences(
  content: string,
  resolve: (fileId: string) => string,
): string {
  if (!content.includes("ech0://file/")) return content;
  return content.replace(FILE_REFERENCE, (_match, id: string) => resolve(id));
}
