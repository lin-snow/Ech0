/** The PoW parameters the server hands out with every challenge. */
export interface ChallengeParams {
  /** Number of independent hashes to solve. */
  c: number;
  /** Hex characters of salt. */
  s: number;
  /** Hex characters of the target prefix. */
  d: number;
}

export interface Challenge {
  token: string;
  challenge: ChallengeParams;
  expires: number;
}

export interface SolveRequest {
  id: number;
  token: string;
  challenge: ChallengeParams;
}

export type SolveResponse =
  | { id: number; type: "progress"; done: number; total: number }
  | { id: number; type: "done"; solutions: number[] }
  | { id: number; type: "error"; message: string };
