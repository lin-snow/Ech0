import { render, screen } from "@testing-library/react";
import { describe, expect, it } from "vite-plus/test";
import { Field, FieldDescription, FieldError, FieldLabel } from "./field";
import { Input } from "../input/input";

describe("Field", () => {
  it("wires the label to its control", () => {
    render(
      <Field>
        <FieldLabel>Title</FieldLabel>
        <Input />
        <FieldDescription>Shown on your timeline.</FieldDescription>
      </Field>,
    );

    expect(screen.getByLabelText("Title")).toBeTruthy();
    expect(screen.getByText("Shown on your timeline.")).toBeTruthy();
  });

  it("renders its error message when invalid", () => {
    render(
      <Field invalid>
        <FieldLabel>Title</FieldLabel>
        <Input />
        <FieldError match>Required.</FieldError>
      </Field>,
    );

    expect(screen.getByText("Required.")).toBeTruthy();
    expect(screen.getByLabelText("Title").hasAttribute("data-invalid")).toBe(true);
  });
});
