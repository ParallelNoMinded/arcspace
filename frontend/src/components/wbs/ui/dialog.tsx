import * as React from "react";
import { createPortal } from "react-dom";
import { X } from "lucide-react";
import { cn } from "./cn";

// Dialog WBS (API shadcn из Доли, без Radix) в стиле модалок ArcSpace (ui/Modal):
// портал в body, оверлей с blur, панель bg-panel, моно-заголовок. Закрытие по
// Escape / клику на оверлей / крестику. .wbs-ui — color-scheme темы для
// нативных контролов (date picker, select).

interface DialogCtx { onOpenChange?: (open: boolean) => void }
const Ctx = React.createContext<DialogCtx>({});

export function Dialog({ open, onOpenChange, children }: { open: boolean; onOpenChange?: (open: boolean) => void; children: React.ReactNode }) {
  React.useEffect(() => {
    if (!open) return;
    const onKey = (e: KeyboardEvent) => { if (e.key === "Escape") onOpenChange?.(false); };
    document.addEventListener("keydown", onKey);
    return () => document.removeEventListener("keydown", onKey);
  }, [open, onOpenChange]);
  if (!open) return null;
  return createPortal(
    <Ctx.Provider value={{ onOpenChange }}>
      <div className="wbs-ui">{children}</div>
    </Ctx.Provider>,
    document.body,
  );
}

export function DialogContent({ className, children, ...props }: React.HTMLAttributes<HTMLDivElement>) {
  const { onOpenChange } = React.useContext(Ctx);
  return (
    <>
      <div className="fixed inset-0 z-50 bg-black/60 backdrop-blur-sm" onClick={() => onOpenChange?.(false)} />
      <div
        role="dialog"
        aria-modal="true"
        className={cn(
          "fixed left-[50%] top-[50%] z-50 grid w-full max-w-lg translate-x-[-50%] translate-y-[-50%] gap-4 rounded-lg border border-[var(--border-subtle)] bg-[var(--bg-panel)] text-[var(--text-primary)] p-5 shadow-xl",
          className
        )}
        {...props}
      >
        {children}
        <button
          type="button"
          onClick={() => onOpenChange?.(false)}
          className="absolute right-4 top-4 rounded p-1 text-[var(--text-muted)] transition-colors hover:text-[var(--text-primary)] focus-ring cursor-pointer"
        >
          <X className="h-4 w-4" />
          <span className="sr-only">Закрыть</span>
        </button>
      </div>
    </>
  );
}

export const DialogHeader = ({ className, ...props }: React.HTMLAttributes<HTMLDivElement>) => (
  <div className={cn("-mx-5 -mt-5 mb-0 flex flex-col gap-1 border-b border-[var(--border-subtle)] px-5 py-3 pr-12 text-left", className)} {...props} />
);

export const DialogFooter = ({ className, ...props }: React.HTMLAttributes<HTMLDivElement>) => (
  <div className={cn("flex flex-col-reverse gap-2 pt-1 sm:flex-row sm:justify-end", className)} {...props} />
);

export const DialogTitle = ({ className, ...props }: React.HTMLAttributes<HTMLHeadingElement>) => (
  <h2 className={cn("text-sm font-mono font-bold text-[var(--text-heading)]", className)} {...props} />
);

export const DialogDescription = ({ className, ...props }: React.HTMLAttributes<HTMLParagraphElement>) => (
  <p className={cn("text-[12.5px] font-mono text-[var(--text-muted)]", className)} {...props} />
);
