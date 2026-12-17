import { render, screen } from "@testing-library/react";
import { describe, expect, it } from "vite-plus/test";
import { Badge } from "./badge";

describe("Badge", () => {
  it("renders its label", () => {
    render(<Badge>Applied</Badge>);

    expect(screen.getByText("Applied")).toBeTruthy();
  });

  it("keeps consumer classes", () => {
    render(<Badge className="custom">Applied</Badge>);

    expect(screen.getByText("Applied").classList.contains("custom")).toBe(true);
  });
});
