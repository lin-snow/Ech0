import { createContext, useContext } from "react";

export type StepUpMethod = "password" | "passkey" | "oauth";

/**
 * OAuth step-up runs in a popup so the opener keeps the dialog, the form, and
 * the pending action. The popup posts these events on the session channel.
 */
export const stepUpOAuthWindowName = "ech0-stepup-oauth";
export const stepUpOAuthSuccessEvent = "stepup-oauth:success";
export const stepUpOAuthFailureEvent = "stepup-oauth:failure";

export interface StepUpRunOptions {
  /** authz actions the caller is proving freshness for, e.g. `["user.transfer"]`. */
  actions?: readonly string[];
  title?: string;
  description?: string;
  method?: StepUpMethod;
}

export interface StepUpState {
  open: boolean;
  request: StepUpRunOptions;
}

export interface StepUpController {
  state: StepUpState;
  /**
   * Run `action` with a fresh credential. If the server answers
   * `SESSION_STALE`, ask the user to prove it is them and retry exactly once.
   */
  run: <T>(action: () => Promise<T>, options?: StepUpRunOptions) => Promise<T>;
  confirmPassword: (password: string) => Promise<void>;
  confirmPasskey: () => Promise<void>;
  close: () => void;
}

export const StepUpContext = createContext<StepUpController | null>(null);

export function useStepUp(): StepUpController {
  const value = useContext(StepUpContext);
  if (!value) throw new Error("useStepUp must be used inside StepUpProvider");
  return value;
}

/** The user dismissed the step-up dialog; the caller aborts silently. */
export class StepUpCancelled extends Error {
  constructor() {
    super("step-up cancelled");
    this.name = "StepUpCancelled";
  }
}

/** A second SESSION_STALE after a successful step-up: the session is broken. */
export class StepUpLoopError extends Error {
  constructor() {
    super("step-up did not refresh the session");
    this.name = "StepUpLoopError";
  }
}
