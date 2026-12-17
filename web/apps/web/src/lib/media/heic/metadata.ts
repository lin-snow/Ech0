const MAX_META_BYTES = 64 * 1024;
const MAX_ITEM_BYTES = 256 * 1024;
const MAX_BOXES = 256;
const MAX_ENTRIES = 64;

const EXIF_PREFIX = new Uint8Array([0x45, 0x78, 0x69, 0x66, 0x00, 0x00]);
const XMP_PREFIX = new TextEncoder().encode("http://ns.adobe.com/xap/1.0/\u0000");
const MAX_APP1_PAYLOAD = 65533;

interface Cursor {
  bytes: Uint8Array;
  view: DataView;
}

interface Box {
  type: string;
  start: number;
  dataStart: number;
  end: number;
}

interface ItemInfo {
  id: number;
  type: string;
  ctype: string;
}

interface Extent {
  offset: number;
  length: number;
}

function cursor(bytes: Uint8Array): Cursor {
  return { bytes, view: new DataView(bytes.buffer, bytes.byteOffset, bytes.byteLength) };
}

function ascii(bytes: Uint8Array, start: number, end: number): string {
  let value = "";
  for (let i = start; i < end; i += 1) value += String.fromCharCode(bytes[i] ?? 0);
  return value;
}

/** Read one ISOBMFF box, bounded by `limit` (an offset into `source`). */
function readBox(source: Cursor, offset: number, limit: number): Box | null {
  if (offset < 0 || offset + 8 > limit) return null;
  const size32 = source.view.getUint32(offset);
  const type = ascii(source.bytes, offset + 4, offset + 8);
  let header = 8;
  let size = size32;
  if (size32 === 1) {
    if (offset + 16 > limit) return null;
    const large = source.view.getBigUint64(offset + 8);
    if (large > BigInt(limit - offset)) return null;
    size = Number(large);
    header = 16;
  } else if (size32 === 0) {
    size = limit - offset;
  }
  if (size < header || offset + size > limit) return null;
  return { type, start: offset, dataStart: offset + header, end: offset + size };
}

function childBoxes(source: Cursor, start: number, end: number): Box[] {
  const boxes: Box[] = [];
  let offset = start;
  for (let i = 0; i < MAX_BOXES && offset + 8 <= end; i += 1) {
    const box = readBox(source, offset, end);
    if (!box) break;
    boxes.push(box);
    offset = box.end;
  }
  return boxes;
}

function findTopLevel(source: Cursor, type: string): Box | null {
  let offset = 0;
  for (let i = 0; i < MAX_BOXES && offset + 8 <= source.bytes.length; i += 1) {
    const box = readBox(source, offset, source.bytes.length);
    if (!box) return null;
    if (box.type === type) return box;
    offset = box.end;
  }
  return null;
}

function payloadOf(source: Cursor, box: Box): Cursor {
  const end = Math.min(box.end, box.dataStart + MAX_META_BYTES);
  return cursor(source.bytes.subarray(box.dataStart, end));
}

function readCString(p: Cursor, offset: number, limit: number): { value: string; next: number } | null {
  let end = offset;
  while (end < limit && end - offset <= MAX_META_BYTES && p.bytes[end] !== 0) end += 1;
  if (end >= limit || p.bytes[end] !== 0) return null;
  return { value: ascii(p.bytes, offset, end), next: end + 1 };
}

function parseInfe(p: Cursor, box: Box): ItemInfo | null {
  if (box.end - box.dataStart < 4) return null;
  const version = p.bytes[box.dataStart] ?? 0;
  const start = box.dataStart + 4;
  const end = box.end;
  if (version === 0 || version === 1) {
    if (start + 4 > end) return null;
    const id = p.view.getUint16(start);
    const name = readCString(p, start + 4, end);
    if (!name) return null;
    const ctype = readCString(p, name.next, end);
    return { id, type: "", ctype: ctype?.value ?? "" };
  }
  if (version !== 2 && version !== 3) return null;
  const idSize = version === 3 ? 4 : 2;
  if (start + idSize + 6 > end) return null;
  const id = idSize === 4 ? p.view.getUint32(start) : p.view.getUint16(start);
  const type = ascii(p.bytes, start + idSize + 2, start + idSize + 6);
  const name = readCString(p, start + idSize + 6, end);
  if (!name) return { id, type, ctype: "" };
  if (type !== "mime") return { id, type, ctype: "" };
  const ctype = readCString(p, name.next, end);
  return { id, type, ctype: ctype?.value ?? "" };
}

function parseIinf(source: Cursor, box: Box): Map<number, ItemInfo> {
  const p = payloadOf(source, box);
  const infos = new Map<number, ItemInfo>();
  const end = p.bytes.length;
  if (end < 6) return infos;
  const version = p.bytes[0] ?? 0;
  let offset = 4;
  let count = 0;
  if (version === 0) {
    count = p.view.getUint16(offset);
    offset += 2;
  } else if (version === 1) {
    count = p.view.getUint32(offset);
    offset += 4;
  } else {
    return infos;
  }
  for (let i = 0; i < Math.min(count, MAX_ENTRIES); i += 1) {
    const entry = readBox(p, offset, end);
    if (!entry || entry.type !== "infe") break;
    const info = parseInfe(p, entry);
    if (info) infos.set(info.id, info);
    offset = entry.end;
  }
  return infos;
}

function validFieldSize(size: number): boolean {
  return size === 0 || size === 1 || size === 2 || size === 4 || size === 8;
}

function readN(p: Cursor, offset: number, size: number): { value: number; next: number } | null {
  if (offset < 0 || size > p.bytes.length - offset) return null;
  let value = 0;
  switch (size) {
    case 0:
      return { value: 0, next: offset };
    case 1:
      value = p.bytes[offset] ?? 0;
      break;
    case 2:
      value = p.view.getUint16(offset);
      break;
    case 4:
      value = p.view.getUint32(offset);
      break;
    case 8: {
      const large = p.view.getBigUint64(offset);
      if (large > BigInt(Number.MAX_SAFE_INTEGER)) return null;
      value = Number(large);
      break;
    }
    default:
      return null;
  }
  return { value, next: offset + size };
}

function parseIloc(source: Cursor, box: Box): Map<number, Extent> {
  const p = payloadOf(source, box);
  const extents = new Map<number, Extent>();
  const end = p.bytes.length;
  if (end < 8) return extents;
  const version = p.bytes[0] ?? 0;
  let offset = 4;
  const offsetSize = (p.bytes[offset] ?? 0) >> 4;
  const lengthSize = (p.bytes[offset] ?? 0) & 0x0f;
  const baseSize = (p.bytes[offset + 1] ?? 0) >> 4;
  const indexSize = (p.bytes[offset + 1] ?? 0) & 0x0f;
  offset += 2;
  if (!validFieldSize(offsetSize) || !validFieldSize(lengthSize) || !validFieldSize(baseSize) || !validFieldSize(indexSize)) {
    return extents;
  }
  let count = 0;
  if (version < 2) {
    if (offset + 2 > end) return extents;
    count = p.view.getUint16(offset);
    offset += 2;
  } else {
    if (offset + 4 > end) return extents;
    count = p.view.getUint32(offset);
    offset += 4;
  }
  if (count === 0 || count > MAX_ENTRIES) return extents;

  for (let i = 0; i < count; i += 1) {
    let id: number;
    if (version < 2) {
      if (offset + 2 > end) return extents;
      id = p.view.getUint16(offset);
      offset += 2;
    } else {
      if (offset + 4 > end) return extents;
      id = p.view.getUint32(offset);
      offset += 4;
    }
    let method = 0;
    if (version === 1 || version === 2) {
      if (offset + 2 > end) return extents;
      method = p.view.getUint16(offset) & 0x0f;
      offset += 2;
    }
    if (offset + 2 > end) return extents;
    const dataRef = p.view.getUint16(offset);
    offset += 2;
    const base = readN(p, offset, baseSize);
    if (!base) return extents;
    offset = base.next;
    if (offset + 2 > end) return extents;
    const extentCount = p.view.getUint16(offset);
    offset += 2;
    if (extentCount === 0 || extentCount > MAX_ENTRIES) continue;

    let first = 0;
    let total = 0;
    let contiguous = true;
    let valid = true;
    for (let j = 0; j < extentCount; j += 1) {
      if ((version === 1 || version === 2) && indexSize > 0) {
        offset += indexSize;
        if (offset > end) return extents;
      }
      const extOffset = readN(p, offset, offsetSize);
      if (!extOffset) return extents;
      offset = extOffset.next;
      const extLength = readN(p, offset, lengthSize);
      if (!extLength) return extents;
      offset = extLength.next;
      const absolute = base.value + extOffset.value;
      if (!Number.isSafeInteger(absolute)) {
        valid = false;
        break;
      }
      if (j === 0) first = absolute;
      else if (absolute !== first + total) contiguous = false;
      if (!Number.isSafeInteger(total + extLength.value)) {
        valid = false;
        break;
      }
      total += extLength.value;
    }
    if (method !== 0 || !valid || !contiguous || dataRef !== 0 || total <= 0) continue;
    extents.set(id, { offset: first, length: total });
  }
  return extents;
}

function isExifInfo(info: ItemInfo): boolean {
  return info.type === "Exif" || info.ctype.toLowerCase().includes("exif");
}

function isXmpInfo(info: ItemInfo): boolean {
  const ctype = info.ctype.toLowerCase();
  return ctype.includes("rdf+xml") || ctype.includes("xmp");
}

function pickExtent(
  infos: Map<number, ItemInfo>,
  extents: Map<number, Extent>,
  want: (info: ItemInfo) => boolean,
): Extent | undefined {
  let picked: { id: number; extent: Extent } | undefined;
  for (const [id, info] of infos) {
    if (!want(info)) continue;
    const extent = extents.get(id);
    if (!extent) continue;
    if (!picked || id < picked.id) picked = { id, extent };
  }
  return picked?.extent;
}

function readExtent(source: Cursor, extent: Extent): Uint8Array | undefined {
  if (
    extent.offset < 0 ||
    extent.length <= 0 ||
    extent.length > MAX_ITEM_BYTES ||
    extent.offset > source.bytes.length - extent.length
  ) {
    return undefined;
  }
  return source.bytes.subarray(extent.offset, extent.offset + extent.length);
}

function isTiffHeader(bytes: Uint8Array, offset: number): boolean {
  if (offset < 0 || offset + 4 > bytes.length) return false;
  return (
    (bytes[offset] === 0x49 && bytes[offset + 1] === 0x49 && bytes[offset + 2] === 0x2a && bytes[offset + 3] === 0x00) ||
    (bytes[offset] === 0x4d && bytes[offset + 1] === 0x4d && bytes[offset + 2] === 0x00 && bytes[offset + 3] === 0x2a)
  );
}

function unwrapExif(payload: Uint8Array): Uint8Array | undefined {
  if (payload.length > 4) {
    const view = new DataView(payload.buffer, payload.byteOffset, payload.byteLength);
    const offset = view.getUint32(0);
    for (const start of [4 + offset, offset]) {
      if (isTiffHeader(payload, start)) return payload.slice(start);
    }
  }
  if (payload.length >= 6 && ascii(payload, 0, 6) === "Exif\u0000\u0000" && isTiffHeader(payload, 6)) {
    return payload.slice(6);
  }
  if (isTiffHeader(payload, 0)) return payload.slice();
  return undefined;
}

function truthy(value: string): boolean {
  const trimmed = value.trim();
  return trimmed === "1" || trimmed.toLowerCase() === "true";
}

function parseCount(value: string): number {
  const trimmed = value.trim();
  if (!/^-?\d+$/.test(trimmed) || trimmed.length > 20) return Number.NaN;
  const parsed = Number(trimmed);
  return Number.isSafeInteger(parsed) && parsed >= 0 ? parsed : Number.NaN;
}

/**
 * Detect the motion markers Android cameras write in XMP. Those files carry
 * their clip inside the HEIC container, so transcoding the still would destroy
 * the live photo; the upload pipeline passes them through untouched.
 */
export function xmpDeclaresMotion(xmp: string): boolean {
  const values = new Map<string, string[]>();
  const record = (name: string, value: string) => {
    const list = values.get(name) ?? [];
    list.push(value);
    values.set(name, list);
  };

  const attrPattern = /\b(?:[\w.-]+:)?(MotionPhoto|MicroVideo|MicroVideoOffset|VideoLength)\s*=\s*(["'])([^"']*)\2/gi;
  for (const match of xmp.matchAll(attrPattern)) {
    if (match[1] && match[3] !== undefined) record(match[1], match[3]);
  }
  const elementPattern =
    /<(?:[\w.-]+:)?(MotionPhoto|MicroVideo|MicroVideoOffset|VideoLength)(?:\s[^>]*)?>([^<]*)<\/(?:[\w.-]+:)?\1\s*>/gi;
  for (const match of xmp.matchAll(elementPattern)) {
    if (match[1] && match[2] !== undefined) record(match[1], match[2]);
  }

  const motionValues = values.get("MotionPhoto") ?? [];
  if (motionValues.length > 0) {
    for (const raw of motionValues) {
      const value = parseCount(raw);
      if (Number.isNaN(value)) continue;
      if (value !== 1) return false;
    }
    if (motionValues.some((raw) => parseCount(raw) === 1)) return true;
  }
  if ((values.get("MicroVideo") ?? []).some(truthy)) return true;
  if ((values.get("MicroVideoOffset") ?? []).some((raw) => (parseCount(raw) || 0) > 0)) return true;
  if ((values.get("VideoLength") ?? []).some((raw) => (parseCount(raw) || 0) > 0)) return true;

  const itemPattern = /<(?:\w+:)?Item\b[^>]*>/gi;
  for (const match of xmp.matchAll(itemPattern)) {
    const tag = match[0];
    const attributes = new Map<string, string>();
    const attributePattern = /\b(?:[\w.-]+:)?(Semantic|Mime|Length)\s*=\s*(["'])([^"']*)\2/gi;
    for (const attr of tag.matchAll(attributePattern)) {
      if (attr[1] && attr[3] !== undefined) attributes.set(attr[1].toLowerCase(), attr[3]);
    }
    const semantic = attributes.get("semantic")?.toLowerCase();
    const mime = attributes.get("mime")?.toLowerCase() ?? "";
    const length = parseCount(attributes.get("length") ?? "");
    if (semantic !== "motionphoto" || Number.isNaN(length) || length <= 0) continue;
    if (mime === "" || mime.startsWith("video/")) return true;
  }
  return false;
}

export interface HeicMetadata {
  /** Raw TIFF block, without the `Exif\0\0` file prefix. */
  exif?: Uint8Array;
  /** Raw XMP packet. */
  xmp?: Uint8Array;
  declaresMotion: boolean;
}

export function extractHeicMetadata(bytes: Uint8Array): HeicMetadata {
  const source = cursor(bytes);
  const meta = findTopLevel(source, "meta");
  if (!meta || meta.dataStart + 4 > meta.end) return { declaresMotion: false };

  const children = childBoxes(source, meta.dataStart + 4, meta.end);
  const iinf = children.find((child) => child.type === "iinf");
  const iloc = children.find((child) => child.type === "iloc");
  if (!iinf || !iloc) return { declaresMotion: false };

  const infos = parseIinf(source, iinf);
  const extents = parseIloc(source, iloc);

  let exif: Uint8Array | undefined;
  const exifExtent = pickExtent(infos, extents, isExifInfo);
  if (exifExtent) {
    const payload = readExtent(source, exifExtent);
    if (payload) exif = unwrapExif(payload);
  }

  let xmp: Uint8Array | undefined;
  const xmpExtent = pickExtent(infos, extents, isXmpInfo);
  if (xmpExtent) xmp = readExtent(source, xmpExtent);

  const declaresMotion = xmp ? xmpDeclaresMotion(new TextDecoder().decode(xmp)) : false;
  return { exif, xmp, declaresMotion };
}

/** Decoded pixels are upright, so clear the source rotation before injecting. */
export function normalizeExifOrientation(tiff: Uint8Array): Uint8Array {
  const out = tiff.slice();
  if (out.length < 8) return out;
  const little = out[0] === 0x49 && out[1] === 0x49;
  const big = out[0] === 0x4d && out[1] === 0x4d;
  if (!little && !big) return out;
  const view = new DataView(out.buffer, out.byteOffset, out.byteLength);
  if (view.getUint16(2, little) !== 42) return out;
  const ifd = view.getUint32(4, little);
  if (ifd + 2 > out.length) return out;
  const count = view.getUint16(ifd, little);
  const entries = ifd + 2;
  for (let i = 0; i < count; i += 1) {
    const entry = entries + i * 12;
    if (entry + 12 > out.length) break;
    if (view.getUint16(entry, little) !== 0x0112) continue;
    if (view.getUint16(entry + 2, little) === 3 && view.getUint32(entry + 4, little) === 1) {
      view.setUint16(entry + 8, 1, little);
    }
    break;
  }
  return out;
}

export interface JpegMetadata {
  exif?: Uint8Array;
  xmp?: Uint8Array;
}

function app1Segment(prefix: Uint8Array, payload: Uint8Array, label: string): Uint8Array {
  const dataLength = prefix.length + payload.length;
  if (dataLength > MAX_APP1_PAYLOAD) throw new Error(`heic: ${label} metadata exceeds JPEG APP1 size`);
  const segment = new Uint8Array(4 + dataLength);
  segment[0] = 0xff;
  segment[1] = 0xe1;
  const length = dataLength + 2;
  segment[2] = (length >> 8) & 0xff;
  segment[3] = length & 0xff;
  segment.set(prefix, 4);
  segment.set(payload, 4 + prefix.length);
  return segment;
}

/** Copy the required metadata into a JPEG as APP1 segments after SOI. */
export function injectJpegMetadata(jpeg: Uint8Array, metadata: JpegMetadata): Uint8Array {
  if (jpeg.length < 2 || jpeg[0] !== 0xff || jpeg[1] !== 0xd8) throw new Error("heic: invalid JPEG output");
  const segments: Uint8Array[] = [];
  if (metadata.exif && metadata.exif.length > 0) {
    segments.push(app1Segment(EXIF_PREFIX, normalizeExifOrientation(metadata.exif), "Exif"));
  }
  if (metadata.xmp && metadata.xmp.length > 0) {
    segments.push(app1Segment(XMP_PREFIX, metadata.xmp, "XMP"));
  }
  if (segments.length === 0) return jpeg;

  let size = 2;
  for (const segment of segments) size += segment.length;
  size += jpeg.length - 2;
  const output = new Uint8Array(size);
  output.set(jpeg.subarray(0, 2), 0);
  let offset = 2;
  for (const segment of segments) {
    output.set(segment, offset);
    offset += segment.length;
  }
  output.set(jpeg.subarray(2), offset);
  return output;
}
