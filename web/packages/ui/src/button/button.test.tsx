import { render, screen } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import type { ComponentProps } from "react";
import { describe, expect, it, vi } from "vite-plus/test";
import { Button } from "./button";

describe("Button", () => {
  it("renders its label and handles clicks", async () => {
    const onClick = vi.fn();
    render(<Button onClick={onClick}>Publish</Button>);

    await userEvent.click(screen.getByRole("button", { name: "Publish" }));

    expect(onClick).toHaveBeenCalledOnce();
  });

  it("does not fire while disabled", async () => {
    const onClick = vi.fn();
    render(
      <Button disabled onClick={onClick}>
        Publish
      </Button>,
    );

    await userEvent.click(screen.getByRole("button", { name: "Publish" }));

    expect(onClick).not.toHaveBeenCalled();
  });

  it("renders as a custom component through render", () => {
    function CustomButton(props: ComponentProps<"button">) {
      return <button data-custom="true" {...props} />;
    }

    render(<Button render={<CustomButton />}>Settings</Button>);

    expect(screen.getByRole("button", { name: "Settings" }).getAttribute("data-custom")).toBe(
      "true",
    );
  });

  it("supports keyboard activation", async () => {
    const onClick = vi.fn();
    render(<Button onClick={onClick}>Publish</Button>);

    await userEvent.tab();
    await userEvent.keyboard("{Enter}");

    expect(onClick).toHaveBeenCalledOnce();
  });
});
