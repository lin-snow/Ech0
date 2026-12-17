import { fireEvent, render } from "@testing-library/react";
import { describe, expect, it } from "vite-plus/test";
import { Avatar } from "./avatar";

describe("Avatar", () => {
  it("renders the fallback alone when there is no source", () => {
    const { container } = render(<Avatar src="" fallback="LT" />);

    expect(container.textContent).toBe("LT");
    expect(container.querySelector("img")).toBeNull();
  });

  it("mounts the image from the first paint", () => {
    const { container } = render(<Avatar src="https://example.test/me.png" fallback="LT" />);

    expect(container.querySelector("img")?.getAttribute("src")).toBe(
      "https://example.test/me.png",
    );
  });

  it("keeps the fallback and marks the image when the source fails", () => {
    const { container } = render(<Avatar src="https://example.test/gone.png" fallback="LT" />);
    const image = container.querySelector("img");

    fireEvent.error(image!);

    expect(image?.hasAttribute("data-error")).toBe(true);
    expect(container.textContent).toBe("LT");
  });

  it("lets the caller resize the box", () => {
    const { container } = render(<Avatar fallback="LT" className="size-6" />);
    const root = container.firstElementChild;

    expect(root?.classList.contains("size-6")).toBe(true);
    expect(root?.classList.contains("size-avatar")).toBe(false);
  });
});
