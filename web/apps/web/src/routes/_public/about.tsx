import { createFileRoute } from "@tanstack/react-router";
import { AboutPanel } from "../../components/ui/AboutPanel";

export const Route = createFileRoute("/_public/about")({
  component: AboutPage,
});

function AboutPage() {
  return <AboutPanel />;
}
