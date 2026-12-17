import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { render, screen } from "@testing-library/react";
import { beforeEach, describe, expect, it, vi } from "vite-plus/test";
import { ProfilePage } from "./ProfilePage";

const { listMock, sessionMock } = vi.hoisted(() => ({
  listMock: vi.fn(),
  sessionMock: vi.fn(),
}));

vi.mock("@/api/client", () => ({
  api: {
    echoes: { list: listMock },
    files: { contentURL: (id: string) => `/files/${id}/content` },
  },
}));

vi.mock("@/api/session", () => ({
  useSession: () => sessionMock(),
}));

vi.mock("@/entities/echo/ui/EchoFeedRow", () => ({
  EchoFeedRow: ({ echo }: { echo: { id: string } }) => (
    <div data-testid="profile-row">{echo.id}</div>
  ),
}));

function echoWire() {
  return {
    id: "echo-1",
    authorId: "user-1",
    authorUsername: "ada",
    authorNickname: "Ada Lovelace",
    content: "Hello",
    layout: "waterfall",
    visibility: "public",
    attachments: [],
    tags: [],
    createTime: "2026-01-01T00:00:00Z",
  };
}

function renderPage(username: string) {
  const client = new QueryClient({ defaultOptions: { queries: { retry: false } } });
  return render(
    <QueryClientProvider client={client}>
      <ProfilePage username={username} />
    </QueryClientProvider>,
  );
}

describe("ProfilePage", () => {
  beforeEach(() => {
    listMock.mockReset();
    sessionMock.mockReset();
    sessionMock.mockReturnValue({ data: null });
  });

  it("loads the member's Echoes with a normalized handle and shows their identity", async () => {
    listMock.mockResolvedValue({ items: [echoWire()], nextPageToken: "" });

    renderPage(" Ada ");

    expect(await screen.findByText("Ada Lovelace")).toBeTruthy();
    expect(screen.getByText("@ada")).toBeTruthy();
    expect(screen.getByTestId("profile-row").textContent).toBe("echo-1");
    expect(listMock).toHaveBeenCalledWith(
      expect.objectContaining({ authorUsername: "ada", pageSize: 20 }),
    );
  });

  it("does not borrow the signed-in member's identity for another handle", async () => {
    sessionMock.mockReturnValue({
      data: { user: { username: "ada", nickname: "Ada", avatarFileId: "avatar-1" } },
    });
    listMock.mockResolvedValue({ items: [], nextPageToken: "" });

    renderPage("ghost");

    expect(await screen.findByText("No Echoes published yet.")).toBeTruthy();
    expect(screen.getByText("@ghost")).toBeTruthy();
    expect(screen.queryByText("@ada")).toBeNull();
  });
});
