// Solves one challenge away from the main thread. The hook terminates this
// worker to cancel, so no cancellation message is needed.
import { solve } from "./protocol";
import type { SolveRequest, SolveResponse } from "./types";

const ctx = self as unknown as Worker;

ctx.onmessage = (event: MessageEvent<SolveRequest>) => {
  const { id, token, challenge } = event.data;
  try {
    const solutions = solve(token, challenge, (done, total) => {
      const message: SolveResponse = { id, type: "progress", done, total };
      ctx.postMessage(message);
    });
    const message: SolveResponse = { id, type: "done", solutions };
    ctx.postMessage(message);
  } catch (error) {
    const message: SolveResponse = {
      id,
      type: "error",
      message: error instanceof Error ? error.message : "captcha: solver failed",
    };
    ctx.postMessage(message);
  }
};
