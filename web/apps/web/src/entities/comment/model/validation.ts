export const COMMENT_LIMITS = {
  content: 1000,
  authorName: 100,
  authorEmailBytes: 254,
  authorWebsite: 512,
} as const;

export type CommentValidationField = "content" | "authorName" | "authorEmail" | "authorWebsite";

export type CommentValidationError =
  | "required"
  | "tooLong"
  | "tooManyBytes"
  | "invalidEmail"
  | "invalidWebsite"
  | "controlCharacters";

export type CommentValidationErrors = Partial<Record<CommentValidationField, CommentValidationError>>;

export interface GuestCommentDraft {
  authorName: string;
  authorEmail: string;
  authorWebsite: string;
  content: string;
}

export function validateCommentContent(content: string): CommentValidationError | undefined {
  const trimmed = content.trim();
  if (!trimmed) return "required";
  if (Array.from(trimmed).length > COMMENT_LIMITS.content) return "tooLong";
  // eslint-disable-next-line no-control-regex
  if (/[\u0000-\u0008\u000B\u000C\u000E-\u001F\u007F]/.test(trimmed)) return "controlCharacters";
  return undefined;
}

export function validateGuestComment(draft: GuestCommentDraft): CommentValidationErrors {
  const errors: CommentValidationErrors = {};

  const name = draft.authorName.trim();
  if (!name) errors.authorName = "required";
  else if (Array.from(name).length > COMMENT_LIMITS.authorName) errors.authorName = "tooLong";

  const email = draft.authorEmail.trim();
  if (!email) errors.authorEmail = "required";
  else if (new TextEncoder().encode(email).length > COMMENT_LIMITS.authorEmailBytes) {
    errors.authorEmail = "tooManyBytes";
  } else if (!/^[^\s@]+@[^\s@]+\.[^\s@]+$/.test(email)) {
    errors.authorEmail = "invalidEmail";
  }

  const website = draft.authorWebsite.trim();
  if (website) {
    if (Array.from(website).length > COMMENT_LIMITS.authorWebsite) {
      errors.authorWebsite = "tooLong";
    } else {
      try {
        const url = new URL(website);
        if ((url.protocol !== "http:" && url.protocol !== "https:") || !url.hostname) {
          errors.authorWebsite = "invalidWebsite";
        }
      } catch {
        errors.authorWebsite = "invalidWebsite";
      }
    }
  }

  const contentError = validateCommentContent(draft.content);
  if (contentError) errors.content = contentError;

  return errors;
}
