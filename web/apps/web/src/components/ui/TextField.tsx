import { cn } from "@ech0/ui/cn";
import {
  Field,
  FieldControl,
  FieldDescription,
  FieldError,
  FieldLabel,
  type FieldControlProps,
} from "@ech0/ui/field";
import type { ReactNode } from "react";

export interface TextFieldProps extends Omit<FieldControlProps, "id"> {
  id: string;
  label: string;
  description?: string;
  error?: string;
  /** A small trailing element rendered inside the input box. */
  trailing?: ReactNode;
}

/**
 * Label, control, hint and error as one accessible unit. The control is
 * `Field.Control`, so Base UI owns the id, `aria-describedby` and invalid
 * wiring and a form only spreads `register(...)` into it.
 */
export function TextField({
  id,
  label,
  description,
  error,
  trailing,
  className,
  ...props
}: TextFieldProps) {
  return (
    <Field invalid={Boolean(error)} className="flex flex-col gap-xs">
      <FieldLabel htmlFor={id}>{label}</FieldLabel>
      {trailing ? (
        <div className="relative">
          <FieldControl id={id} className={cn("pe-10", className)} {...props} />
          <div className="absolute inset-y-0 end-0 flex w-8 items-center justify-center">
            {trailing}
          </div>
        </div>
      ) : (
        <FieldControl id={id} className={className} {...props} />
      )}
      {description ? <FieldDescription>{description}</FieldDescription> : null}
      {error ? <FieldError>{error}</FieldError> : null}
    </Field>
  );
}
