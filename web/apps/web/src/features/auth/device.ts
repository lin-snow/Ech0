export const DEVICE_CODE_LENGTH = 8;

/** Strip separators and case so paste, typing and the URL all agree. */
export function rawDeviceCode(value: string): string {
  return value
    .toUpperCase()
    .replace(/[^A-Z0-9]/g, "")
    .slice(0, DEVICE_CODE_LENGTH);
}

/** The server's user code is base32 in `XXXX-XXXX` form. */
export function formatDeviceCode(value: string): string {
  const code = rawDeviceCode(value);
  return code.length > 4 ? `${code.slice(0, 4)}-${code.slice(4)}` : code;
}
