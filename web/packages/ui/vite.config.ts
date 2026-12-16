import { defineConfig } from "vite-plus";

export default defineConfig({
  pack: {
    // One entry per public subpath. The package has no root barrel: consumers
    // import `@ech0/ui/button`, never `@ech0/ui`.
    entry: ["src/*/index.ts"],
    // Match the sibling packages and the exports map: plain .js is ESM here
    // because package.json declares "type": "module".
    outExtensions: () => ({ js: ".js", dts: ".d.ts" }),
  },
  test: {
    environment: "jsdom",
    include: ["src/**/*.test.{ts,tsx}"],
    setupFiles: ["./src/test/setup.ts"],
  },
});
