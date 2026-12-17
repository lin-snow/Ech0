import { defineConfig } from "vite-plus";

export default defineConfig({
  pack: {
    // One cohesive public entry: the renderer has no independently importable
    // subpaths, so this is not a barrel that defeats tree-shaking.
    entry: ["src/index.ts"],
    outExtensions: () => ({ js: ".js", dts: ".d.ts" }),
  },
  test: {
    // Rendering is pure string work; the package never touches the DOM.
    environment: "node",
    include: ["src/**/*.test.ts"],
  },
});
