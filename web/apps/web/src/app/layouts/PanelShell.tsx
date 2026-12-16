import { Link } from "@tanstack/react-router";
import { ArrowLeft, Menu, X } from "lucide-react";
import { useEffect, useRef, useState, type MouseEvent, type ReactNode } from "react";
import { useTranslation } from "react-i18next";
import { Brand } from "@/components/ui/Brand";
import { PageHeader } from "@/components/ui/Page";

interface PanelShellProps {
  /** The current section's SectionNav; the shell does not choose it. */
  navigation: ReactNode;
  /** The active section title, shown in the page head and the mobile bar. */
  title: string;
  children: ReactNode;
}

/**
 * The management workspace: a full-height sidebar on wide screens, a slide-over
 * drawer on narrow ones, and a full-width content column. Entering a panel is a
 * mode switch; the sidebar keeps every section one click away.
 */
export function PanelShell({ navigation, title, children }: PanelShellProps) {
  const { t } = useTranslation();
  const [open, setOpen] = useState(false);
  const menuButtonRef = useRef<HTMLButtonElement>(null);
  const closeButtonRef = useRef<HTMLButtonElement>(null);

  useEffect(() => {
    if (!open) return;

    closeButtonRef.current?.focus();
    const previousOverflow = document.body.style.overflow;
    document.body.style.overflow = "hidden";

    const onKeyDown = (event: KeyboardEvent) => {
      if (event.key === "Escape") {
        setOpen(false);
        menuButtonRef.current?.focus();
      }
    };
    document.addEventListener("keydown", onKeyDown);

    return () => {
      document.body.style.overflow = previousOverflow;
      document.removeEventListener("keydown", onKeyDown);
    };
  }, [open]);

  const closeSidebar = () => {
    setOpen(false);
    menuButtonRef.current?.focus();
  };

  return (
    <div className="panel-page">
      <aside
        id="panel-sidebar"
        className="panel-sidebar"
        data-open={open || undefined}
        aria-label={t("panel.navigation")}
      >
        <div className="panel-sidebar__brand">
          <Link to="/" className="panel-sidebar__brand-link" aria-label={t("brand.name")}>
            <Brand />
          </Link>
          <button
            ref={closeButtonRef}
            type="button"
            className="icon-btn panel-sidebar__close"
            aria-label={t("panel.closeMenu")}
            onClick={closeSidebar}
          >
            <X size={16} strokeWidth={1.6} />
          </button>
        </div>

        <div
          className="panel-sidebar__nav x-scrollbar"
          onClick={(event: MouseEvent<HTMLDivElement>) => {
            // A link closes the drawer and returns focus to the menu button.
            if (open && (event.target as Element).closest("a")) closeSidebar();
          }}
        >
          {navigation}
        </div>

        <div className="panel-sidebar__foot">
          <Link to="/" className="panel-sidebar__back">
            <ArrowLeft size={15} strokeWidth={1.6} aria-hidden="true" />
            {t("panel.back")}
          </Link>
        </div>
      </aside>

      {open ? (
        <button
          type="button"
          className="panel-scrim"
          aria-label={t("panel.closeMenu")}
          onClick={closeSidebar}
        />
      ) : null}

      <div className="panel-main">
        <header className="panel-topbar">
          <button
            ref={menuButtonRef}
            type="button"
            className="icon-btn"
            aria-label={t("panel.openMenu")}
            aria-controls="panel-sidebar"
            aria-expanded={open}
            onClick={() => setOpen(true)}
          >
            <Menu size={18} strokeWidth={1.6} />
          </button>
          <span className="panel-topbar__title">{title}</span>
        </header>

        <div className="panel-content">
          <div className="hidden md:block">
            <PageHeader title={title} />
          </div>
          {children}
        </div>
      </div>
    </div>
  );
}
