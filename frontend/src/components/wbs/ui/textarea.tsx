import * as React from "react";
import { cn } from "./cn";
import { FIELD } from "./input";

export const Textarea = React.forwardRef<HTMLTextAreaElement, React.TextareaHTMLAttributes<HTMLTextAreaElement>>(
  ({ className, ...props }, ref) => (
    <textarea
      className={cn(`flex min-h-[64px] px-3 py-2 leading-relaxed ${FIELD}`, className)}
      ref={ref}
      {...props}
    />
  )
);
Textarea.displayName = "Textarea";
