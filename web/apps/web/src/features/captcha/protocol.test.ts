import { describe, expect, it } from "vite-plus/test";
import { solve } from "./protocol";

// Vectors produced by the Go reference solver (solveLegacy in
// internal/server/captcha/captcha_test.go). The browser must agree byte for
// byte, or redemption rejects every solution.
const vectors = [
  { token: "calm-lake-7f3a", challenge: { c: 2, s: 8, d: 2 }, solutions: [207, 594] },
  { token: "amber-otter-91c2", challenge: { c: 1, s: 32, d: 3 }, solutions: [11479] },
  { token: "ech0", challenge: { c: 3, s: 16, d: 1 }, solutions: [7, 12, 7] },
];

describe("solve", () => {
  it.each(vectors)("matches the Go solver for $token", ({ token, challenge, solutions }) => {
    expect(solve(token, challenge)).toEqual(solutions);
  });

  it("reports one progress step per pair", () => {
    const progress: Array<[number, number]> = [];
    solve("calm-lake-7f3a", { c: 2, s: 8, d: 2 }, (done, total) => progress.push([done, total]));
    expect(progress).toEqual([
      [1, 2],
      [2, 2],
    ]);
  });
});
