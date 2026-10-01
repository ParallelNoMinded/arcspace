import * as React from "react";
import { createPortal } from "react-dom";
import { Check, ChevronDown } from "lucide-react";
import { cn } from "./cn";

// shadcn Select из Доли (Radix) — тот же API: Select/SelectTrigger/SelectValue/
// SelectContent/SelectItem. Список — popper под триггером, в портале.

interface SelectCtx {
  value: string;
  select: (v: string) => void;
  open: boolean;
  setOpen: (o: boolean) => void;
  labels: Map<string, React.ReactNode>;
  triggerRef: React.RefObject<HTMLButtonElement | null>;
}
const Ctx = React.createContext<SelectCtx | null>(null);
const useSelect = () => React.useContext(Ctx)!;

export function Select({ value, onValueChange, children }: { value?: string; onValueChange?: (v: string) => void; children: React.ReactNode }) {
  const [open, setOpen] = React.useState(false);
  const triggerRef = React.useRef<HTMLButtonElement | null>(null);
  const labels = collectLabels(children);
  const select = (v: string) => { onValueChange?.(v); setOpen(false); };
  return <Ctx.Provider value={{ value: value ?? "", select, open, setOpen, labels, triggerRef }}>{children}</Ctx.Provider>;
}

// Подписи пунктов собираем обходом дерева children — SelectValue рендерится раньше пунктов.
function collectLabels(children: React.ReactNode, out = new Map<string, React.ReactNode>()) {
  React.Children.forEach(children, (child) => {
    if (!React.isValidElement(child)) return;
    const props = child.props as { value?: string; children?: React.ReactNode };
    if (child.type === SelectItem && props.value !== undefined) out.set(props.value, props.children);
    else if (props.children) collectLabels(props.children, out);
  });
  return out;
}

export function SelectTrigger({ className, children }: { className?: string; children: React.ReactNode }) {
  const { open, setOpen, triggerRef } = useSelect();
  return (
    <button
      type="button"
      ref={triggerRef}
      onClick={() => setOpen(!open)}
      className={cn(
        "flex h-9 w-full items-center justify-between whitespace-nowrap rounded-md border border-slate-200 bg-transparent px-3 py-2 text-sm shadow-sm focus:outline-none focus:ring-1 focus:ring-slate-950 disabled:cursor-not-allowed disabled:opacity-50 [&>span]:line-clamp-1 cursor-pointer",
        className
      )}
    >
      {children}
      <ChevronDown className="h-4 w-4 opacity-50" />
    </button>
  );
}

export function SelectValue({ placeholder }: { placeholder?: string }) {
  const { value, labels } = useSelect();
  const label = labels.get(value);
  return <span className={label ? "" : "text-slate-500"}>{label ?? placeholder}</span>;
}

export function SelectContent({ className, children }: { className?: string; children: React.ReactNode }) {
  const { open, setOpen, triggerRef } = useSelect();
  const listRef = React.useRef<HTMLDivElement>(null);
  const [rect, setRect] = React.useState<DOMRect | null>(null);

  React.useLayoutEffect(() => {
    if (open && triggerRef.current) setRect(triggerRef.current.getBoundingClientRect());
  }, [open, triggerRef]);

  React.useEffect(() => {
    if (!open) return;
    const onDown = (e: MouseEvent) => {
      const t = e.target as Node;
      if (listRef.current?.contains(t) || triggerRef.current?.contains(t)) return;
      setOpen(false);
    };
    const onKey = (e: KeyboardEvent) => { if (e.key === "Escape") { e.stopPropagation(); setOpen(false); } };
    document.addEventListener("mousedown", onDown);
    document.addEventListener("keydown", onKey, true);
    return () => {
      document.removeEventListener("mousedown", onDown);
      document.removeEventListener("keydown", onKey, true);
    };
  }, [open, setOpen, triggerRef]);

  // Элементы рендерятся всегда (скрыто), чтобы SelectValue знал подписи.
  const list = (
    <div
      ref={listRef}
      style={open && rect ? { position: "fixed", top: rect.bottom + 4, left: rect.left, minWidth: rect.width } : { display: "none" }}
      className={cn("z-[200] max-h-96 min-w-[8rem] overflow-y-auto rounded-md border bg-white text-gray-900 shadow-md p-1", className)}
    >
      {children}
    </div>
  );
  return createPortal(<div className="wbs-dolya">{list}</div>, document.body);
}

export function SelectItem({ value, className, children }: { value: string; className?: string; children: React.ReactNode }) {
  const ctx = useSelect();
  const selected = ctx.value === value;
  return (
    <div
      role="option"
      aria-selected={selected}
      onClick={() => ctx.select(value)}
      className={cn(
        "relative flex w-full cursor-default select-none items-center rounded-sm py-1.5 pl-2 pr-8 text-sm outline-none hover:bg-slate-100 hover:text-slate-900",
        className
      )}
    >
      <span className="absolute right-2 flex h-3.5 w-3.5 items-center justify-center">
        {selected && <Check className="h-4 w-4" />}
      </span>
      {children}
    </div>
  );
}
