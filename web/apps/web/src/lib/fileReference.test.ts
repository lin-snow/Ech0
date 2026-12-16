import { describe, expect, it } from "vite-plus/test";
import { fileReference, referencedFileIds, resolveFileReferences } from "./fileReference";

describe("fileReference", () => {
  it("builds the stored custom-schema reference", () => {
    expect(fileReference("file-1")).toBe("ech0://file/file-1");
  });

  it("collects every referenced file id once", () => {
    const ids = referencedFileIds(
      "![a](ech0://file/one) and ![b](ech0://file/two/thumb) and ![c](ech0://file/one)",
    );
    expect([...ids]).toEqual(["one", "two"]);
  });

  it("returns no ids for content without references", () => {
    expect(referencedFileIds("plain body ![a](https://example.test/a.png)")).toEqual(new Set());
  });

  it("resolves stored references while leaving other Markdown URLs alone", () => {
    expect(
      resolveFileReferences(
        "![a](ech0://file/one) ![b](ech0://file/two/thumb) ![c](https://example.test/c.png)",
        (id) => `/files/${id}/content`,
      ),
    ).toBe(
      "![a](/files/one/content) ![b](/files/two/content) ![c](https://example.test/c.png)",
    );
  });
});
