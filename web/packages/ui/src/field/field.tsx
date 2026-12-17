import { Field as BaseField } from "@base-ui/react/field";
import type { ComponentProps } from "react";
import { inputClassName } from "../input/input-classes";
import { mergeClassName } from "../lib/class-name";

export const FieldItem = BaseField.Item;
export const FieldValidity = BaseField.Validity;

const rootClassName = "flex flex-col gap-xs";

export interface FieldProps extends ComponentProps<typeof BaseField.Root> {}

export function Field({ className, ...props }: FieldProps) {
  return <BaseField.Root className={mergeClassName(rootClassName, className)} {...props} />;
}

const labelClassName = "text-sm font-bold text-ink";

export interface FieldControlProps extends ComponentProps<typeof BaseField.Control> {}

/**
 * The control half of a field. Base UI wires its id, description and error
 * attributes from the surrounding `Field.Root`, so a form only supplies the
 * input props it actually owns.
 */
export function FieldControl({ className, ...props }: FieldControlProps) {
  return <BaseField.Control className={mergeClassName(inputClassName, className)} {...props} />;
}

export interface FieldLabelProps extends ComponentProps<typeof BaseField.Label> {}

export function FieldLabel({ className, ...props }: FieldLabelProps) {
  return <BaseField.Label className={mergeClassName(labelClassName, className)} {...props} />;
}

const descriptionClassName = "text-xs leading-relaxed text-muted";

export interface FieldDescriptionProps extends ComponentProps<typeof BaseField.Description> {}

export function FieldDescription({ className, ...props }: FieldDescriptionProps) {
  return (
    <BaseField.Description className={mergeClassName(descriptionClassName, className)} {...props} />
  );
}

const errorClassName = "text-xs leading-relaxed text-danger";

export interface FieldErrorProps extends ComponentProps<typeof BaseField.Error> {}

export function FieldError({ className, ...props }: FieldErrorProps) {
  return <BaseField.Error className={mergeClassName(errorClassName, className)} {...props} />;
}
