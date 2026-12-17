import { render, screen } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { describe, expect, it } from "vite-plus/test";
import { Tooltip, TooltipContent, TooltipProvider, TooltipTrigger } from "./tooltip";

describe("Tooltip", () => {
  it("opens on keyboard focus", async () => {
    render(
      <TooltipProvider delay={0}>
        <Tooltip>
          <TooltipTrigger>Copy link</TooltipTrigger>
          <TooltipContent>Copy the share link</TooltipContent>
        </Tooltip>
      </TooltipProvider>,
    );

    await userEvent.tab();

    // Base UI tooltips are visual-only by design and do not carry role="tooltip".
    const tooltip = await screen.findByText("Copy the share link");
    expect(tooltip).toBeTruthy();
  });
});
