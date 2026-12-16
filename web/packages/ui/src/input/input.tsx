import { Input as BaseInput } from "@base-ui/react/input";
import type { ComponentProps } from "react";
import { mergeClassName } from "../lib/class-name";
import { inputClassName } from "./input-classes";

export interface InputProps extends ComponentProps<typeof BaseInput> {}

export function Input({ className, ...props }: InputProps) {
  return <BaseInput className={mergeClassName(inputClassName, className)} {...props} />;
}
