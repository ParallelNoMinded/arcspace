import { ReactNode, useEffect, useRef, useState } from "react";
import { ChevronDown } from "lucide-react";

export interface NavDropdownItem {
  id: string;
  label: string;
  icon?: ReactNode;
  onClick: () => void;
  active?: boolean;
  title?: string;
}

interface Props {
  label: string;
  icon?: ReactNode;
  items: NavDropdownItem[];
  active?: boolean;
  activeClass: string;
  /** Крупный вариант для лендинга (дашборд не трогает). */
  large?: boolean;
}

export function NavDropdown({ label, icon, items, active, activeClass, large }: Props) {
  const [open, setOpen] = useState(false);
  const ref = useRef<HTMLDivElement>(null);

  useEffect(() => {
    if (!open) return;
    const onClick = (e: MouseEvent) => {
      if (ref.current && !ref.current.contains(e.target as Node)) {
        setOpen(false);
      }
    };
    document.addEventListener("mousedown", onClick);
    return () => document.removeEventListener("mousedown", onClick);
  }, [open]);

  return (
    <div className="relative shrink-0" ref={ref}>
      <button
        onClick={() => setOpen(!open)}
        className={`${large ? "px-3 py-2 text-[11px]" : "px-5 py-3 text-xs"} font-mono uppercase tracking-wider transition-colors border-b-2 flex items-center gap-1.5 ${
          active
            ? activeClass
            : "border-transparent text-secondary hover:text-primary"
        } ${open ? "bg-elevated/60" : ""}`}
      >
        {icon}
        {label}
        <ChevronDown className={`w-3 h-3 transition-transform ${open ? "rotate-180" : ""}`} />
      </button>
      {open && (
        <div className="absolute top-full left-0 min-w-[200px] bg-panel border border-panel shadow-xl shadow-black/40 z-30 rounded-b-md overflow-hidden">
          {items.map((item) => (
            <button
              key={item.id}
              onClick={() => {
                item.onClick();
                setOpen(false);
              }}
              title={item.title}
              className={`w-full flex items-center gap-2 px-4 py-2.5 text-xs font-mono transition-colors cursor-pointer ${
                item.active
                  ? "bg-elevated text-primary"
                  : "text-secondary hover:bg-elevated hover:text-primary"
              }`}
            >
              {item.icon}
              {item.label}
            </button>
          ))}
        </div>
      )}
    </div>
  );
}
