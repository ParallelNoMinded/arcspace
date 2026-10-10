import { ReactNode, useEffect, useRef, useState } from "react";
import { createPortal } from "react-dom";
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
  const btnRef = useRef<HTMLButtonElement>(null);
  const [pos, setPos] = useState({ top: 0, left: 0, minWidth: 200 });

  const toggle = () => {
    if (!open && btnRef.current) {
      const r = btnRef.current.getBoundingClientRect();
      const needH = Math.min(420, items.length * 44 + 8);
      const below = r.bottom + 4 + needH <= window.innerHeight;
      setPos({
        top: below ? r.bottom + 4 : Math.max(8, r.top - 4 - needH),
        left: Math.max(8, Math.min(r.left, window.innerWidth - 228)),
        minWidth: Math.max(200, Math.floor(r.width)),
      });
    }
    setOpen((o) => !o);
  };

  useEffect(() => {
    if (!open) return;
    const onPointer = (e: MouseEvent) => {
      if (btnRef.current && btnRef.current.contains(e.target as Node)) return;
      const menu = document.getElementById("nav-dropdown-menu");
      if (menu && menu.contains(e.target as Node)) return;
      setOpen(false);
    };
    const onScroll = () => setOpen(false);
    const onKey = (e: KeyboardEvent) => {
      if (e.key === "Escape") setOpen(false);
    };
    document.addEventListener("mousedown", onPointer);
    window.addEventListener("scroll", onScroll, true);
    window.addEventListener("resize", onScroll);
    document.addEventListener("keydown", onKey);
    return () => {
      document.removeEventListener("mousedown", onPointer);
      window.removeEventListener("scroll", onScroll, true);
      window.removeEventListener("resize", onScroll);
      document.removeEventListener("keydown", onKey);
    };
  }, [open ]);

  return (
    <div className="relative shrink-0">
      <button
        ref={btnRef}
        onClick={toggle}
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
      {open &&
        createPortal(
          <div
            id="nav-dropdown-menu"
            role="menu"
            className="fixed min-w-[200px] max-h-[60dvh] overflow-y-auto bg-panel border border-panel shadow-xl shadow-black/40 z-50 rounded-b-md"
            style={{ top: pos.top, left: pos.left, minWidth: pos.minWidth }}
          >
            {items.map((item) => (
              <button
                key={item.id}
                role="menuitem"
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
          </div>,
          document.body
        )}
    </div>
  );
}
