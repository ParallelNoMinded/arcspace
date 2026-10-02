import * as React from "react";
import { cn } from "./cn";

// Поле ввода WBS в стиле форм ArcSpace (bg-input, border-color, акцент на фокусе).
export const FIELD =
  "w-full rounded-lg border border-[var(--border-color)] bg-[var(--bg-input)] text-[13.75px] text-[var(--text-primary)] placeholder:text-[var(--text-muted)] transition-colors focus:border-[var(--accent)] focus:outline-none focus-ring disabled:cursor-not-allowed disabled:opacity-50";

export const Input = React.forwardRef<HTMLInputElement, React.InputHTMLAttributes<HTMLInputElement>>(
  ({ className, type, ...props }, ref) => (
    <input
      type={type}
      className={cn(`flex h-9 px-3 py-1 ${FIELD}`, className)}
      ref={ref}
      {...props}
    />
  )
);
Input.displayName = "Input";
