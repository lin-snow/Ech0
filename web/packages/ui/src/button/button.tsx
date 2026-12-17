import { Button as BaseButton } from "@base-ui/react/button";
import type { ComponentProps } from "react";
import { mergeClassName } from "../lib/class-name";
import { buttonVariants, type ButtonVariantProps } from "./button-variants";

export interface ButtonProps extends ComponentProps<typeof BaseButton>, ButtonVariantProps {}

export function Button({ className, variant, size, ...props }: ButtonProps) {
  return (
    <BaseButton
      className={mergeClassName(buttonVariants({ variant, size }), className)}
      {...props}
    />
  );
}
