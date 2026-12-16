import { RouterProvider } from "@tanstack/react-router";
import { StrictMode } from "react";
import { createRoot } from "react-dom/client";
import { AppProviders } from "@/app/providers/AppProviders";
import { router } from "@/app/router";
import "@/lib/i18n";
import "@/app/styles/app.css";

const container = document.getElementById("root");
if (!container) throw new Error("main: #root is missing from index.html");

createRoot(container).render(
  <StrictMode>
    <AppProviders>
      <RouterProvider router={router} />
    </AppProviders>
  </StrictMode>,
);
