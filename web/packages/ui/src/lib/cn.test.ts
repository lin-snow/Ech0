import { describe, expect, it } from "vite-plus/test";
import { cn } from "./cn";

describe("cn", () => {
  it("drops empty inputs", () => {
    expect(cn("text-ink", false, undefined, null, "bg-surface")).toBe("text-ink bg-surface");
  });

  it("resolves conflicts in the token scale", () => {
    expect(cn("p-md", "p-lg")).toBe("p-lg");
    expect(cn("gap-sm", "gap-xl")).toBe("gap-xl");
    expect(cn("bg-surface", "bg-accent")).toBe("bg-accent");
    expect(cn("rounded-control", "rounded-panel")).toBe("rounded-panel");
    expect(cn("shadow-card", "shadow-popover")).toBe("shadow-popover");
  });

  it("keeps utilities from different groups", () => {
    expect(cn("bg-surface text-ink", "rounded-panel")).toBe("bg-surface text-ink rounded-panel");
  });
});
