import { ChevronLeft, Maximize2, Minimize2 } from "lucide-react";
import { useEffect, useRef, useState, type ReactNode } from "react";
import { useTranslation } from "react-i18next";

interface SideSheetProps {
  /** The active section, shown beside the back control. */
  title: string;
  /** True while the sheet plays its exit animation before the route changes. */
  closing?: boolean;
  /** Whether the sheet may widen to cover the reading surface. */
  expandable?: boolean;
  onClose: () => void;
  children: ReactNode;
}

/**
 * The Bonjour navigation panel: the section slides out from behind the
 * workspace rail while the reading surface stays mounted and dims behind it.
 * The rail keeps working; only the content to its right is covered.
 */
export function SideSheet({
  title,
  closing = false,
  expandable = true,
  onClose,
  children,
}: SideSheetProps) {
  const { t } = useTranslation();
  const backRef = useRef<HTMLButtonElement>(null);
  const sheetRef = useRef<HTMLElement>(null);
  /** The sheet keeps its place; widening only changes how much of it shows. */
  const [expanded, setExpanded] = useState(false);
  const isExpanded = expandable && expanded;

  useEffect(() => {
    const previousOverflow = document.body.style.overflow;
    document.body.style.overflow = "hidden";
    // The phone sheet has no back control, so the panel itself takes focus.
    const back = backRef.current;
    (back?.offsetParent ? back : sheetRef.current)?.focus();

    return () => {
      document.body.style.overflow = previousOverflow;
    };
  }, []);

  // Escape steps back out of the wide panel before it leaves the surface.
  useEffect(() => {
    const onKeyDown = (event: KeyboardEvent) => {
      if (event.key !== "Escape") return;
      if (isExpanded) {
        setExpanded(false);
        return;
      }
      onClose();
    };
    document.addEventListener("keydown", onKeyDown);
    return () => document.removeEventListener("keydown", onKeyDown);
  }, [isExpanded, onClose]);

  return (
    <>
      <button
        type="button"
        className="sheet-scrim"
        data-closing={closing || undefined}
        aria-label={t("common.close")}
        tabIndex={-1}
        onClick={onClose}
      />

      <div className="sheet-clip">
        <section
          ref={sheetRef}
          className="sheet"
          data-closing={closing || undefined}
          data-expanded={isExpanded || undefined}
          role="dialog"
          tabIndex={-1}
          aria-labelledby="sheet-title"
        >
          <header className="sheet__bar">
            <button ref={backRef} type="button" className="sheet__back" onClick={onClose}>
              <ChevronLeft size={16} strokeWidth={1.8} aria-hidden="true" />
              <span>{t("panel.back")}</span>
            </button>
            <h1 id="sheet-title" className="sheet__title">
              {title}
            </h1>
            {expandable ? (
              <button
                type="button"
                className="sheet__expand"
                aria-label={t(isExpanded ? "panel.collapse" : "panel.expand")}
                aria-pressed={isExpanded}
                onClick={() => setExpanded((current) => !current)}
              >
                {isExpanded ? (
                  <Minimize2 size={16} strokeWidth={1.8} aria-hidden="true" />
                ) : (
                  <Maximize2 size={16} strokeWidth={1.8} aria-hidden="true" />
                )}
              </button>
            ) : null}
          </header>

          {children}
        </section>
      </div>
    </>
  );
}
