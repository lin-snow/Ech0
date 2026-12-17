import { render, screen } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { describe, expect, it, vi } from "vite-plus/test";
import { NumberField } from "./number-field";

describe("NumberField", () => {
  it("renders the current value", () => {
    render(<NumberField aria-label="Port" value={587} onValueChange={() => {}} />);

    expect((screen.getByRole("textbox", { name: "Port" }) as HTMLInputElement).value).toBe("587");
  });

  it("reports the value the stepper would produce", async () => {
    const onValueChange = vi.fn();
    render(
      <NumberField
        aria-label="Port"
        value={587}
        min={1}
        max={65535}
        onValueChange={onValueChange}
      />,
    );

    await userEvent.click(screen.getByRole("button", { name: "Increase" }));

    expect(onValueChange).toHaveBeenCalledWith(588, expect.anything());
  });
});
