import * as React from "react";
import { cn } from "./cn";

// Подпись поля в стиле ArcSpace: моно, капс, мелкий кегль.
export const Label = React.forwardRef<HTMLLabelElement, React.LabelHTMLAttributes<HTMLLabelElement>>(
  ({ className, ...props }, ref) => (
    <label
      ref={ref}
      className={cn("block text-[11.25px] font-mono uppercase tracking-wider leading-none text-[var(--text-muted)] peer-disabled:cursor-not-allowed peer-disabled:opacity-70", className)}
      {...props}
    />
  )
);
Label.displayName = "Label";
