import { render, screen } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { describe, expect, it, vi } from "vite-plus/test";
import { TagsInput } from "./tags-input";

const removeLabel = (value: string) => `Remove ${value}`;

describe("TagsInput", () => {
  it("renders one chip per value", () => {
    render(
      <TagsInput
        aria-label="Scopes"
        values={["openid", "email"]}
        onValuesChange={() => {}}
        removeLabel={removeLabel}
      />,
    );

    expect(screen.getByText("openid")).toBeTruthy();
    expect(screen.getByText("email")).toBeTruthy();
  });

  it("commits typed text on Enter", async () => {
    const onValuesChange = vi.fn();
    render(
      <TagsInput
        aria-label="Scopes"
        values={["openid"]}
        onValuesChange={onValuesChange}
        removeLabel={removeLabel}
      />,
    );

    await userEvent.type(screen.getByRole("textbox", { name: "Scopes" }), "profile{Enter}");

    expect(onValuesChange).toHaveBeenCalledWith(["openid", "profile"]);
  });

  it("removes a chip", async () => {
    const onValuesChange = vi.fn();
    render(
      <TagsInput
        aria-label="Scopes"
        values={["openid", "email"]}
        onValuesChange={onValuesChange}
        removeLabel={removeLabel}
      />,
    );

    await userEvent.click(screen.getByRole("button", { name: "Remove openid" }));

    expect(onValuesChange).toHaveBeenCalledWith(["email"]);
  });
});
