const HEIC_MIME: Record<string, true> = {
  "image/heic": true,
  "image/heif": true,
  "image/heic-sequence": true,
  "image/heif-sequence": true,
};

const HEIC_EXTENSION = /\.(?:heic|heif)$/i;
const AVIF_BRANDS: Record<string, true> = { avif: true, avis: true };
const HEVC_BRANDS: Record<string, true> = {
  heic: true,
  heix: true,
  hevc: true,
  hevx: true,
  heim: true,
  heis: true,
  hevm: true,
  hevs: true,
};
const GENERIC_BRANDS: Record<string, true> = { mif1: true, msf1: true };

type FileIdentity = Pick<File, "name" | "type">;

/** Sync shape check used before reading bytes, including empty MIME pickers. */
export function isHeicFile(file: FileIdentity): boolean {
  return HEIC_MIME[file.type.toLowerCase()] === true || HEIC_EXTENSION.test(file.name);
}

/** Image media acceptance: regular image MIME plus HEIC/HEIF by name. */
export function isImageMedia(file: FileIdentity): boolean {
  return file.type.startsWith("image/") || isHeicFile(file);
}

export function isVideoMedia(file: FileIdentity): boolean {
  return file.type.startsWith("video/");
}

function ascii(bytes: Uint8Array, start: number, end: number): string {
  let value = "";
  for (let i = start; i < end; i += 1) value += String.fromCharCode(bytes[i] ?? 0);
  return value;
}

/** Trust the `ftyp` brand, not the file extension: a renamed AVIF is not HEIC. */
export function sniffHeic(bytes: Uint8Array): boolean {
  if (bytes.length < 12) return false;
  const view = new DataView(bytes.buffer, bytes.byteOffset, bytes.byteLength);
  const declared = view.getUint32(0);
  if (ascii(bytes, 4, 8) !== "ftyp") return false;
  if (declared !== 0 && (declared < 12 || declared > bytes.length)) return false;

  const end = declared === 0 ? bytes.length : declared;
  const brands = [ascii(bytes, 8, 12)];
  for (let offset = 16; offset + 4 <= end; offset += 4) {
    brands.push(ascii(bytes, offset, offset + 4));
  }
  if (brands.some((brand) => AVIF_BRANDS[brand] === true)) return false;
  if (brands.some((brand) => HEVC_BRANDS[brand] === true)) return true;
  const major = brands[0];
  return major !== undefined && GENERIC_BRANDS[major] === true;
}
