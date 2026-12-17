import { cn } from "./cn";

export type ClassName<State> = string | ((state: State) => string | undefined) | undefined;

/**
 * Base UI parts accept either a class string or a function of their state.
 * A wrapper must preserve both forms while still merging its own classes.
 */
export function mergeClassName<State>(
  base: string,
  className: ClassName<State>,
): string | ((state: State) => string) {
  if (typeof className === "function") {
    return (state) => cn(base, className(state));
  }

  return cn(base, className);
}
