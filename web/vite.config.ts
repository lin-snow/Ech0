import { defineConfig } from "vite-plus";

export default defineConfig({
  staged: {
    "*": "vp check --fix",
  },
  fmt: {
    // TanStack Router rewrites this file; formatting it would fail on every
    // route change until the generator runs again.
    ignorePatterns: ["apps/web/src/routeTree.gen.ts", "packages/tokens/generated/**"],
  },
  lint: {
    plugins: ["react", "typescript", "oxc"],
    rules: {
      "react/rules-of-hooks": "error",
      "react/only-export-components": ["warn", { allowConstantExport: true }],
      "vite-plus/prefer-vite-plus-imports": "error",
    },
    options: { typeAware: true, typeCheck: true },
    overrides: [
      {
        files: ["apps/web/src/routes/**"],
        rules: { "react/only-export-components": "off" },
      },
      {
        // Base UI is an implementation detail of @ech0/ui. The shell's toast
        // provider is the one temporary exception until its host moves into
        // the package.
        files: [
          "apps/web/src/features/**",
          "apps/web/src/routes/**",
          "apps/web/src/entities/**",
          "apps/web/src/shared/**",
          "apps/web/src/pages/**",
          "apps/web/src/components/**",
        ],
        rules: {
          "no-restricted-imports": [
            "error",
            {
              patterns: [
                {
                  group: ["@base-ui/react", "@base-ui/react/*"],
                  message:
                    "Import UI primitives from @ech0/ui/*; only packages/ui may import Base UI.",
                },
              ],
            },
          ],
        },
      },
      {
        // Dependency direction: http/ and types.ts are the bottom layer.
        files: ["packages/api-client/src/http/**", "packages/api-client/src/types.ts"],
        rules: {
          "no-restricted-imports": [
            "error",
            {
              patterns: [
                {
                  group: ["**/endpoints/**", "**/client"],
                  message:
                    "http/ and types.ts are the bottom layer; import from endpoints or client.",
                },
              ],
            },
          ],
        },
      },
      {
        // Endpoints may use http/ and types/ only; importing client closes a cycle.
        files: ["packages/api-client/src/endpoints/**"],
        rules: {
          "no-restricted-imports": [
            "error",
            {
              patterns: [
                { group: ["**/client"], message: "endpoints must not import client (cycle)." },
              ],
            },
          ],
        },
      },
    ],
    jsPlugins: [{ name: "vite-plus", specifier: "vite-plus/oxlint-plugin" }],
  },
  pack: {
    dts: true,
    sourcemap: true,
    platform: "neutral",
    workspace: ["packages/*"],
  },
  run: {
    cache: true,
  },
});
