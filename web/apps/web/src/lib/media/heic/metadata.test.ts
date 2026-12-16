import { describe, expect, it } from "vite-plus/test";
import { isHeicFile, isImageMedia, sniffHeic } from "./detect";
import {
  extractHeicMetadata,
  injectJpegMetadata,
  normalizeExifOrientation,
  xmpDeclaresMotion,
} from "./metadata";

const encoder = new TextEncoder();

function concat(parts: readonly Uint8Array[]): Uint8Array {
  const total = parts.reduce((sum, part) => sum + part.length, 0);
  const out = new Uint8Array(total);
  let offset = 0;
  for (const part of parts) {
    out.set(part, offset);
    offset += part.length;
  }
  return out;
}

function be16(value: number): Uint8Array {
  return new Uint8Array([(value >> 8) & 0xff, value & 0xff]);
}

function be32(value: number): Uint8Array {
  return new Uint8Array([(value >>> 24) & 0xff, (value >>> 16) & 0xff, (value >>> 8) & 0xff, value & 0xff]);
}

function writeU16(bytes: Uint8Array, offset: number, value: number): void {
  bytes[offset] = (value >> 8) & 0xff;
  bytes[offset + 1] = value & 0xff;
}

function writeU32(bytes: Uint8Array, offset: number, value: number): void {
  bytes[offset] = (value >>> 24) & 0xff;
  bytes[offset + 1] = (value >>> 16) & 0xff;
  bytes[offset + 2] = (value >>> 8) & 0xff;
  bytes[offset + 3] = value & 0xff;
}

function ascii(value: string): Uint8Array {
  return encoder.encode(value);
}

function cstring(value: string): Uint8Array {
  return concat([ascii(value), new Uint8Array([0])]);
}

function box(type: string, ...payload: Uint8Array[]): Uint8Array {
  const body = concat(payload);
  const out = new Uint8Array(8 + body.length);
  writeU32(out, 0, out.length);
  out.set(ascii(type), 4);
  out.set(body, 8);
  return out;
}

function ftyp(major: string, ...compatible: string[]): Uint8Array {
  return box("ftyp", ascii(major), be32(0), ...compatible.map(ascii));
}

function infe(id: number, type: string, ctype?: string): Uint8Array {
  const fields = [new Uint8Array([2, 0, 0, 0]), be16(id), be16(1), ascii(type), cstring("")];
  if (type === "mime" && ctype !== undefined) fields.push(cstring(ctype));
  return box("infe", ...fields);
}

function meta(infos: Uint8Array[], entries: { id: number; offset: number; length: number }[]): Uint8Array {
  const iinf = box("iinf", new Uint8Array([0, 0, 0, 0]), be16(infos.length), ...infos);
  const ilocEntries = entries.flatMap((entry) => [
    be16(entry.id),
    be16(0),
    be16(0),
    be16(1),
    be32(entry.offset),
    be32(entry.length),
  ]);
  const iloc = box("iloc", new Uint8Array([1, 0, 0, 0, 0x44, 0x00]), be16(entries.length), ...ilocEntries);
  return box("meta", new Uint8Array([0, 0, 0, 0]), iinf, iloc);
}

function tiffWithOrientation(orientation: number): Uint8Array {
  const out = new Uint8Array(26);
  out[0] = 0x4d;
  out[1] = 0x4d;
  writeU16(out, 2, 42);
  writeU32(out, 4, 8);
  writeU16(out, 8, 1);
  writeU16(out, 10, 0x0112);
  writeU16(out, 12, 3);
  writeU32(out, 14, 1);
  writeU16(out, 18, orientation);
  return out;
}

function heicFile(exifTiff: Uint8Array, xmp: Uint8Array): Uint8Array {
  const header = ftyp("heic", "mif1", "heic");
  const infos = [infe(1, "mime", "application/rdf+xml"), infe(2, "Exif")];
  const exifPayload = concat([be32(6), ascii("Exif\u0000\u0000"), exifTiff]);
  const mdatPayload = concat([exifPayload, xmp]);
  const provisional = meta(infos, [
    { id: 1, offset: 0, length: xmp.length },
    { id: 2, offset: 0, length: exifPayload.length },
  ]);
  const payloadStart = header.length + provisional.length + 8;
  const finalMeta = meta(infos, [
    { id: 1, offset: payloadStart + exifPayload.length, length: xmp.length },
    { id: 2, offset: payloadStart, length: exifPayload.length },
  ]);
  return concat([header, finalMeta, box("mdat", mdatPayload)]);
}

function app1Payload(jpeg: Uint8Array, offset: number): { payload: Uint8Array; next: number } {
  expect(jpeg[offset]).toBe(0xff);
  expect(jpeg[offset + 1]).toBe(0xe1);
  const length = ((jpeg[offset + 2] ?? 0) << 8) | (jpeg[offset + 3] ?? 0);
  return { payload: jpeg.subarray(offset + 4, offset + 2 + length), next: offset + 2 + length };
}

describe("HEIC detection", () => {
  it("accepts HEIC names and MIME types with an empty picker type", () => {
    expect(isHeicFile(new File([], "IMG_0001.HEIC", { type: "" }))).toBe(true);
    expect(isHeicFile(new File([], "clip.heif", { type: "image/heif" }))).toBe(true);
    expect(isImageMedia(new File([], "IMG_0001.HEIC", { type: "" }))).toBe(true);
    expect(isHeicFile(new File([], "photo.jpg", { type: "image/jpeg" }))).toBe(false);
  });

  it("reads the ftyp brand, not the extension", () => {
    expect(sniffHeic(ftyp("heic", "mif1", "heic"))).toBe(true);
    expect(sniffHeic(ftyp("mif1", "avif"))).toBe(false);
    expect(sniffHeic(new Uint8Array([0, 0, 0, 8]))).toBe(false);
  });
});

describe("HEIC metadata", () => {
  it("extracts the Exif item and XMP packet from iloc/iinf", () => {
    const tiff = tiffWithOrientation(6);
    const xmp = ascii("<x:xmpmeta><rdf:Description><HDRGainMap/></rdf:Description></x:xmpmeta>");
    const metadata = extractHeicMetadata(heicFile(tiff, xmp));
    expect(Array.from(metadata.exif ?? [])).toEqual(Array.from(tiff));
    expect(Array.from(metadata.xmp ?? [])).toEqual(Array.from(xmp));
    expect(metadata.declaresMotion).toBe(false);
  });

  it("marks a still that declares motion in XMP", () => {
    const tiff = tiffWithOrientation(1);
    const xmp = ascii("<GCamera:MotionPhoto>1</GCamera:MotionPhoto>");
    const metadata = extractHeicMetadata(heicFile(tiff, xmp));
    expect(metadata.declaresMotion).toBe(true);
  });

  it("distinguishes motion markers from ordinary XMP", () => {
    expect(xmpDeclaresMotion("<x:xmpmeta><xmp:ContentIdentifier>ABC</xmp:ContentIdentifier></x:xmpmeta>")).toBe(false);
    expect(xmpDeclaresMotion('<GCamera:MotionPhoto="1"/>')).toBe(true);
    expect(xmpDeclaresMotion("<GCamera:MotionPhoto>0</GCamera:MotionPhoto><MicroVideo>1</MicroVideo>")).toBe(false);
    expect(xmpDeclaresMotion("<GCamera:MicroVideoOffset>128</GCamera:MicroVideoOffset>")).toBe(true);
    expect(
      xmpDeclaresMotion('<Container:Item Item:Mime="video/mp4" Item:Semantic="MotionPhoto" Item:Length="12"/>'),
    ).toBe(true);
  });

  it("injects Exif and XMP APP1 segments and clears orientation", () => {
    const tiff = tiffWithOrientation(6);
    const xmp = ascii("<x:xmpmeta/>");
    const jpeg = new Uint8Array([0xff, 0xd8, 0xff, 0xd9]);
    const output = injectJpegMetadata(jpeg, { exif: tiff, xmp });

    const exif = app1Payload(output, 2);
    expect(Array.from(exif.payload.subarray(0, 6))).toEqual(Array.from(ascii("Exif\u0000\u0000")));
    const injectedTiff = exif.payload.subarray(6);
    const injectedView = new DataView(injectedTiff.buffer, injectedTiff.byteOffset);
    expect(injectedView.getUint16(18, false)).toBe(1);
    expect(new DataView(tiff.buffer, tiff.byteOffset).getUint16(18, false)).toBe(6);

    const xmpSegment = app1Payload(output, exif.next);
    const prefix = ascii("http://ns.adobe.com/xap/1.0/\u0000");
    expect(Array.from(xmpSegment.payload.subarray(0, prefix.length))).toEqual(Array.from(prefix));
    expect(Array.from(xmpSegment.payload.subarray(prefix.length))).toEqual(Array.from(xmp));
    expect(Array.from(output.subarray(xmpSegment.next))).toEqual(Array.from(jpeg.subarray(2)));
  });

  it("keeps the JPEG untouched when there is nothing to inject", () => {
    const jpeg = new Uint8Array([0xff, 0xd8, 0xff, 0xd9]);
    expect(Array.from(injectJpegMetadata(jpeg, {}))).toEqual(Array.from(jpeg));
    const normalized = normalizeExifOrientation(tiffWithOrientation(3));
    expect(new DataView(normalized.buffer, normalized.byteOffset).getUint16(18, false)).toBe(1);
  });
});
