import { render, screen } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { describe, expect, it, vi } from "vite-plus/test";
import { Input } from "./input";

describe("Input", () => {
  it("reports value changes", async () => {
    const onValueChange = vi.fn();
    render(<Input aria-label="Title" defaultValue="" onValueChange={onValueChange} />);

    await userEvent.type(screen.getByRole("textbox", { name: "Title" }), "Hello");

    expect(onValueChange).toHaveBeenCalled();
    expect(onValueChange.mock.calls.at(-1)?.[0]).toBe("Hello");
  });

  it("does not accept input while disabled", async () => {
    render(<Input aria-label="Title" defaultValue="" disabled />);

    await userEvent.type(screen.getByRole("textbox", { name: "Title" }), "Hello");

    expect((screen.getByRole("textbox", { name: "Title" }) as HTMLInputElement).value).toBe("");
  });

  it("keeps an accessible invalid state", () => {
    render(<Input aria-label="Title" aria-invalid />);

    expect(screen.getByRole("textbox", { name: "Title" }).getAttribute("aria-invalid")).toBe(
      "true",
    );
  });
});
