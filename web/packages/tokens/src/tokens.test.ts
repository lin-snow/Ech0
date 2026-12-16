import { describe, expect, it } from "vite-plus/test";
import {
  colorScheme,
  foundation,
  foundationOklch,
  oklch,
  tailwindTheme,
  themeNames,
  themes,
  type TokenMap,
} from "./tokens";

function keys(tokens: TokenMap): string[] {
  return Object.keys(tokens).sort();
}

function references(value: string): string[] {
  return [...value.matchAll(/var\((--[a-z0-9-]+)\)/g)].flatMap((match) =>
    match[1] ? [match[1]] : [],
  );
}

describe("tokens", () => {
  it("defines the same semantic keys in every theme", () => {
    const expected = keys(themes.light);

    for (const theme of themeNames) {
      expect(keys(themes[theme])).toEqual(expected);
    }
  });

  it("only overrides tokens that exist in the same theme", () => {
    for (const theme of themeNames) {
      const defined = new Set(Object.keys(themes[theme]));

      for (const name of Object.keys(oklch[theme])) {
        expect(defined.has(name), `${theme} overrides unknown ${name}`).toBe(true);
      }
    }
  });

  it("keeps the semantic contract the UI kit reads", () => {
    const required = [
      "--accent",
      "--accent-strong",
      "--accent-soft",
      "--bg-canvas",
      "--bg-muted",
      "--bg-surface",
      "--border-strong",
      "--border-subtle",
      "--danger",
      "--focus-ring",
      "--overlay-strong",
      "--success",
      "--text-muted",
      "--text-on-accent",
      "--text-primary",
      "--text-secondary",
    ];

    for (const theme of themeNames) {
      for (const name of required) {
        expect(themes[theme], `${theme} is missing ${name}`).toHaveProperty(name);
      }
    }
  });

  it("backs every Tailwind reference with a defined token", () => {
    const defined = new Set([
      ...Object.keys(foundation),
      ...Object.keys(tailwindTheme.static),
      ...Object.keys(themes.light),
    ]);

    for (const [name, value] of [
      ...Object.entries(tailwindTheme.static),
      ...Object.entries(tailwindTheme.inline),
    ]) {
      for (const reference of references(value)) {
        expect(defined.has(reference), `${name} references undefined ${reference}`).toBe(true);
      }
    }
  });

  it("defines a color scheme for every theme", () => {
    expect(Object.keys(colorScheme).sort()).toEqual([...themeNames].sort());
  });

  it("never emits an empty value", () => {
    for (const tokens of [
      foundation,
      foundationOklch,
      ...Object.values(themes),
      ...Object.values(oklch),
    ]) {
      for (const [name, value] of Object.entries(tokens)) {
        expect(value.length, `${name} is empty`).toBeGreaterThan(0);
      }
    }
  });
});
