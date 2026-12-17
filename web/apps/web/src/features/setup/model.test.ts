import { describe, expect, it } from "vite-plus/test";
import { createSetupSchema, isServerUrl, normalizeServerUrl } from "./model";

const t = (key: string) => key;

describe("normalizeServerUrl", () => {
  it("adds https to a bare host", () => {
    expect(normalizeServerUrl("ech0.example")).toBe("https://ech0.example");
  });

  it("keeps an explicit http scheme for a local instance", () => {
    expect(normalizeServerUrl("http://localhost:3000")).toBe("http://localhost:3000");
  });

  it("strips a trailing path slash", () => {
    expect(normalizeServerUrl("https://ech0.example/space/")).toBe("https://ech0.example/space");
  });

  it("rejects credentials, queries and fragments", () => {
    expect(isServerUrl("https://user:pass@ech0.example")).toBe(false);
    expect(isServerUrl("https://ech0.example/?a=1")).toBe(false);
    expect(isServerUrl("https://ech0.example/#top")).toBe(false);
  });

  it("rejects non-http schemes and empty input", () => {
    expect(isServerUrl("ftp://ech0.example")).toBe(false);
    expect(isServerUrl("  ")).toBe(false);
  });
});

describe("createSetupSchema", () => {
  const schema = createSetupSchema(t);
  const valid = {
    username: "owner",
    password: "password123",
    confirmPassword: "password123",
    email: "",
    siteTitle: "Ech0",
    serverUrl: "ech0.example",
    locale: "zh-CN",
    allowRegister: false,
  };

  it("accepts a complete setup", () => {
    expect(schema.safeParse(valid).success).toBe(true);
  });

  it("reports a confirmation mismatch on confirmPassword", () => {
    const result = schema.safeParse({ ...valid, confirmPassword: "different123" });
    expect(result.success).toBe(false);
    if (!result.success) {
      expect(result.error.issues.some((issue) => issue.path.join(".") === "confirmPassword")).toBe(
        true,
      );
    }
  });

  it("rejects an invalid server URL", () => {
    expect(schema.safeParse({ ...valid, serverUrl: "ftp://ech0.example" }).success).toBe(false);
  });
});
