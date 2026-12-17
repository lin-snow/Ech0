import type { ReactNode } from "react";

/** A form-level failure. Field errors stay beside their fields instead. */
export function FormAlert({ children }: { children: ReactNode }) {
  return (
    <div
      role="alert"
      className="rounded-control border border-danger/40 bg-danger/10 px-md py-sm text-sm leading-relaxed text-danger"
    >
      {children}
    </div>
  );
}
