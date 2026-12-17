import { render, screen } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { describe, expect, it, vi } from "vite-plus/test";
import { Select } from "./select";

const options = [
  { value: "zh-CN", label: "简体中文" },
  { value: "en-US", label: "English" },
];

describe("Select", () => {
  it("shows the selected option label", () => {
    render(
      <Select aria-label="Language" value="en-US" onValueChange={() => {}} options={options} />,
    );

    expect(screen.getByRole("combobox", { name: "Language" }).textContent).toContain("English");
  });

  it("reports the chosen value", async () => {
    const onValueChange = vi.fn();
    render(
      <Select
        aria-label="Language"
        value="en-US"
        onValueChange={onValueChange}
        options={options}
      />,
    );

    await userEvent.click(screen.getByRole("combobox", { name: "Language" }));
    await userEvent.click(await screen.findByRole("option", { name: "简体中文" }));

    expect(onValueChange).toHaveBeenCalledWith("zh-CN");
  });

  it("shows the placeholder when nothing is selected", () => {
    render(
      <Select
        aria-label="Language"
        value={null}
        onValueChange={() => {}}
        options={options}
        placeholder="Choose a language"
      />,
    );

    expect(screen.getByRole("combobox", { name: "Language" }).textContent).toContain(
      "Choose a language",
    );
  });
});
