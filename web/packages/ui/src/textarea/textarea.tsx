import type { ComponentProps } from "react";
import { cn } from "../lib/cn";
import { inputClassName } from "../input/input-classes";

const textareaClassName = cn(inputClassName, "h-auto min-h-24 resize-y py-sm leading-relaxed");

export interface TextareaProps extends ComponentProps<"textarea"> {}

export function Textarea({ className, ...props }: TextareaProps) {
  return <textarea className={cn(textareaClassName, className)} {...props} />;
}
