import { render, screen } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { describe, expect, it, vi } from "vite-plus/test";
import { SegmentedControl } from "./segmented-control";

const options = [
  { value: "mandatory", label: "Mandatory" },
  { value: "opportunistic", label: "Opportunistic" },
];

describe("SegmentedControl", () => {
  it("marks the selected option as pressed", () => {
    render(
      <SegmentedControl
        aria-label="TLS mode"
        value="mandatory"
        onValueChange={() => {}}
        options={options}
      />,
    );

    expect(screen.getByRole("button", { name: "Mandatory" }).getAttribute("aria-pressed")).toBe(
      "true",
    );
    expect(screen.getByRole("button", { name: "Opportunistic" }).getAttribute("aria-pressed")).toBe(
      "false",
    );
  });

  it("reports the chosen value", async () => {
    const onValueChange = vi.fn();
    render(
      <SegmentedControl
        aria-label="TLS mode"
        value="mandatory"
        onValueChange={onValueChange}
        options={options}
      />,
    );

    await userEvent.click(screen.getByRole("button", { name: "Opportunistic" }));

    expect(onValueChange).toHaveBeenCalledWith("opportunistic");
  });
});
