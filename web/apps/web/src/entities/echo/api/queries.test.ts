import { QueryClient } from "@tanstack/react-query";
import { beforeEach, describe, expect, it, vi } from "vite-plus/test";
import { echoKeys } from "./keys";
import { echoListQuery } from "./queries";

const { listMock } = vi.hoisted(() => ({ listMock: vi.fn() }));

vi.mock("@/api/client", () => ({
  api: { echoes: { list: listMock } },
}));

describe("echoListQuery author filter", () => {
  beforeEach(() => {
    listMock.mockReset();
    listMock.mockResolvedValue({ items: [], nextPageToken: "" });
  });

  it("normalizes the handle for both the cache key and the request", async () => {
    const client = new QueryClient({ defaultOptions: { queries: { retry: false } } });

    await client.fetchInfiniteQuery(echoListQuery({ authorUsername: " Ada " }));

    expect(listMock).toHaveBeenCalledWith(
      expect.objectContaining({ authorUsername: "ada", pageSize: 20 }),
    );
    expect(echoKeys.list({ authorUsername: " Ada " })).toEqual(
      echoKeys.list({ authorUsername: "ada" }),
    );
  });
});
