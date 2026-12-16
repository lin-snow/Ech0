import { describe, expect, it } from "vite-plus/test";
import { changedFields, isHttpUrl } from "./model";

describe("isHttpUrl", () => {
  it("accepts absolute http and https URLs", () => {
    expect(isHttpUrl("https://ech0.example")).toBe(true);
    expect(isHttpUrl("http://localhost:3000")).toBe(true);
  });

  it("rejects relative, empty and other schemes", () => {
    expect(isHttpUrl("")).toBe(false);
    expect(isHttpUrl("/admin")).toBe(false);
    expect(isHttpUrl("ftp://ech0.example")).toBe(false);
    expect(isHttpUrl("not a url")).toBe(false);
  });
});

describe("changedFields", () => {
  it("keeps only fields the form marked dirty", () => {
    const values = { title: "New", footer: "Same", allowRegister: true };

    expect(changedFields(values, { title: true, allowRegister: false })).toEqual({
      title: "New",
    });
  });

  it("returns an empty patch when nothing changed", () => {
    expect(changedFields({ title: "New" }, {})).toEqual({});
  });

  it("keeps a falsy dirty value; dirty is a flag, not the value", () => {
    const values = { allowRegister: false };

    expect(changedFields(values, { allowRegister: true })).toEqual({ allowRegister: false });
  });
});
