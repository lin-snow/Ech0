import { render, screen } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { describe, expect, it, vi } from "vite-plus/test";
import { Textarea } from "./textarea";

describe("Textarea", () => {
  it("reports value changes", async () => {
    const onChange = vi.fn();
    render(<Textarea aria-label="Footer" onChange={onChange} />);

    await userEvent.type(screen.getByRole("textbox", { name: "Footer" }), "Hi");

    expect(onChange).toHaveBeenCalled();
  });

  it("keeps the invalid state", () => {
    render(<Textarea aria-label="Footer" aria-invalid />);

    expect(screen.getByRole("textbox", { name: "Footer" }).getAttribute("aria-invalid")).toBe(
      "true",
    );
  });
});
