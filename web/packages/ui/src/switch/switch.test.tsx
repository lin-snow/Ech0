import { render, screen } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { describe, expect, it, vi } from "vite-plus/test";
import { Switch } from "./switch";

describe("Switch", () => {
  it("renders checked state as a switch", () => {
    render(<Switch aria-label="Registration" checked onCheckedChange={() => {}} />);

    expect(screen.getByRole("switch", { name: "Registration" }).getAttribute("aria-checked")).toBe(
      "true",
    );
  });

  it("reports toggles", async () => {
    const onCheckedChange = vi.fn();
    render(<Switch aria-label="Registration" checked={false} onCheckedChange={onCheckedChange} />);

    await userEvent.click(screen.getByRole("switch", { name: "Registration" }));

    expect(onCheckedChange).toHaveBeenCalledWith(true, expect.anything());
  });

  it("does not toggle while disabled", async () => {
    const onCheckedChange = vi.fn();
    render(
      <Switch
        aria-label="Registration"
        checked={false}
        disabled
        onCheckedChange={onCheckedChange}
      />,
    );

    await userEvent.click(screen.getByRole("switch", { name: "Registration" }));

    expect(onCheckedChange).not.toHaveBeenCalled();
  });
});
