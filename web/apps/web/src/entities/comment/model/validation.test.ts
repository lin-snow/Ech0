import { describe, expect, it } from "vite-plus/test";
import {
  COMMENT_LIMITS,
  validateCommentContent,
  validateGuestComment,
} from "./validation";

const validDraft = {
  authorName: "Guest",
  authorEmail: "guest@example.com",
  authorWebsite: "https://example.com",
  content: "Hello",
};

describe("validateGuestComment", () => {
  it("accepts a complete guest draft", () => {
    expect(validateGuestComment(validDraft)).toEqual({});
  });

  it("requires name, email, and content and allows an empty website", () => {
    expect(
      validateGuestComment({ authorName: "  ", authorEmail: "", authorWebsite: "", content: " " }),
    ).toEqual({
      authorName: "required",
      authorEmail: "required",
      content: "required",
    });
  });

  it("counts content and names in runes", () => {
    expect(
      validateGuestComment({
        ...validDraft,
        authorName: "😀".repeat(COMMENT_LIMITS.authorName + 1),
        content: "😀".repeat(COMMENT_LIMITS.content),
      }),
    ).toEqual({ authorName: "tooLong" });

    expect(validateCommentContent("😀".repeat(COMMENT_LIMITS.content + 1))).toBe("tooLong");
  });

  it("rejects invalid emails, oversized emails, and invalid websites", () => {
    expect(
      validateGuestComment({ ...validDraft, authorEmail: "not-an-email" }).authorEmail,
    ).toBe("invalidEmail");
    expect(
      validateGuestComment({
        ...validDraft,
        authorEmail: `${"a".repeat(COMMENT_LIMITS.authorEmailBytes)}@b.co`,
      }).authorEmail,
    ).toBe("tooManyBytes");
    expect(
      validateGuestComment({ ...validDraft, authorWebsite: "javascript:alert(1)" }).authorWebsite,
    ).toBe("invalidWebsite");
    expect(
      validateGuestComment({
        ...validDraft,
        authorWebsite: `https://example.com/${"a".repeat(COMMENT_LIMITS.authorWebsite)}`,
      }).authorWebsite,
    ).toBe("tooLong");
  });

  it("rejects control characters in content", () => {
    expect(validateCommentContent("hello\u0007world")).toBe("controlCharacters");
  });
});
