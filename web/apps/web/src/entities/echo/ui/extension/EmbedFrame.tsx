import { Loader2 } from "lucide-react";
import { useState } from "react";
import { cn } from "@ech0/ui/cn";

interface EmbedFrameProps {
  src: string;
  title: string;
  className?: string;
  allow?: string;
  allowFullScreen?: boolean;
  sandbox?: string;
}

/** A third-party embed with a quiet loading state until its document arrives. */
export function EmbedFrame({
  src,
  title,
  className,
  allow,
  allowFullScreen,
  sandbox,
}: EmbedFrameProps) {
  const [ready, setReady] = useState(false);

  return (
    <div className={cn("relative w-full overflow-hidden bg-soft", className)}>
      {!ready ? (
        <span
          aria-hidden="true"
          className="pointer-events-none absolute inset-0 grid place-items-center text-muted"
        >
          <Loader2 className="size-4 animate-spin motion-reduce:animate-none" />
        </span>
      ) : null}
      <iframe
        src={src}
        title={title}
        loading="lazy"
        allow={allow}
        allowFullScreen={allowFullScreen}
        sandbox={sandbox}
        referrerPolicy="no-referrer"
        onLoad={() => setReady(true)}
        className="absolute inset-0 size-full border-0"
      />
    </div>
  );
}
