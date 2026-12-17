import { Outlet, createFileRoute, useMatchRoute } from "@tanstack/react-router";
import { useTranslation } from "react-i18next";
import { requireAdministrator } from "../../app/access";
import { PanelShell } from "../../app/layouts/PanelShell";
import { SectionNav } from "../../app/layouts/SectionNav";
import { ADMIN_NAV } from "../../app/navigation";

export const Route = createFileRoute("/_panel/admin")({
  beforeLoad: async ({ context, location }) => {
    await requireAdministrator(context, location.href);
  },
  component: AdminLayout,
});

/** Instance administration; every child inherits the administrator gate. */
function AdminLayout() {
  const { t } = useTranslation();
  const matchRoute = useMatchRoute();
  const active = ADMIN_NAV.flatMap((group) => group.items).find((item) =>
    Boolean(matchRoute({ to: item.to, fuzzy: !item.exact })),
  );

  return (
    <PanelShell
      navigation={<SectionNav groups={ADMIN_NAV} labelKey="admin.title" />}
      title={t(active?.labelKey ?? "admin.title")}
    >
      <div className="admin-surface">
        <Outlet />
      </div>
    </PanelShell>
  );
}
