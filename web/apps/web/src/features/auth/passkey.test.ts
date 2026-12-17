import { describe, expect, it } from "vite-plus/test";
import {
  base64urlToBytes,
  beginConditionalRequest,
  bytesToBase64url,
  cancelConditionalRequest,
  credentialToJSON,
  normalizeCreationOptions,
  normalizeRequestOptions,
} from "./passkey";

describe("base64url", () => {
  it("round-trips bytes without padding", () => {
    const bytes = new Uint8Array([251, 255, 0, 1, 2]);
    const encoded = bytesToBase64url(bytes);
    expect(encoded).not.toMatch(/[+/=]/);
    expect(Array.from(base64urlToBytes(encoded))).toEqual(Array.from(bytes));
  });
});

describe("conditional mediation slot", () => {
  it("aborts the previous request and releases the slot", () => {
    const first = beginConditionalRequest();
    const second = beginConditionalRequest();
    expect(first.signal.aborted).toBe(true);
    expect(second.signal.aborted).toBe(false);

    cancelConditionalRequest();
    expect(second.signal.aborted).toBe(true);
  });
});

describe("normalizeRequestOptions", () => {
  it("decodes the challenge and credential ids", () => {
    const options = normalizeRequestOptions({
      publicKey: {
        challenge: bytesToBase64url(new Uint8Array([1, 2, 3])),
        rpId: "example.com",
        allowCredentials: [{ id: bytesToBase64url(new Uint8Array([4, 5])), type: "public-key" }],
      },
    });

    expect(Array.from(new Uint8Array(options.challenge as ArrayBuffer))).toEqual([1, 2, 3]);
    expect(Array.from(new Uint8Array(options.allowCredentials![0]!.id as ArrayBuffer))).toEqual([
      4, 5,
    ]);
    expect(options.rpId).toBe("example.com");
  });

  it("rejects options without a challenge", () => {
    expect(() => normalizeRequestOptions({})).toThrow();
    expect(() => normalizeRequestOptions({ challenge: "abc" })).toThrow();
    expect(() => normalizeRequestOptions(null)).toThrow();
  });
});

describe("normalizeCreationOptions", () => {
  it("unwraps publicKey and decodes the user handle", () => {
    const options = normalizeCreationOptions({
      publicKey: {
        challenge: bytesToBase64url(new Uint8Array([1, 2, 3])),
        rp: { id: "example.com", name: "Ech0" },
        user: { id: bytesToBase64url(new Uint8Array([9, 8])), name: "lin", displayName: "lin" },
        excludeCredentials: [{ id: bytesToBase64url(new Uint8Array([4, 5])), type: "public-key" }],
      },
    });

    expect(Array.from(new Uint8Array(options.user.id as ArrayBuffer))).toEqual([9, 8]);
    expect(Array.from(new Uint8Array(options.excludeCredentials![0]!.id as ArrayBuffer))).toEqual([
      4, 5,
    ]);
    expect(options.rp.id).toBe("example.com");
  });
});

describe("credentialToJSON", () => {
  it("serializes the assertion response as base64url", () => {
    const credential = {
      id: "abc",
      rawId: new Uint8Array([1, 2]).buffer,
      type: "public-key",
      getClientExtensionResults: () => ({ credProps: { rk: true } }),
      response: {
        clientDataJSON: new Uint8Array([9]).buffer,
        authenticatorData: new Uint8Array([7, 8]).buffer,
        signature: new Uint8Array([6]).buffer,
        userHandle: new Uint8Array([5]).buffer,
      },
    } as unknown as PublicKeyCredential;

    const json = credentialToJSON(credential) as {
      rawId: string;
      clientExtensionResults: unknown;
      response: Record<string, string>;
    };

    expect(json.rawId).toBe(bytesToBase64url(new Uint8Array([1, 2])));
    expect(json.response.clientDataJSON).toBe(bytesToBase64url(new Uint8Array([9])));
    expect(json.response.authenticatorData).toBe(bytesToBase64url(new Uint8Array([7, 8])));
    expect(json.response.signature).toBe(bytesToBase64url(new Uint8Array([6])));
    expect(json.response.userHandle).toBe(bytesToBase64url(new Uint8Array([5])));
    expect(json.clientExtensionResults).toEqual({ credProps: { rk: true } });
  });
});
