import { defineConfig } from "vite-plus";

export default defineConfig({
  test: {
    // Tokens are plain data; the package never touches the DOM.
    environment: "node",
    include: ["src/**/*.test.ts"],
  },
});
