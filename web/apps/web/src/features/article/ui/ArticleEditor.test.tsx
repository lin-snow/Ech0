import type { Echo } from "@ech0/api-client";
import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { fireEvent, render, screen, waitFor } from "@testing-library/react";
import { beforeEach, describe, expect, it, vi } from "vite-plus/test";
import { ArticleEditor } from "./ArticleEditor";

const { uploadMock, removeMock } = vi.hoisted(() => ({
  uploadMock: vi.fn(),
  removeMock: vi.fn(),
}));

vi.mock("@/api/client", () => ({
  api: {
    files: {
      upload: uploadMock,
      remove: removeMock,
      contentURL: (id: string, version?: string) =>
        version ? `/files/${id}/content?v=${version}` : `/files/${id}/content`,
    },
  },
}));

vi.mock("@/api/session", () => ({
  useSession: () => ({
    data: { user: { username: "ada", nickname: "Ada" } },
  }),
}));

vi.mock("@/features/uploads/useUploadStorage", () => ({
  useUploadStorage: () => ({ storage: undefined }),
}));

vi.mock("@/features/composer", () => ({
  VisibilityMenu: () => null,
}));

vi.mock("@/features/tags", () => ({
  TagPicker: () => null,
}));

vi.mock("@/shared/ui/ConfirmDialog", () => ({
  ConfirmDialog: () => null,
}));

vi.mock("./ArticlePreviewDialog", () => ({
  ArticlePreviewDialog: () => null,
}));

// vi.mock factories are hoisted above static imports, so they load these modules at factory time.
vi.mock("../useArticleDraft", async () => {
  const { useState } = await import("react");
  const { articleStateFromEcho } = await import("../model");
  return {
    useArticleDraft: (echo: Echo) => {
      const [state, setState] = useState(() => articleStateFromEcho(echo));
      return {
        state,
        status: "draft",
        savedAt: "",
        saving: false,
        saveError: null,
        update: (updater: (current: typeof state) => typeof state) =>
          setState((current) => updater(current)),
        flushSave: async () => echo,
        applyServerEcho: () => {},
        retrySave: () => {},
      };
    },
  };
});

function articleEcho(): Echo {
  return {
    id: "echo-1",
    authorId: "user-1",
    authorUsername: "ada",
    authorNickname: "Ada",
    title: "Notes",
    content: "Hello world",
    layout: "none",
    visibility: "public",
    attachments: [],
    tags: [],
    createTime: "2026-01-01T00:00:00Z",
  } as unknown as Echo;
}

describe("ArticleEditor inline images", () => {
  beforeEach(() => {
    uploadMock.mockReset();
    removeMock.mockReset();
  });

  it("inserts custom-schema Markdown at the frozen selection and attaches the file", async () => {
    const client = new QueryClient({
      defaultOptions: { queries: { retry: false }, mutations: { retry: false } },
    });
    render(
      <QueryClientProvider client={client}>
        <ArticleEditor echo={articleEcho()} onDeleted={() => {}} />
      </QueryClientProvider>,
    );

    const body = screen.getByLabelText("Start writing") as HTMLTextAreaElement;
    body.focus();
    body.setSelectionRange(0, 5);
    fireEvent.select(body);

    const trigger = screen.getByRole("button", { name: "Insert image" });
    fireEvent.click(trigger);

    // Moving the caret while the picker is open must not move the insertion.
    body.setSelectionRange(11, 11);
    fireEvent.select(body);

    const input = document.querySelector(
      'input[type="file"][aria-label="Insert image"]',
    ) as HTMLInputElement;
    uploadMock.mockResolvedValue([
      { id: "file-1", label: "photo.jpg", version: "2", meta: { image: {} } },
    ]);
    const file = new File(["jpeg"], "photo.jpg", { type: "image/jpeg" });
    fireEvent.change(input, { target: { files: [file] } });

    await waitFor(() => {
      expect(body.value).toBe("![Hello](ech0://file/file-1)\n\n world");
    });
    expect(uploadMock).toHaveBeenCalledTimes(1);
    expect(uploadMock.mock.calls[0]?.[0]).toEqual([file]);
    expect(uploadMock.mock.calls[0]?.[1]).toMatchObject({
      storageId: undefined,
      signal: expect.any(AbortSignal),
    });
    expect(removeMock).not.toHaveBeenCalled();
  });
});
