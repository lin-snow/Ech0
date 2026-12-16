import { Outlet, createFileRoute } from "@tanstack/react-router";
import { AuthLayout } from "../app/layouts/AuthLayout";

export const Route = createFileRoute("/_setup")({
  component: RouteComponent,
});

/** First run shares the credential shell; its wizard owns the back control. */
function RouteComponent() {
  return (
    <AuthLayout footer={false}>
      <Outlet />
    </AuthLayout>
  );
}
