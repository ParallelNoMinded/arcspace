import * as React from "react";
import { cn } from "./cn";

// Кнопка WBS в стиле дизайн-системы ArcSpace: токены темы (--accent, --bg-elevated,
// --border-color, ...) через arbitrary-утилиты Tailwind — так hover/disabled-варианты
// работают (неслоевые классы .text-primary/.border-panel перебили бы их).
const BASE =
  "inline-flex items-center justify-center gap-1 whitespace-nowrap rounded-lg font-medium transition-colors focus-ring disabled:pointer-events-none disabled:opacity-50 cursor-pointer";

const VARIANTS = {
  default: "bg-[var(--accent)] text-[var(--accent-contrast)] hover:bg-[var(--accent-hover)] border border-transparent",
  destructive: "bg-[var(--danger-bg)] text-[var(--danger)] border border-[var(--danger-border)] hover:bg-[var(--danger)] hover:text-white",
  outline: "border border-[var(--border-color)] bg-[var(--bg-elevated)] text-[var(--text-primary)] hover:border-[var(--accent)] hover:text-[var(--accent)]",
  secondary: "bg-[var(--bg-elevated)] text-[var(--text-primary)] hover:bg-[var(--hover-row)]",
  ghost: "text-[var(--text-muted)] hover:bg-[var(--hover-row)] hover:text-[var(--text-primary)]",
  link: "text-[var(--accent)] underline-offset-4 hover:underline",
} as const;

const SIZES = {
  default: "h-8 px-3.5 text-xs",
  sm: "h-8 px-3 text-xs",
  lg: "h-9 px-6 text-sm",
  icon: "h-7 w-7",
} as const;

export interface ButtonProps extends React.ButtonHTMLAttributes<HTMLButtonElement> {
  variant?: keyof typeof VARIANTS;
  size?: keyof typeof SIZES;
}

export const Button = React.forwardRef<HTMLButtonElement, ButtonProps>(
  ({ className, variant = "default", size = "default", ...props }, ref) => (
    <button ref={ref} className={cn(`${BASE} ${VARIANTS[variant]} ${SIZES[size]}`, className)} {...props} />
  )
);
Button.displayName = "Button";
