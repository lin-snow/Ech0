// The browser half of the gocap proof-of-work protocol, kept byte-for-byte
// compatible with pkg/gocap/core/pow.go. An incorrect hash or PRNG would only
// fail redemption, so protocol.test.ts pins this file against Go vectors.
import type { ChallengeParams } from "./types";

/**
 * FNV-1a over the UTF-8 bytes of `seed`. The protocol only ever seeds with
 * ASCII, so char codes are the bytes.
 */
export function fnv1a32(seed: string): number {
  let hash = 0x811c9dc5;
  for (let i = 0; i < seed.length; i++) {
    hash ^= seed.charCodeAt(i);
    hash = (hash + (hash << 1) + (hash << 4) + (hash << 7) + (hash << 8) + (hash << 24)) >>> 0;
  }
  return hash >>> 0;
}

/** xorshift32 expanded to lowercase hex, truncated to `length` characters. */
export function prng(seed: string, length: number): string {
  let state = fnv1a32(seed);
  let out = "";
  while (out.length < length) {
    state ^= state << 13;
    state ^= state >>> 17;
    state ^= state << 5;
    state >>>= 0;
    out += state.toString(16).padStart(8, "0");
  }
  return out.slice(0, length);
}

const K = new Uint32Array([
  0x428a2f98, 0x71374491, 0xb5c0fbcf, 0xe9b5dba5, 0x3956c25b, 0x59f111f1, 0x923f82a4, 0xab1c5ed5,
  0xd807aa98, 0x12835b01, 0x243185be, 0x550c7dc3, 0x72be5d74, 0x80deb1fe, 0x9bdc06a7, 0xc19bf174,
  0xe49b69c1, 0xefbe4786, 0x0fc19dc6, 0x240ca1cc, 0x2de92c6f, 0x4a7484aa, 0x5cb0a9dc, 0x76f988da,
  0x983e5152, 0xa831c66d, 0xb00327c8, 0xbf597fc7, 0xc6e00bf3, 0xd5a79147, 0x06ca6351, 0x14292967,
  0x27b70a85, 0x2e1b2138, 0x4d2c6dfc, 0x53380d13, 0x650a7354, 0x766a0abb, 0x81c2c92e, 0x92722c85,
  0xa2bfe8a1, 0xa81a664b, 0xc24b8b70, 0xc76c51a3, 0xd192e819, 0xd6990624, 0xf40e3585, 0x106aa070,
  0x19a4c116, 0x1e376c08, 0x2748774c, 0x34b0bcb5, 0x391c0cb3, 0x4ed8aa4a, 0x5b9cca4f, 0x682e6ff3,
  0x748f82ee, 0x78a5636f, 0x84c87814, 0x8cc70208, 0x90befffa, 0xa4506ceb, 0xbef9a3f7, 0xc67178f2,
]);

const INIT = new Uint32Array([
  0x6a09e667, 0xbb67ae85, 0x3c6ef372, 0xa54ff53a, 0x510e527f, 0x9b05688c, 0x1f83d9ab, 0x5be0cd19,
]);

// Every buffer is module-level and reused: one solver runs per thread, and a
// per-candidate allocation would dominate the hashing cost.
const INPUT = new Uint8Array(512);
const BLOCK = new Uint8Array(512);
const DIGEST = new Uint8Array(32);
const W = new Uint32Array(64);
const DECIMAL = new Uint8Array(10);

function rotr(value: number, shift: number): number {
  return (value >>> shift) | (value << (32 - shift));
}

/** SHA-256 of `message[0..length]` into `out`, with no intermediate copy. */
function sha256Into(message: Uint8Array, length: number, out: Uint8Array): void {
  const padded = ((length + 9 + 63) >> 6) << 6;
  if (padded > BLOCK.length) throw new Error("captcha: message too long");
  BLOCK.fill(0, 0, padded);
  // Copy exactly `length` bytes: the buffer after it must stay zero padding.
  for (let i = 0; i < length; i++) BLOCK[i] = message[i]!;
  BLOCK[length] = 0x80;
  const bitLength = length * 8;
  BLOCK[padded - 8] = Math.floor(bitLength / 0x100000000) >>> 24;
  BLOCK[padded - 7] = Math.floor(bitLength / 0x100000000) >>> 16;
  BLOCK[padded - 6] = Math.floor(bitLength / 0x100000000) >>> 8;
  BLOCK[padded - 5] = Math.floor(bitLength / 0x100000000);
  BLOCK[padded - 4] = bitLength >>> 24;
  BLOCK[padded - 3] = (bitLength >>> 16) & 0xff;
  BLOCK[padded - 2] = (bitLength >>> 8) & 0xff;
  BLOCK[padded - 1] = bitLength & 0xff;

  let h0 = INIT[0]!;
  let h1 = INIT[1]!;
  let h2 = INIT[2]!;
  let h3 = INIT[3]!;
  let h4 = INIT[4]!;
  let h5 = INIT[5]!;
  let h6 = INIT[6]!;
  let h7 = INIT[7]!;

  for (let offset = 0; offset < padded; offset += 64) {
    for (let i = 0; i < 16; i++) {
      const j = offset + i * 4;
      W[i] =
        ((BLOCK[j]! << 24) | (BLOCK[j + 1]! << 16) | (BLOCK[j + 2]! << 8) | BLOCK[j + 3]!) >>> 0;
    }
    for (let i = 16; i < 64; i++) {
      const x = W[i - 15]!;
      const y = W[i - 2]!;
      const s0 = rotr(x, 7) ^ rotr(x, 18) ^ (x >>> 3);
      const s1 = rotr(y, 17) ^ rotr(y, 19) ^ (y >>> 10);
      W[i] = (W[i - 16]! + s0 + W[i - 7]! + s1) >>> 0;
    }

    let a = h0;
    let b = h1;
    let c = h2;
    let d = h3;
    let e = h4;
    let f = h5;
    let g = h6;
    let h = h7;

    for (let i = 0; i < 64; i++) {
      const s1 = rotr(e, 6) ^ rotr(e, 11) ^ rotr(e, 25);
      const ch = (e & f) ^ (~e & g);
      const t1 = (h + s1 + ch + K[i]! + W[i]!) >>> 0;
      const s0 = rotr(a, 2) ^ rotr(a, 13) ^ rotr(a, 22);
      const maj = (a & b) ^ (a & c) ^ (b & c);
      const t2 = (s0 + maj) >>> 0;
      h = g;
      g = f;
      f = e;
      e = (d + t1) >>> 0;
      d = c;
      c = b;
      b = a;
      a = (t1 + t2) >>> 0;
    }

    h0 = (h0 + a) >>> 0;
    h1 = (h1 + b) >>> 0;
    h2 = (h2 + c) >>> 0;
    h3 = (h3 + d) >>> 0;
    h4 = (h4 + e) >>> 0;
    h5 = (h5 + f) >>> 0;
    h6 = (h6 + g) >>> 0;
    h7 = (h7 + h) >>> 0;
  }

  for (let i = 0; i < 8; i++) {
    const value = [h0, h1, h2, h3, h4, h5, h6, h7][i]!;
    out[i * 4] = value >>> 24;
    out[i * 4 + 1] = (value >>> 16) & 0xff;
    out[i * 4 + 2] = (value >>> 8) & 0xff;
    out[i * 4 + 3] = value & 0xff;
  }
}

function writeDecimal(value: number, out: Uint8Array, offset: number): number {
  if (value === 0) {
    out[offset] = 48;
    return 1;
  }
  let length = 0;
  let rest = value;
  while (rest > 0) {
    DECIMAL[length++] = rest % 10;
    rest = (rest / 10) | 0;
  }
  for (let i = 0; i < length; i++) out[offset + i] = 48 + DECIMAL[length - 1 - i]!;
  return length;
}

function targetBytesOf(target: string): Uint8Array {
  const bytes = new Uint8Array(16);
  for (let i = 0; i + 1 < target.length; i += 2) {
    bytes[i / 2] = Number.parseInt(target.slice(i, i + 2), 16);
  }
  return bytes;
}

/** Smallest nonce whose digest starts with the target prefix. */
function solveOne(salt: string, target: string, saltSize: number): number {
  const expected = targetBytesOf(target);
  const fullBytes = target.length >> 1;
  const halfNibble = target.length & 1 ? Number.parseInt(target[fullBytes * 2]!, 16) : -1;

  for (let i = 0; i < saltSize; i++) INPUT[i] = salt.charCodeAt(i);
  for (let nonce = 0; ; nonce++) {
    const length = saltSize + writeDecimal(nonce, INPUT, saltSize);
    sha256Into(INPUT, length, DIGEST);

    let matched = true;
    for (let i = 0; i < fullBytes; i++) {
      if (DIGEST[i] !== expected[i]) {
        matched = false;
        break;
      }
    }
    if (matched && halfNibble >= 0 && DIGEST[fullBytes]! >>> 4 !== halfNibble) matched = false;
    if (matched) return nonce;
  }
}

/**
 * Solves every pair of one challenge. `onProgress` runs once per finished pair
 * so the UI can show a real ratio instead of a spinner rotating forever.
 */
export function solve(
  token: string,
  challenge: ChallengeParams,
  onProgress?: (done: number, total: number) => void,
): number[] {
  const solutions = new Array<number>(challenge.c);
  for (let i = 0; i < challenge.c; i++) {
    const index = String(i + 1);
    const salt = prng(token + index, challenge.s);
    const target = prng(token + index + "d", challenge.d);
    solutions[i] = solveOne(salt, target, challenge.s);
    onProgress?.(i + 1, challenge.c);
  }
  return solutions;
}
