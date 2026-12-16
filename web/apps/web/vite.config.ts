import { fileURLToPath, URL } from "node:url";
import tailwindcss from "@tailwindcss/vite";
import { tanstackRouter } from "@tanstack/router-plugin/vite";
import react from "@vitejs/plugin-react";
import { defineConfig } from "vite-plus";
import { compression } from "vite-plugin-compression2";

// The Go server owns one origin in production. During frontend development
// Vite owns the page, so API requests are forwarded to the backend.
const apiOrigin = process.env.ECH0_API_ORIGIN ?? "http://localhost:6277";
const proxy = {
  "/api": { target: apiOrigin, changeOrigin: true },
  "^/cap/": { target: apiOrigin, changeOrigin: true },
  "/files": { target: apiOrigin, changeOrigin: true },
  "/storages": { target: apiOrigin, changeOrigin: true },
};

export default defineConfig({
  plugins: [
    tanstackRouter({ target: "react", autoCodeSplitting: true }),
    react(),
    tailwindcss(),
    // Writes a .gz sibling next to every asset over the threshold; the Go
    // server negotiates those siblings instead of compressing per request.
    compression({
      threshold: 10240,
      include: [/\.(?:js|mjs|css|html|svg)$/i],
    }),
  ],
  resolve: {
    alias: {
      "@": fileURLToPath(new URL("./src", import.meta.url)),
    },
  },
  // The Go binary embeds this exact directory (//go:embed all:dist), so the
  // build writes straight into it and no copy step can drift.
  build: {
    outDir: "../../../internal/server/web/dist",
    emptyOutDir: true,
  },
  test: {
    environment: "jsdom",
    include: ["src/**/*.test.{ts,tsx}"],
    setupFiles: ["./src/test/setup.ts"],
  },
  server: { proxy },
  preview: { proxy },
});
