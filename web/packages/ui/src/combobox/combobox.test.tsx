import { render, screen } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { useState } from "react";
import { describe, expect, it, vi } from "vite-plus/test";
import { Combobox } from "./combobox";

function Controlled({
  initial = "",
  onValueChange,
}: {
  initial?: string;
  onValueChange: (value: string) => void;
}) {
  const [value, setValue] = useState(initial);
  return (
    <Combobox
      aria-label="Provider"
      value={value}
      onValueChange={(next) => {
        setValue(next);
        onValueChange(next);
      }}
      options={["github", "google"]}
    />
  );
}

describe("Combobox", () => {
  it("keeps the value free-form while typing", async () => {
    const onValueChange = vi.fn();
    render(<Controlled onValueChange={onValueChange} />);

    await userEvent.type(screen.getByRole("combobox", { name: "Provider" }), "gitlab");

    expect(onValueChange).toHaveBeenLastCalledWith("gitlab");
  });

  it("chooses a suggestion", async () => {
    const onValueChange = vi.fn();
    render(<Controlled onValueChange={onValueChange} />);

    await userEvent.click(screen.getByRole("combobox", { name: "Provider" }));
    await userEvent.click(await screen.findByRole("option", { name: "github" }));

    expect(onValueChange).toHaveBeenCalledWith("github");
  });
});
