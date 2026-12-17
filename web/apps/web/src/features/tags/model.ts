/** The backend caps both a tag's name and how many tags one Echo may carry. */
export const TAG_NAME_MAX = 40;
export const TAG_LIMIT = 20;

export interface TagView {
  id: string;
  label: string;
  usageCount: number;
}

/** The backend accepts a leading `#`; the UI never makes the user type it. */
export function normalizeTagName(raw: string): string {
  return raw.trim().replace(/^#+/, "").trim();
}
