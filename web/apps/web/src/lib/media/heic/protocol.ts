export interface HeicWorkerRequest {
  id: number;
  buffer: ArrayBuffer;
}

export type HeicWorkerResponse =
  | {
      id: number;
      ok: true;
      converted: false;
      reason: "not-heic" | "motion";
    }
  | {
      id: number;
      ok: true;
      converted: true;
      buffer: ArrayBuffer;
      width: number;
      height: number;
    }
  | {
      id: number;
      ok: false;
      error: string;
    };
