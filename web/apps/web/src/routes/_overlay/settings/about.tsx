import { createFileRoute } from "@tanstack/react-router";
import { AboutPanel } from "../../../components/ui/AboutPanel";

export const Route = createFileRoute("/_overlay/settings/about")({
  component: AboutSettings,
});

function AboutSettings() {
  return (
    <div className="max-w-[28rem] py-1">
      <AboutPanel />
    </div>
  );
}
