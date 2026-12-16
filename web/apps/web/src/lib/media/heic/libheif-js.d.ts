declare module "libheif-js/libheif-wasm/libheif.js" {
  export interface HeifImage {
    get_width(): number;
    get_height(): number;
    is_primary(): boolean;
    display(imageData: ImageData, callback: (image: ImageData | null) => void): void;
    free(): void;
  }

  export interface HeifDecoder {
    decode(data: Uint8Array): HeifImage[];
  }

  export interface LibHeif {
    HeifDecoder: new () => HeifDecoder;
  }

  export default function init(options?: { wasmBinary?: ArrayBuffer }): Promise<LibHeif>;
}
