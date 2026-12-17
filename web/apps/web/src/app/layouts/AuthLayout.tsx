import type { ReactNode } from "react";
import { AuthFooter } from "./AuthFooter";

interface AuthLayoutProps {
  children: ReactNode;
  /**
   * The quiet way back. A wizard renders its own back control, so it turns
   * this off rather than showing two of them.
   */
  footer?: boolean;
}

/**
 * Credential screens: one open column, no frame — the form's own rules are
 * the only lines.
 */
export function AuthLayout({ children, footer = true }: AuthLayoutProps) {
  return (
    <div className="flex min-h-dvh flex-col bg-page px-lg text-ink sm:px-0">
      <main
        id="main"
        className="mx-auto flex w-full max-w-[20rem] flex-1 flex-col justify-center py-2xl"
      >
        {children}
        {footer ? <AuthFooter /> : null}
      </main>
    </div>
  );
}
