import { describe, expect, it } from "vite-plus/test";
import { formatDeviceCode, rawDeviceCode } from "./device";

describe("device codes", () => {
  it("formats eight characters as XXXX-XXXX", () => {
    expect(formatDeviceCode("abcd1234")).toBe("ABCD-1234");
  });

  it("removes paste noise and caps the length", () => {
    expect(rawDeviceCode(" abcd-1234 \n extra")).toBe("ABCD1234");
  });

  it("inserts the separator as soon as the fifth character arrives", () => {
    expect(formatDeviceCode("ABCD")).toBe("ABCD");
    expect(formatDeviceCode("ABCDE")).toBe("ABCD-E");
  });
});
