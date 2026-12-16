import { describe, expect, it } from "vite-plus/test";
import {
  articleDraftFromState,
  insertArticleImages,
  resolveArticleContent,
  type ArticleState,
} from "./model";

function articleState(overrides: Partial<ArticleState> = {}): ArticleState {
  return {
    title: "Title",
    content: "Body",
    visibility: "public",
    tags: [],
    attachments: [],
    ...overrides,
  };
}

describe("articleDraftFromState", () => {
  it("keeps the cover and referenced attachments and reindexes them", () => {
    const draft = articleDraftFromState(
      articleState({
        content: "Body\n\n![inline](ech0://file/inline)",
        attachments: [
          {
            fileId: "cover",
            position: 0,
            isCover: true,
            isImage: true,
            url: "/files/cover/content",
            name: "cover.jpg",
          },
          {
            fileId: "detached",
            position: 1,
            isCover: false,
            isImage: true,
            url: "/files/detached/content",
            name: "detached.jpg",
          },
          {
            fileId: "inline",
            position: 2,
            isCover: false,
            isImage: true,
            url: "/files/inline/content",
            name: "inline.jpg",
          },
          {
            fileId: "document",
            position: 3,
            isCover: false,
            isImage: false,
            url: "/files/document/content",
            name: "notes.pdf",
          },
        ],
      }),
    );

    expect(draft.attachments).toEqual([
      { fileId: "cover", position: 0, isCover: true },
      { fileId: "inline", position: 1, isCover: false },
      { fileId: "document", position: 2, isCover: false },
    ]);
  });
});

describe("insertArticleImages", () => {
  it("uses selected text as the alt of a single image and appends its attachment", () => {
    const edit = insertArticleImages(
      articleState({ content: "Hello world" }),
      { start: 0, end: 5 },
      [{ id: "f1", name: "photo.jpg" }],
      "image",
    );

    expect(edit.state.content).toBe("![Hello](ech0://file/f1)\n\n world");
    expect(edit.state.attachments).toEqual([
      {
        fileId: "f1",
        position: 0,
        isCover: false,
        isImage: true,
        url: "/files/f1/content",
        name: "photo.jpg",
      },
    ]);
    expect(edit.selection).toEqual({
      start: "![Hello](ech0://file/f1)\n\n".length,
      end: "![Hello](ech0://file/f1)\n\n".length,
    });
  });

  it("inserts a batch as separate paragraphs with per-file alts", () => {
    const edit = insertArticleImages(
      articleState({ content: "" }),
      { start: 0, end: 0 },
      [
        { id: "f1", name: "", version: "2" },
        { id: "f2", name: "second.jpg", url: "https://cdn.test/second.jpg" },
      ],
      "image",
    );

    expect(edit.state.content).toBe(
      "![image](ech0://file/f1)\n\n![second.jpg](ech0://file/f2)",
    );
    expect(edit.state.attachments).toEqual([
      {
        fileId: "f1",
        position: 0,
        isCover: false,
        isImage: true,
        url: "/files/f1/content?v=2",
        name: "",
      },
      {
        fileId: "f2",
        position: 1,
        isCover: false,
        isImage: true,
        url: "https://cdn.test/second.jpg",
        name: "second.jpg",
      },
    ]);
  });
});

describe("resolveArticleContent", () => {
  it("resolves stored references for editor previews", () => {
    expect(resolveArticleContent("![a](ech0://file/f1)")).toBe(
      "![a](/files/f1/content)",
    );
  });
});
