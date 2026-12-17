import { Link } from "@tanstack/react-router";
import type { ReactNode } from "react";
import type { EchoView } from "../model/types";

export interface EchoDetailLinkProps {
  echo: Pick<EchoView, "id" | "kind">;
  className?: string;
  /** Names the destination for screen readers when the link is an icon. */
  label?: string;
  /** Optional fragment on the destination, such as `comments`. */
  hash?: string;
  children: ReactNode;
}

/**
 * Points at the surface that owns the Echo's thread: an article has its own
 * reading page, everything else lives at the Echo route.
 */
export function EchoDetailLink({ echo, className, label, hash, children }: EchoDetailLinkProps) {
  return echo.kind === "article" ? (
    <Link
      to="/articles/$articleId"
      params={{ articleId: echo.id }}
      hash={hash}
      className={className}
      aria-label={label}
    >
      {children}
    </Link>
  ) : (
    <Link
      to="/echo/$echoId"
      params={{ echoId: echo.id }}
      hash={hash}
      className={className}
      aria-label={label}
    >
      {children}
    </Link>
  );
}
