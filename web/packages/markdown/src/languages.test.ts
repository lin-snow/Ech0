import { describe, expect, it } from "vite-plus/test";

import { parseLanguageToken, resolveLanguage } from "./languages";

describe("languages", () => {
  it("maps aliases to registered languages", () => {
    expect(resolveLanguage("ts")).toBe("typescript");
    expect(resolveLanguage("TS")).toBe("typescript");
    expect(resolveLanguage("sh")).toBe("bash");
    expect(resolveLanguage("shell")).toBe("bash");
    expect(resolveLanguage("html")).toBe("xml");
    expect(resolveLanguage("yml")).toBe("yaml");
    expect(resolveLanguage("nope")).toBeNull();
  });

  it("takes the first safe token from a fence info string", () => {
    expect(parseLanguageToken('ts title="x"')).toBe("ts");
    expect(parseLanguageToken("c++")).toBe("c++");
    expect(parseLanguageToken('x" onmouseover="alert(1)')).toBe("");
    expect(parseLanguageToken("")).toBe("");
  });
});
